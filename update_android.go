package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed android/repository.txt
var repository string

type releaseAsset struct {
	Name, Digest string
	Size         int64
	URL          string `json:"browser_download_url"`
}
type update struct {
	version, notes string
	asset          releaseAsset
}

var semver = regexp.MustCompile(`^v([1-9][0-9]{0,4}|0)\.(0|[1-9][0-9]?)\.(0|[1-9][0-9]?)$`)

func versionCode(tag string) int {
	if !semver.MatchString(tag) {
		return -1
	}
	var major, minor, patch int
	fmt.Sscanf(tag, "v%d.%d.%d", &major, &minor, &patch)
	return major*10000 + minor*100 + patch
}

func fetch(c context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(c, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Due/"+appVersion)
	client := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" {
			return errors.New("更新地址异常")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接 GitHub，请检查网络后重试")
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		if resp.StatusCode == 404 {
			return nil, errors.New("暂未找到公开的正式版本")
		}
		return nil, fmt.Errorf("GitHub 请求失败（%d），请稍后重试", resp.StatusCode)
	}
	return resp.Body, nil
}
func latest() (*update, error) {
	repo := strings.TrimSpace(repository)
	if !regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$`).MatchString(repo) {
		return nil, errors.New("此本地构建未配置 GitHub 仓库")
	}
	c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	body, err := fetch(c, "https://api.github.com/repos/"+repo+"/releases/latest")
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var r struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Body              string
		Assets            []releaseAsset
	}
	data, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil || json.Unmarshal(data, &r) != nil || r.Draft || r.Prerelease || versionCode(r.Tag) < 0 {
		return nil, errors.New("无法识别 GitHub 版本信息")
	}
	if versionCode(r.Tag) <= versionCode("v"+appVersion) {
		return nil, nil
	}
	v := r.Tag[1:]
	name := "due-" + v + ".apk"
	for _, a := range r.Assets {
		if a.Name == name && a.URL == "https://github.com/"+repo+"/releases/download/"+r.Tag+"/"+name && a.Size > 0 && a.Size <= 256<<20 && regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(a.Digest) {
			notes := strings.TrimSpace(strings.ReplaceAll(r.Body, "\r", ""))
			if notes == "" {
				notes = "此版本未填写更新日志。"
			}
			if len([]rune(notes)) > 4000 {
				notes = string([]rune(notes)[:4000]) + "…"
			}
			return &update{v, notes, a}, nil
		}
	}
	return nil, errors.New("未找到匹配的 APK 或校验信息，请稍后重试")
}

func (u *update) download(c context.Context, dir string, progress func(int)) error {
	body, err := fetch(c, u.asset.URL)
	if err != nil {
		return err
	}
	defer body.Close()
	f, err := os.CreateTemp(dir, "due-*.part")
	if err != nil {
		return errors.New("无法创建安装包，请检查存储空间")
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	out := io.MultiWriter(f, hash)
	var total int64
	for total < u.asset.Size {
		n, e := io.CopyN(out, body, min(512<<10, u.asset.Size-total))
		if e != nil {
			return errors.New("下载中断，请检查网络和存储空间")
		}
		total += n
		progress(int(total * 100 / u.asset.Size))
	}
	if n, e := io.CopyN(io.Discard, body, 1); n != 0 || e != io.EOF || fmt.Sprintf("sha256:%x", hash.Sum(nil)) != u.asset.Digest {
		return errors.New("安装包校验失败，已停止安装")
	}
	if f.Close() != nil || os.Rename(f.Name(), filepath.Join(dir, "due-update.apk")) != nil {
		return errors.New("无法保存安装包")
	}
	return nil
}

var available = ui.NewSignal[*update](nil)
var updateStatusText = ui.NewSignal("")
var updating = ui.NewSignal(false)
var stopDownload context.CancelFunc
var ready = ui.NewSignal(false)

func checkRelease() {
	if updating.Get() {
		return
	}
	updating.Set(true)
	ready.Set(false)
	available.Set(nil)
	updateStatusText.Set("正在检查更新…")
	go func() {
		u, err := latest()
		ctx.Post(func() {
			updating.Set(false)
			available.Set(u)
			switch {
			case err != nil:
				updateStatusText.Set(err.Error())
			case u == nil:
				updateStatusText.Set("已是最新版本")
			default:
				updateStatusText.Set("")
			}
		})
	}()
}
func startUpdate(u *update) {
	if updating.Get() {
		return
	}
	// MyGo maps TMPDIR directly to Activity.cacheDir. PathCache adds the app name.
	dir := os.TempDir()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	stopDownload = cancel
	updateStatusText.Set("正在下载 0%")
	updating.Set(true)
	go func() {
		err := u.download(c, dir, func(p int) { ctx.Post(func() { updateStatusText.Set(fmt.Sprintf("正在下载 %d%%", p)) }) })
		ctx.Post(func() {
			defer cancel()
			stopDownload = nil
			updating.Set(false)
			switch {
			case c.Err() == context.Canceled:
				updateStatusText.Set("已取消下载")
			case c.Err() != nil:
				updateStatusText.Set("下载超时，请重试")
			case err != nil:
				updateStatusText.Set(err.Error())
			default:
				ready.Set(true)
				updateStatusText.Set("校验通过，请确认安装。首次安装需允许此来源。")
				if foreground {
					installUpdate(u)
				}
			}
		})
	}()
}
func installUpdate(u *update) {
	if err := mygo.Shell.OpenExternal("due-install:" + u.version); err != nil {
		ready.Set(false)
		updateStatusText.Set("无法安装，请检查版本、签名及系统安装权限")
	}
}

func updatePanel() {
	ui.Dynamic(func() {
		u := available.Get()
		busy := updating.Get()
		if !busy {
			menuItem("Update", "检查更新", "v"+appVersion, checkRelease)
		}
		if u != nil {
			noteCard("发现新版本 "+u.version, fmt.Sprintf("更新日志 · %.1f MB\n\n%s", float64(u.asset.Size)/(1<<20), u.notes))
		}
		if msg := updateStatusText.Get(); msg != "" {
			sub(msg)
		}
		switch {
		case busy:
			if stopDownload != nil {
				soft("取消下载", func() {
					if stopDownload != nil {
						stopDownload()
					}
				})
			}
		case u != nil:
			if ready.Get() {
				call("继续安装", func() { installUpdate(u) })
			} else {
				call("下载并安装", func() { startUpdate(u) })
			}
			soft("稍后再说", func() { available.Set(nil); updateStatusText.Set("") })
		default:
			sub("手动检查时连接 GitHub，仅获取公开版本信息。")
		}
	})
}
