package dav

import (
	"context"
	"due/core"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	Target, User, Password, Key string
	Debug                       bool
}
type Reply struct {
	Code             int
	Body, Tag, Retry string
}
type Failure struct {
	Code  int
	Retry string
}

func (e Failure) Error() string {
	msg := map[int]string{401: "请更新授权", 403: "没有权限", 404: "目录或文件不存在", 412: "版本已更新，请重新核对", 429: "服务限流", 507: "云端空间不足"}[e.Code]
	if msg == "" {
		msg = "请检查 WebDAV 设置"
	}
	return fmt.Sprintf("HTTP %d · %s", e.Code, msg)
}
func (r Reply) Expect(codes ...int) error {
	if slices.Contains(codes, r.Code) {
		return nil
	}
	return Failure{r.Code, r.Retry}
}

var strong = regexp.MustCompile(`^"[^"\r\n ]+"$`)
var history = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-f0-9-]{36}\.due$`)
var ErrLimited = errors.New("无法验证安全写入")

func Target(base, dir string) (string, error) {
	bad := errors.New("请输入 HTTPS 根地址及独立子目录，路径不可越界")
	u, e := url.Parse(strings.TrimSpace(base))
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.RawPath != "" {
		return "", bad
	}
	if p := u.Port(); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return "", bad
		}
	}
	dir = strings.Trim(strings.TrimSpace(dir), "/")
	if dir == "" {
		return "", bad
	}
	for _, part := range strings.Split(u.Path+"/"+dir, "/") {
		if part == "." || part == ".." || strings.ContainsAny(part, "%?#\\\r\n") {
			return "", bad
		}
	}
	u.Path = path.Join("/", u.Path, dir) + "/"
	return u.String(), nil
}
func (c Client) Do(ctx context.Context, method, name, body, condition string) (Reply, error) {
	var r Reply
	req, e := http.NewRequestWithContext(ctx, method, c.Target+name, strings.NewReader(body))
	if e != nil {
		return r, errors.New("服务地址错误")
	}
	req.SetBasicAuth(c.User, c.Password)
	if runtime.GOOS == "js" {
		req.Header.Set("js.fetch:redirect", "error")
		req.Header.Set("js.fetch:credentials", "omit")
	}
	if method == "PROPFIND" {
		req.Header.Set("Depth", condition)
		if body != "" {
			req.Header.Set("Content-Type", "application/xml; charset=utf-8")
		}
	} else if method == "MOVE" {
		// Only promote our own newly staged encrypted file within this directory.
		if !c.Jianguoyun() || !stageName.MatchString(name) || condition != "state.due" {
			return r, ErrLimited
		}
		req.Header.Set("Destination", c.Target+condition)
		req.Header.Set("Overwrite", "F")
	} else if condition == "*" {
		if c.Jianguoyun() && name == "state.due" {
			return r, ErrLimited
		}
		req.Header.Set("If-None-Match", "*")
	} else if c.validTag(condition) {
		req.Header.Set("If-Match", condition)
	} else if method == "PUT" || method == "DELETE" {
		return r, ErrLimited
	}
	h := http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := h.Do(req)
	if c.Debug {
		// Never log URLs, headers, bodies, credentials or raw network errors.
		code := 0
		if res != nil {
			code = res.StatusCode
		}
		log.Printf("WebDAV %s main=%t HTTP=%d", method, name == "state.due", code)
	}
	if e != nil {
		if runtime.GOOS == "js" {
			return r, errors.New("无法连接，请检查网络、证书和跨域设置")
		}
		return r, errors.New("无法连接 WebDAV，请检查网络、服务地址和证书")
	}
	defer res.Body.Close()
	limit := int64(core.Limit)
	if method == "PROPFIND" {
		limit = 4 << 20
	}
	bad := errors.New("响应过大或未完整接收")
	if res.ContentLength > limit {
		return r, bad
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil || int64(len(b)) > limit {
		return r, bad
	}
	r = Reply{res.StatusCode, string(b), res.Header.Get("ETag"), res.Header.Get("Retry-After")}
	return r, nil
}
func (c Client) List(ctx context.Context, dir, depth string) ([]string, error) {
	r, e := c.Do(ctx, "PROPFIND", dir, "", depth)
	if e != nil {
		return nil, e
	}
	if e = r.Expect(207); e != nil {
		return nil, e
	}
	var doc struct {
		XMLName   xml.Name `xml:"DAV: multistatus"`
		Responses []struct {
			Href   string `xml:"href"`
			Status string `xml:"status"`
			Props  []struct {
				Status string `xml:"status"`
			} `xml:"propstat"`
		} `xml:"response"`
	}
	bad := errors.New("目录响应异常，已停止操作")
	if strings.Contains(r.Body, "<!DOCTYPE") || strings.Contains(r.Body, "<!ENTITY") || xml.Unmarshal([]byte(r.Body), &doc) != nil || len(doc.Responses) == 0 {
		return nil, bad
	}
	base, _ := url.Parse(c.Target + dir)
	var list []string
	found := false
	ok := func(s string) bool { fields := strings.Fields(s); return len(fields) > 1 && fields[1] == "200" }
	for _, x := range doc.Responses {
		if x.Status != "" && !ok(x.Status) || x.Status == "" && len(x.Props) == 0 {
			return nil, bad
		}
		for _, p := range x.Props {
			if !ok(p.Status) {
				return nil, bad
			}
		}
		u, e := base.Parse(x.Href)
		if e != nil || u.Host != base.Host || u.Scheme != base.Scheme || u.User != nil || x.Href == "" || u.RawQuery != "" || u.Fragment != "" {
			return nil, bad
		}
		if strings.TrimSuffix(u.Path, "/") == strings.TrimSuffix(base.Path, "/") {
			found = true
			continue
		}
		n := strings.TrimSuffix(strings.TrimPrefix(u.Path, base.Path), "/")
		if !strings.HasPrefix(u.Path, base.Path) || strings.ContainsAny(n, "/\\%") || n == "." || n == ".." || depth == "0" {
			return nil, bad
		}
		list = append(list, n)
	}
	if !found {
		return nil, bad
	}
	return list, nil
}
func (c Client) Ensure(ctx context.Context, dir string) error {
	_, e := c.List(ctx, dir, "0")
	var f Failure
	if !errors.As(e, &f) || f.Code != 404 {
		return e
	}
	parent := c
	parent.Target = strings.TrimSuffix(c.Target+dir, "/")
	parent.Target = parent.Target[:strings.LastIndex(parent.Target, "/")+1]
	if _, e = parent.List(ctx, "", "0"); e != nil {
		return e
	}
	r, e := c.Do(ctx, "MKCOL", dir, "", "")
	if e != nil {
		return e
	}
	// Another device may have created the same collection since PROPFIND.
	// Accept a 405 only when the follow-up listing confirms the path.
	if e = r.Expect(201, 405); e != nil {
		return e
	}
	_, e = c.List(ctx, dir, "0")
	return e
}
func (c Client) Read(ctx context.Context, name string) (Reply, error) {
	r, e := c.Do(ctx, "GET", name, "", "")
	if e != nil {
		return r, e
	}
	if e = r.Expect(200); e != nil {
		return r, e
	}
	if c.validTag(r.Tag) {
		return r, nil
	}
	if r.Tag != "" {
		return r, fmt.Errorf("文件版本标识过弱或格式异常：%w", ErrLimited)
	}
	// Do not bind a later version to an earlier GET. Read the bytes between
	// two matching DAV:getetag values and discard the result on any change.
	before, err := c.propertyTag(ctx, name)
	if err != nil {
		return r, err
	}
	check, err := c.Do(ctx, "GET", name, "", "")
	if err != nil {
		return r, err
	}
	if err = check.Expect(200); err != nil {
		return r, err
	}
	if check.Body != r.Body || check.Tag != "" && check.Tag != before {
		return r, errors.New("读取期间文件已变动，请重试")
	}
	after, err := c.propertyTag(ctx, name)
	if err != nil {
		return r, err
	}
	if after != before {
		return r, errors.New("读取期间文件已变动，请重试")
	}
	r.Tag = before
	return r, nil
}

func (c Client) propertyTag(ctx context.Context, name string) (string, error) {
	const query = `<propfind xmlns="DAV:"><prop><getetag/></prop></propfind>`
	r, err := c.Do(ctx, "PROPFIND", name, query, "0")
	if err != nil {
		return "", err
	}
	if err = r.Expect(207); err != nil {
		return "", fmt.Errorf("读取版本属性：%w", err)
	}
	var doc struct {
		XMLName xml.Name `xml:"DAV: multistatus"`
		Entries []struct {
			Href   string `xml:"DAV: href"`
			Status string `xml:"DAV: status"`
			Props  []struct {
				Status string `xml:"DAV: status"`
				Prop   struct {
					Tags []string `xml:"DAV: getetag"`
				} `xml:"DAV: prop"`
			} `xml:"DAV: propstat"`
		} `xml:"DAV: response"`
	}
	bad := fmt.Errorf("未取得可靠的文件版本标识（ETag）：%w", ErrLimited)
	if strings.Contains(r.Body, "<!DOCTYPE") || strings.Contains(r.Body, "<!ENTITY") || xml.Unmarshal([]byte(r.Body), &doc) != nil || len(doc.Entries) != 1 {
		return "", bad
	}
	item := doc.Entries[0]
	base, err := url.Parse(c.Target + name)
	if err != nil || item.Href == "" || item.Status != "" {
		return "", bad
	}
	u, err := base.Parse(item.Href)
	if err != nil || u.String() != base.String() {
		return "", bad
	}
	tag := ""
	for _, ps := range item.Props {
		fields := strings.Fields(ps.Status)
		if len(fields) < 2 || fields[1] != "200" {
			continue
		}
		for _, v := range ps.Prop.Tags {
			if tag != "" || !c.validTag(v) {
				return "", bad
			}
			tag = v
		}
	}
	if tag == "" {
		return "", bad
	}
	return tag, nil
}

func (c Client) cleanupProbe(ctx context.Context, name string, owned []string) error {
	r, e := c.Read(ctx, name)
	if r.Code == 404 {
		return nil
	}
	if e != nil {
		return e
	}
	if !slices.Contains(owned, r.Body) {
		return errors.New("内容已变化，已保留文件")
	}
	del, e := c.Do(ctx, "DELETE", name, "", r.Tag)
	if e != nil {
		return e
	}
	return del.Expect(200, 204, 404)
}

func (c Client) Probe(ctx context.Context) (err error) {
	for _, dir := range []string{"", "backups/"} {
		if e := c.Ensure(ctx, dir); e != nil {
			return e
		}
	}
	// Jianguoyun ignores If-None-Match on PUT. Its initial publish uses
	// MOVE with Overwrite: F instead, and checks the stored bytes.
	if c.Jianguoyun() {
		return nil
	}
	n := "probe-" + core.ID()
	a, b := core.ID(), core.ID()
	owned := []string{a, b, core.ID(), core.ID()}
	put := func(body, tag string) (int, error) { r, e := c.Do(ctx, "PUT", n, body, tag); return r.Code, e }
	code, e := put(a, "*")
	if e != nil {
		return fmt.Errorf("创建测试文件：%w", e)
	}
	if code != 201 {
		return fmt.Errorf("创建测试文件：%w", Failure{code, ""})
	}
	defer func() {
		if cleanup := c.cleanupProbe(ctx, n, owned); cleanup != nil {
			if err == nil {
				err = fmt.Errorf("未能清理 %s：%w", n, cleanup)
			} else if cleanup.Error() == err.Error() || errors.Is(cleanup, ErrLimited) && errors.Is(err, ErrLimited) {
				err = fmt.Errorf("%w。\n请核对目录中未清理的测试文件：\n%s", err, n)
			} else {
				err = fmt.Errorf("%w。未能清理 %s：%v", err, n, cleanup)
			}
		}
	}()
	expect := func(stage, body, tag string, codes ...int) error {
		code, e := put(body, tag)
		if e != nil {
			return fmt.Errorf("%s：%w", stage, e)
		}
		if !slices.Contains(codes, code) {
			if code >= 400 && code != 412 {
				return fmt.Errorf("%s：%w", stage, Failure{Code: code})
			}
			if tag == "*" && (code == 200 || code == 204) {
				return fmt.Errorf("服务未拒绝同名覆盖（HTTP %d），%w", code, ErrLimited)
			}
			return fmt.Errorf("%s（HTTP %d）：%w", stage, code, ErrLimited)
		}
		return nil
	}
	if e = expect("重复创建检测", b, "*", 412); e != nil {
		return e
	}
	v, e := c.Read(ctx, n)
	if e != nil {
		return e
	}
	if v.Body != a {
		return fmt.Errorf("首次回读内容不符：%w", ErrLimited)
	}
	if e = expect("条件更新检测", b, v.Tag, 200, 204); e != nil {
		return e
	}
	if e = expect("旧版本保护检测", a, v.Tag, 412); e != nil {
		return e
	}
	w, e := c.Read(ctx, n)
	if e != nil {
		return e
	}
	if w.Body != b || w.Tag == v.Tag {
		return fmt.Errorf("更新后版本或内容异常：%w", ErrLimited)
	}
	type attempt struct {
		code int
		body string
		err  error
	}
	ch := make(chan attempt, 2)
	for _, body := range owned[2:] {
		go func() { code, e := put(body, w.Tag); ch <- attempt{code, body, e} }()
	}
	left, right := <-ch, <-ch
	for _, v := range []attempt{left, right} {
		if v.err != nil {
			return fmt.Errorf("并发检测：%w", v.err)
		}
	}
	if left.code == 412 {
		left, right = right, left
	}
	if right.code != 412 || left.code != 200 && left.code != 204 {
		return fmt.Errorf("并发保护检测（HTTP %d、%d）：%w", left.code, right.code, ErrLimited)
	}
	final, e := c.Read(ctx, n)
	if e != nil {
		return e
	}
	if final.Body != left.body || final.Tag == w.Tag {
		return fmt.Errorf("并发写入后回读异常：%w", ErrLimited)
	}
	return nil
}
func (c Client) Decode(r Reply) (core.Package, error) {
	plain, e := core.Crypt(r.Body, c.Key, false)
	if e != nil {
		return core.Package{}, e
	}
	return core.Parse(plain)
}
func (c Client) History(ctx context.Context) ([]string, error) {
	list, e := c.List(ctx, "backups/", "1")
	if e != nil {
		return nil, e
	}
	list = slices.DeleteFunc(list, func(n string) bool { return !history.MatchString(n) })
	slices.Sort(list)
	slices.Reverse(list)
	return list, nil
}
func (c Client) Backup(ctx context.Context, r Reply, p core.Package) error {
	list, e := c.History(ctx)
	if e != nil {
		return e
	}
	now := time.Now().UTC()
	today := now.Format(time.DateOnly)
	for _, n := range list {
		if strings.HasPrefix(n, today) {
			v, e := c.Read(ctx, "backups/"+n)
			if e != nil {
				return e
			}
			q, e := c.Decode(v)
			if e == nil && q.Dataset == p.Dataset && n == today+"-"+q.ID+".due" && q.Version <= p.Version {
				return nil
			}
		}
	}
	name := "backups/" + today + "-" + p.ID + ".due"
	if c.Jianguoyun() && slices.Contains(list, strings.TrimPrefix(name, "backups/")) {
		return errors.New("同名历史备份未通过核验，已停止写入")
	}
	put, e := c.Do(ctx, "PUT", name, r.Body, "*")
	if e != nil {
		return e
	}
	if e = put.Expect(201, 412); e != nil {
		return e
	}
	v, e := c.Read(ctx, name)
	if e != nil || v.Body != r.Body {
		return errors.New("历史备份验证失败，已暂停更新")
	}
	for _, n := range list {
		if n[:10] <= now.AddDate(0, 0, -30).Format(time.DateOnly) {
			old, e := c.Read(ctx, "backups/"+n)
			if e != nil {
				continue
			}
			q, e := c.Decode(old)
			if e != nil || q.Dataset != p.Dataset || n[11:] != q.ID+".due" || q.Version >= p.Version {
				continue
			}
			del, e := c.Do(ctx, "DELETE", "backups/"+n, "", old.Tag)
			if e != nil || del.Expect(200, 204) != nil {
				return errors.New("历史清理失败，请检查权限")
			}
		}
	}
	return nil
}
func (c Client) Write(ctx context.Context, p core.Package, previous Reply) (Reply, error) {
	raw, e := core.Crypt(core.JSON(p), c.Key, true)
	if e != nil {
		return Reply{}, e
	}
	var r Reply
	if c.Jianguoyun() {
		r, e = c.publishJianguoyun(ctx, raw, previous)
	} else {
		r, e = c.Do(ctx, "PUT", "state.due", raw, previous.Tag)
	}
	if e == nil && r.Code == 412 {
		return r, Failure{412, ""}
	}
	check, err := c.Read(ctx, "state.due")
	if err == nil && check.Body == raw {
		return check, nil
	}
	if e != nil {
		return r, e
	}
	if e = r.Expect(200, 201, 204); e != nil {
		return r, e
	}
	return check, errors.New("回读未确认，已保留本机修改")
}

// Archive uploads only a new random file and verifies the exact ciphertext.
// It never changes state.due and never rotates existing files.
func (c Client) Archive(ctx context.Context, p core.Package) (string, error) {
	raw, e := core.Crypt(core.JSON(p), c.Key, true)
	if e != nil {
		return "", e
	}
	if e = c.Ensure(ctx, ""); e != nil {
		return "", e
	}
	n := "archive-" + core.ID() + ".due"
	r, e := c.Do(ctx, "PUT", n, raw, "*")
	if e != nil {
		return "", e
	}
	if e = r.Expect(201); e != nil {
		return "", e
	}
	r, e = c.Do(ctx, "GET", n, "", "")
	if e != nil || r.Code != 200 || r.Body != raw {
		return "", errors.New("独立备份未能回读，请核对目录")
	}
	return n, nil
}
