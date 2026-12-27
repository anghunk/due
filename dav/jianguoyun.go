package dav

import (
	"context"
	"due/core"
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Never downgrade another provider on the basis of a failed probe.
func (c Client) Jianguoyun() bool {
	u, err := url.Parse(c.Target)
	return err == nil && u.Scheme == "https" && u.User == nil &&
		strings.EqualFold(u.Hostname(), "dav.jianguoyun.com") &&
		(u.Port() == "" || u.Port() == "443")
}

const uuidPattern = "[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}"

var (
	oldProbe  = regexp.MustCompile("^probe-" + uuidPattern + "$")
	stageName = regexp.MustCompile("^due-init-" + uuidPattern + "[.]tmp$")
	// Jianguoyun returns opaque, unquoted tags. Replay the exact value.
	bareTag = regexp.MustCompile("^[A-Za-z0-9._:+~-]{1,256}$")
)

func (c Client) validTag(tag string) bool {
	return strong.MatchString(tag) || c.Jianguoyun() && bareTag.MatchString(tag)
}

// CheckEmpty runs both before showing a recovery key and right before
// creating a library. Keep old probe files untouched, including on failure.
func (c Client) CheckEmpty(ctx context.Context) error {
	list, err := c.List(ctx, "", "1")
	if err != nil {
		return err
	}
	history, err := c.List(ctx, "backups/", "1")
	if err != nil {
		return err
	}
	if len(history) != 0 {
		return errors.New("主文件缺失，请先查看云端历史")
	}
	hasBackups := false
	for _, name := range list {
		switch {
		case name == "backups" && !hasBackups:
			hasBackups = true
		case c.Jianguoyun() && (oldProbe.MatchString(name) || stageName.MatchString(name)):
			continue
		case strings.HasPrefix(name, "probe-"):
			return errors.New("同步目录中有旧的 probe- 文件。请核对并移出此前的测试文件，或选择新的空目录。")
		default:
			return errors.New("主文件缺失或目录非空，请核对路径或从历史找回")
		}
	}
	if !hasBackups {
		return errors.New("未找到备份目录，请重新连接")
	}
	return nil
}

func (c Client) publishJianguoyun(ctx context.Context, raw string, previous Reply) (Reply, error) {
	if previous.Code == 404 && previous.Tag == "*" {
		// PUT is safe only to a fresh random path. Never retry a failed
		// no-overwrite MOVE as a direct PUT to the shared file.
		name := "due-init-" + core.ID() + ".tmp"
		put, err := c.Do(ctx, "PUT", name, raw, "*")
		if err != nil {
			return Reply{}, err
		}
		if err := put.Expect(201); err != nil {
			return Reply{}, err
		}
		stage, err := c.Read(ctx, name)
		if err != nil {
			return Reply{}, err
		}
		if stage.Code != 200 || stage.Body != raw {
			return Reply{}, errors.New("坚果云临时文件回读不一致，已停止建库")
		}
		r, err := c.Do(ctx, "MOVE", name, "", "state.due")
		if err == nil && (r.Code == 409 || r.Code == 412) {
			return r, errors.New("坚果云目录已变化，请重新连接并核对云库")
		}
		return r, err
	}
	if previous.Code != 200 || !c.validTag(previous.Tag) || previous.Body == "" {
		return Reply{}, ErrLimited
	}
	// Taking the backup and persisting the local attempt can take seconds.
	// Recheck both the tag and bytes before the conditional update.
	current, err := c.Read(ctx, "state.due")
	if err != nil {
		return Reply{}, err
	}
	if current.Tag != previous.Tag || current.Body != previous.Body {
		return Reply{}, Failure{Code: 412}
	}
	return c.Do(ctx, "PUT", "state.due", raw, previous.Tag)
}
