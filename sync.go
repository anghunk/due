//go:build js || android

package main

import (
	"context"
	"due/core"
	"due/dav"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	running           bool
	connecting        = ui.NewSignal(false)
	stop              context.CancelFunc
	next, limit, poll time.Time
	failures          int
	lastError         string
)

func updateStatus() {
	c := state.Cloud
	v := "仅本机"
	switch {
	case c == nil:
	case c.Conflict != nil:
		v = "需要处理"
	case running:
		v = "同步中"
	case c.Paused:
		v = "已暂停"
	case cred.Key == "":
		v = "待解锁"
	case lastError != "" || c.Failure != "":
		v = "同步失败"
	case len(state.Pending) > 0 || !online() || c.Success == "":
		v = "待同步"
	default:
		v = "已同步"
	}
	status.Set(v)
}
func schedule(delay time.Duration) { next = time.Now().Add(delay) }
func cancelSync() {
	if stop != nil {
		stop()
	}
}
func tick() {
	if !foreground || state.Rev == 0 {
		return
	}
	maintain()
	if strings.HasPrefix(router.Path(), "/restore/") {
		return
	}
	if c := state.Cloud; c == nil || c.Paused || cred.Key == "" || c.Conflict != nil || running || writing || !online() {
		return
	}
	now := time.Now()
	if now.Before(limit) {
		return
	}
	if now.After(poll) || !next.IsZero() && now.After(next) {
		startSync(syncAuto)
	}
}
func client(c *Connection, k Credentials) dav.Client {
	return dav.Client{Target: c.Target, User: c.User, Password: k.Password, Key: k.Key, Debug: mygo.IsDev()}
}
func syncFailure(e error) {
	lastError = e.Error()
	notice.Set(lastError)
	updateStatus()
	delay := []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute, 5 * time.Minute}[min(3, failures)]
	failures++
	var f dav.Failure
	if errors.As(e, &f) {
		if f.Code == 401 || f.Code == 403 || f.Code == 507 || f.Code == 404 {
			delay = 365 * 24 * time.Hour
		}
		if n, err := strconv.Atoi(f.Retry); err == nil {
			delay = max(delay, time.Duration(n)*time.Second)
		} else if t, err := http.ParseTime(f.Retry); err == nil {
			delay = max(delay, time.Until(t))
		}
	}
	limit = time.Now().Add(delay)
	schedule(delay)
}

type result struct {
	p        core.Package
	tag      string
	conflict bool
	backup   string
}

func transfer(cx context.Context, c dav.Client, s State, chosen *core.Data, reviewed *core.Package, prepare func(core.Package) error) (result, error) {
	var out result
	for attempt := 0; attempt < 4; attempt++ {
		r, e := c.Read(cx, "state.due")
		create := reviewed != nil && reviewed.Version == 0
		var remote core.Package
		if create {
			if r.Code != 404 {
				return out, errors.New("目录已变化，请重新连接")
			}
			if e := c.CheckEmpty(cx); e != nil {
				return out, e
			}
			remote = *reviewed
			r.Tag = "*"
		} else {
			if e != nil {
				return out, e
			}
			remote, e = c.Decode(r)
			if e != nil {
				return out, e
			}
			if reviewed != nil && changed(remote, *reviewed) {
				if s.Cloud != nil && s.Cloud.Conflict != nil && s.Cloud.Target == c.Target && s.Cloud.Base.Dataset == remote.Dataset && s.Cloud.Conflict.Version < remote.Version {
					return result{p: remote, tag: r.Tag, conflict: true}, nil
				}
				return out, errors.New("远端已变化，请重新核对")
			}
		}
		var data core.Data
		if chosen != nil {
			data = *chosen
		} else {
			base := s.Cloud.Base
			if remote.Dataset != base.Dataset || remote.Version < base.Version || remote.Version == base.Version && changed(remote, base) || remote.Version == base.Version+1 && remote.Parent != base.ID {
				return out, errors.New("远端版本或库标识异常，请重新配对")
			}
			m := core.Merger{}
			data = m.Merge(base.Data, s.Data, remote.Data)
			if m.Pending > 0 {
				return result{p: remote, tag: r.Tag, conflict: true}, nil
			}
		}
		if e = data.Check(); e != nil {
			return out, e
		}
		if !create && !changed(data, remote.Data) {
			return result{p: remote, tag: r.Tag}, nil
		}
		if !create {
			if e = c.Backup(cx, r, remote); e != nil {
				return out, e
			}
			out.backup = stamp()
		}
		p := core.Package{Schema: 1, Dataset: remote.Dataset, ID: core.ID(), Version: remote.Version + 1, Export: stamp(), Data: data}
		if !create {
			p.Parent = remote.ID
		}
		if e = prepare(p); e != nil {
			return out, e
		}
		check, e := c.Write(cx, p, r)
		if e != nil {
			var f dav.Failure
			if errors.As(e, &f) && f.Code == 412 && chosen == nil {
				continue
			}
			return out, e
		}
		out.p = p
		out.tag = check.Tag
		return out, nil
	}
	return out, errors.New("远端持续变化，请稍后重试")
}

type syncReason int

const (
	syncAuto syncReason = iota
	syncManual
	syncPair
	syncResolve
)

func startSync(reason syncReason) {
	c := state.Cloud
	switch {
	case running:
		return
	case c == nil:
		notice.Set("请先在「我的 → 数据与同步」连接 WebDAV")
		return
	case writing:
		notice.Set("正在保存，请稍后再试")
		return
	case cred.Key == "":
		notice.Set("请先在「我的 → 数据与同步」解锁云库")
		return
	case c.Conflict != nil:
		if reason == syncManual {
			resolve(c)
		}
		return
	case !online():
		notice.Set("当前离线，联网后再同步")
		return
	}
	if reason == syncManual {
		notice.Set("")
	}
	runSync(client(c, cred), nil, nil, reason)
}
func resolve(c *Connection) {
	if cred.Key == "" {
		notice.Set("请先解锁")
		return
	}
	review(*c.Conflict, c.Base.Data, func(d core.Data) {
		if state.Cloud != nil && state.Cloud.Generation == c.Generation && state.Cloud.Conflict != nil && state.Cloud.Conflict.ID == c.Conflict.ID {
			runSync(client(c, cred), &d, c.Conflict, syncResolve)
		}
	})
}
func runSync(c dav.Client, chosen *core.Data, source *core.Package, reason syncReason) {
	if running || writing || !foreground {
		return
	}
	pair := reason == syncPair
	if pair {
		connecting.Set(true)
		notice.progress("正在同步…")
	}
	start := state
	anchor := start.Rev
	running = true
	next = time.Time{}
	poll = time.Now().Add(time.Minute)
	updateStatus()
	cx, cancel := context.WithCancel(context.Background())
	stop = cancel
	go func() {
		token, e := bridge("lock", core.ID())
		locked := e == nil
		var out result
		if locked {
			current, err := read()
			if err != nil || current.Rev != start.Rev {
				e = errors.New("其他页面已修改，请刷新核对")
			} else {
				// Reserve the exact operation range before a conditional PUT. This also
				// fences other tabs and protects the previous data before a pairing write.
				prepare := func(p core.Package) error {
					ch := make(chan error, 1)
					ctx.Post(func() {
						if cx.Err() != nil || state.Rev != anchor || writing {
							ch <- errors.New("版本已变化，已暂停写入，请重试")
							return
						}
						q := state
						if chosen != nil && q.Attempt == nil {
							protect(&q)
						}
						q.Attempt = &Attempt{p.ID, p.Parent, p.Dataset, slices.Clone(start.Pending)}
						save(q, token, func(err error) {
							if err == nil {
								anchor = q.Rev + 1
							}
							ch <- err
						})
					})
					return <-ch
				}
				out, e = transfer(cx, c, start, chosen, source, prepare)
			}
		}
		ctx.Post(func() {
			complete := func(err error) {
				if pair {
					connecting.Set(false)
					if notice.message.Peek() == "正在同步…" {
						notice.Set("")
					}
				}
				running = false
				stop = nil
				cancel()
				if locked {
					go bridge("unlock", token)
				}
				if err != nil {
					syncFailure(err)
				} else {
					failures = 0
					limit = time.Time{}
					lastError = ""
				}
				updateStatus()
			}
			if cx.Err() != nil || !foreground {
				complete(nil)
				return
			}
			if e != nil {
				complete(e)
				refresh()
				return
			}
			newEdits := state.Rev != anchor
			if writing || newEdits && (pair || chosen != nil || state.Cloud == nil || state.Cloud.Generation != start.Cloud.Generation || state.Cloud.Base.ID != start.Cloud.Base.ID || state.Cloud.Paused != start.Cloud.Paused) {
				complete(errors.New("同步期间有新修改，已保留待传，稍后重新核对"))
				return
			}
			q := state
			conn := Connection{Target: c.Target, User: c.User, Generation: core.ID()}
			if !pair {
				conn = *q.Cloud
			}
			merged := out.p.Data
			if newEdits && !out.conflict {
				m := core.Merger{}
				merged = m.Merge(start.Data, q.Data, out.p.Data)
				if m.Pending > 0 {
					out.conflict = true
				}
			}
			if out.conflict {
				conn.Conflict = &out.p
				conn.Choices = nil
			} else {
				if (chosen != nil || changed(q.Data, out.p.Data)) && (q.Attempt == nil || q.Attempt.VersionID != out.p.ID || chosen == nil) {
					protect(&q)
				}
				q.Attempt = nil
				q.Data = merged
				q.Dataset = out.p.Dataset
				q.Pending = slices.DeleteFunc(slices.Clone(q.Pending), func(id string) bool { return slices.Contains(start.Pending, id) })
				if len(q.Pending) > 0 {
					schedule(3 * time.Second)
				}
				conn.Base = out.p
				conn.Conflict = nil
				conn.Choices = nil
				conn.Success = stamp()
				conn.ETag = out.tag
				conn.Failure = ""
				if out.backup != "" {
					conn.Backup = out.backup
				}
			}
			q.Cloud = &conn
			save(q, token, func(err error) {
				if err == nil && pair {
					cred = Credentials{c.Password, c.Key}
					secret(conn.Generation, []byte(core.JSON(cred)))
					if start.Cloud != nil {
						secret(start.Cloud.Generation, []byte{})
					}
				}
				complete(err)
				if err == nil {
					if chosen != nil && strings.HasPrefix(router.Path(), "/restore") {
						back()
					}
					if out.conflict {
						notice.Set("两端有不同修改，请查看差异")
					} else if pair {
						showSuccess("已连接，首次同步完成")
					} else if chosen != nil {
						showSuccess("已核对并保存")
					} else if reason == syncManual && len(q.Pending) == 0 && foreground && notice.message.Peek() == "" {
						showSuccess("同步完成")
					}
				}
			})
		})
	}()
}
func offerArchive(c dav.Client) {
	ask("独立加密备份", c.Target+"\n如有需要会创建目录。仅上传全新文件并回读，不同步或清理。", "设置独立密钥", func() {
		ctx.Post(func() { keyForm(func(k string) { c.Key = k; archive(c) }) })
	})
}

func connectDAV(c dav.Client, unlocked func()) {
	if running || writing || !foreground {
		notice.Set("请等当前操作结束后重试")
		return
	}
	if !online() {
		notice.Set("当前设备离线，请检查飞行模式或网络连接后重试")
		return
	}
	running = true
	updateStatus()
	notice.Set("")
	connecting.Set(true)
	revision := state.Rev
	cx, cancel := context.WithCancel(context.Background())
	stop = cancel
	go func() {
		e := c.Probe(cx)
		var p core.Package
		var r dav.Reply
		if e == nil {
			r, e = c.Read(cx, "state.due")
			if r.Code == 404 {
				e = c.CheckEmpty(cx)
			}
		}
		if e == nil && r.Code == 200 && c.Key != "" {
			p, e = c.Decode(r)
		}
		ctx.Post(func() {
			running = false
			stop = nil
			connecting.Set(false)
			updateStatus()
			defer cancel()
			if cx.Err() != nil || !foreground || router.Path() != "/cloud" {
				return
			}
			if state.Rev != revision || writing {
				notice.Set("本机数据已变化，请重新连接")
				return
			}
			if e != nil {
				var failure dav.Failure
				switch {
				case errors.As(e, &failure) && failure.Code == 401:
					notice.Set("登录失败，请检查用户名和应用密码（401）")
				case errors.As(e, &failure) && failure.Code == 403:
					notice.Set("无法访问同步文件夹，请检查读写权限（403）")
				case errors.Is(e, dav.ErrLimited) && !strings.Contains(e.Error(), "清理"):
					notice.Set("此服务不支持安全同步。可在高级选项中单独备份，本机数据未变。")
				default:
					report(e)
				}
				return
			}
			if r.Code == 200 && c.Key == "" {
				unlockLibrary(c, r, unlocked)
				return
			}
			if r.Code == 200 && p.Version == 0 {
				notice.Set("云端数据版本异常，已停止同步")
				return
			}
			pairLibrary(c, p, unlocked)
		})
	}()
}

// Ask for a recovery key only after finding an encrypted library. Retrying an
// incorrect key uses the same response without repeating the WebDAV probe.
func unlockLibrary(c dav.Client, r dav.Reply, unlocked func()) {
	revision := state.Rev
	dialog = func() {
		key, msg := val(""), val("")
		title("解锁云端数据")
		sub("此目录已有加密数据。请输入首次同步时保存的恢复密钥。")
		keepVisible(ui.TextInput(key).Password(true).Placeholder("恢复密钥").Style(inputLook(), s.Width(s.Fill)))
		ui.Text(msg).Style(s.FontSize(14), s.TextColor(red()))
		row(func() {
			link("取消", func() { modal.Set(false) })
			spacer()
			btn("解锁并同步", func() {
				c.Key = strings.TrimSpace(key.Peek())
				if core.KeyID(c.Key) == "" {
					msg.Set("请填写完整的恢复密钥")
					return
				}
				p, e := c.Decode(r)
				if e != nil {
					msg.Set(e.Error())
					return
				}
				if p.Version == 0 {
					msg.Set("云端数据版本异常，已停止同步")
					return
				}
				modal.Set(false)
				ctx.Post(func() {
					if state.Rev != revision || writing || running || !foreground || router.Path() != "/cloud" {
						notice.Set("状态已变化，请重新连接")
						return
					}
					pairLibrary(c, p, unlocked)
				})
			})
		})
	}
	modal.Set(true)
}

func pairLibrary(c dav.Client, p core.Package, unlocked func()) {
	old := state.Cloud
	if old != nil && old.Target == c.Target && old.User == c.User {
		if p.Version == 0 || old.Base.Dataset != p.Dataset || old.Base.Version > p.Version || old.Base.Version == p.Version && changed(old.Base, p) {
			notice.Set("原目录主文件缺失或身份异常，禁止覆盖")
			return
		}
		cred = Credentials{c.Password, c.Key}
		secret(old.Generation, []byte(core.JSON(cred)))
		lastError = ""
		unlocked()
		redraw()
		updateStatus()
		startSync(syncManual)
		return
	}
	submit := func(data core.Data) { runSync(c, &data, &p, syncPair) }
	if p.Version == 0 {
		// Keep the new recovery key available before the first conditional
		// write, including if the browser closes or read-back fails.
		p = pack(state)
		p.Dataset = core.ID()
		revision := state.Rev
		c.Key = core.Key()
		dialog = func() {
			title("保存恢复密钥")
			if old != nil {
				sub("将切换同步位置，原目录的数据会保留。")
			}
			sub(fmt.Sprintf("将本机 %d 条事项和相关记录加密同步到 %s。换设备或重新打开网页时需要这串密钥，丢失后无法找回。", len(p.Data.Items), c.Target))
			ui.TextArea(val(c.Key)).ReadOnly(true).Style(s.Width(s.Fill), s.Height(82))
			copyLabel := val("复制密钥")
			tap(func() {
				ctx.WriteClipboardThen(c.Key, func(e error) {
					if e != nil {
						copyLabel.Set("请长按密钥手动复制")
					} else {
						copyLabel.Set("已复制，请妥善保存")
					}
				})
			}).Children(func() { ui.Text(copyLabel).Style(s.TextColor(green()), s.FontSize(15)) })
			row(func() {
				link("取消", func() { modal.Set(false) })
				spacer()
				btn("已保存，开始同步", func() {
					modal.Set(false)
					if state.Rev != revision || writing || running || !foreground || router.Path() != "/cloud" {
						notice.Set("状态已变化，请重新连接")
						return
					}
					submit(p.Data)
				})
			})
		}
		modal.Set(true)
		return
	}
	// A fresh device can adopt the entire remote snapshot without merging
	// default categories back into it. Never discard local edits or history.
	fresh := len(state.Pending) == 0 && state.Attempt == nil && !changed(state.Data, core.Fresh())
	if old == nil && (fresh || !changed(state.Data, p.Data)) {
		submit(p.Data)
		return
	}
	if old == nil && p.Version == 1 && !changed(p.Data, core.Fresh()) {
		submit(state.Data)
		return
	}
	base := core.Data{}
	if fresh {
		base = state.Data
	}
	review(p, base, submit)
}

const defaultSyncDir = "due-sync"

func cloudPage() func() {
	return func() {
		base, dir, user, password, key := val(""), val(defaultSyncDir), val(""), val(""), val("")
		loadTarget := func(c *Connection) {
			if c == nil {
				return
			}
			base.Set(strings.TrimSuffix(c.Target, "/"))
			raw := base.Peek()
			i := strings.LastIndex(raw, "/")
			part, _ := url.PathUnescape(raw[i+1:])
			dir.Set(part)
			base.Set(raw[:i+1])
			user.Set(c.User)
		}
		loadTarget(state.Cloud)
		heading("数据与同步", true, nil)
		showConfig := ui.NewSignal(false)
		advanced := ui.NewSignal(false)
		resetForm := func() {
			loadTarget(state.Cloud)
			password.Set("")
			key.Set("")
			showConfig.Set(false)
			advanced.Set(false)
		}
		ui.Watch(func() string {
			rev.Get()
			if state.Cloud != nil {
				return state.Cloud.Generation
			}
			return ""
		}, func(_, _ string) { resetForm() })
		ui.Dynamic(func() {
			rev.Get()
			c := state.Cloud
			if connecting.Get() {
				noteCard("正在连接并同步…", "请保持应用在前台，完成后会自动更新。")
				return
			}
			if c == nil || showConfig.Get() {
				if c != nil {
					soft("取消更改", func() { resetForm() })
				}
				connectionForm(base, dir, user, password, key, advanced, resetForm)
				return
			}
			if cred.Key == "" {
				noteCard("解锁 WebDAV", c.User+" · "+c.Target)
				passwordField("应用密码", password)
				passwordField("恢复密钥", key)
				call("解锁并同步", func() {
					if password.Peek() == "" {
						notice.Set("请填写应用密码")
						return
					}
					k := strings.TrimSpace(key.Peek())
					if core.KeyID(k) == "" {
						notice.Set("请填写完整的恢复密钥")
						return
					}
					connectDAV(client(c, Credentials{Password: password.Peek(), Key: k}), resetForm)
				})
				soft("更换账号或目录", func() { resetForm(); showConfig.Set(true) })
				return
			}
			desc := fmt.Sprintf("%d 项待同步", len(state.Pending))
			if c.Success != "" {
				desc = "上次同步 " + localTime(c.Success)
				if len(state.Pending) > 0 {
					desc += fmt.Sprintf(" · %d 项待同步", len(state.Pending))
				}
			}
			if !online() {
				desc += " · 离线"
			}
			noteCard(status.Get(), desc)
			stack(func() {
				menuLine("Cloud", "WebDAV", c.User, 62, func() { showConfig.Set(true) })
				menuLine("RefreshCw", "自动同步", map[bool]string{true: "已暂停", false: "已开启"}[c.Paused], 62, func() {
					cancelSync()
					q := state
					a := *q.Cloud
					a.Paused = !a.Paused
					q.Cloud = &a
					save(q, "", func(e error) { report(e); schedule(0) })
				})
				menuLine("History", "最近的云端备份", localTime(c.Backup), 62, cloudHistory)
				menuLine("KeyRound", "恢复密钥", "查看说明", 62, func() {
					detail := "密钥用于解锁同一个云库。请单独保管，切勿随备份发送。"
					if cred.Key != "" {
						detail += "\n密钥标识 " + core.KeyID(cred.Key)
					}
					ask("恢复密钥", detail, "知道了", func() {})
				})
			})
			if client(c, cred).Jianguoyun() {
				sub("坚果云 · 保存后请保持前台，等显示「已同步」再换设备编辑。")
			} else {
				sub("其他设备连接同一目录后，用恢复密钥解锁即可同步。")
			}
			if c.Conflict != nil {
				m := core.Merger{}
				m.Merge(c.Base.Data, state.Data, c.Conflict.Data)
				sub(fmt.Sprintf("待核对差异 %d 处", len(m.Diff)))
			}
			if lastError != "" {
				sub(lastError)
			}
			if c.Conflict != nil {
				call("查看差异", func() { resolve(c) })
			} else {
				call("立即同步", func() { startSync(syncManual) })
			}
		})
		ui.Dynamic(func() {
			rev.Get()
			c := state.Cloud
			if c == nil || showConfig.Get() || connecting.Get() {
				return
			}
			row(func() {
				danger("断开连接", func() {
					ask("断开连接", fmt.Sprintf("尚有 %d 项待传，建议先导出。保留本机和云端内容。", len(state.Pending)), "断开", func() {
						cancelSync()
						q := state
						q.Cloud = nil
						q.Attempt = nil
						save(q, "", func(e error) {
							if e != nil {
								report(e)
								return
							}
							secret(c.Generation, []byte{})
							cred = Credentials{}
							password.Set("")
							key.Set("")
							lastError = ""
						})
					})
				})
			})
		})
		row(func() { soft("导出本机备份", func() { open("/files") }) })
	}
}

func passwordField(label string, v *value) {
	stack(func() {
		labelText(label)
		keepVisible(ui.TextInput(v).Password(true).Style(inputLook(), s.Width(s.Fill)))
	})
}

func connectionForm(base, dir, user, password, key *value, advanced *ui.Signal[bool], resetForm func()) {
	text("连接 WebDAV", 19, ink()).Style(s.FontWeight(650))
	sub("连接后自动同步事项、分类和续期记录。")
	field("WebDAV 地址（HTTPS）", base)
	field("用户名", user)
	passwordField("应用密码", password)
	targetDir := func() string {
		name := strings.TrimSpace(dir.Get())
		if name == "" {
			return defaultSyncDir
		}
		return name
	}
	withTarget := func(fn func(dav.Client)) {
		target, e := dav.Target(base.Peek(), targetDir())
		if e != nil {
			report(e)
			return
		}
		if strings.TrimSpace(user.Peek()) == "" || password.Peek() == "" {
			notice.Set("请填写用户名与应用密码")
			return
		}
		fn(dav.Client{Target: target, User: user.Peek(), Password: password.Peek(), Key: strings.TrimSpace(key.Peek()), Debug: mygo.IsDev()})
	}
	ui.Text(func() string {
		return "同步文件夹：" + targetDir() + "（不存在时自动创建）"
	}).Style(s.TextColor(muted()), s.FontSize(14))
	call("连接并同步", func() {
		withTarget(func(c dav.Client) {
			dir.Set(targetDir())
			if old := state.Cloud; old != nil && old.Target == c.Target && old.User == c.User && c.Key == "" {
				c.Key = cred.Key
			}
			connectDAV(c, resetForm)
		})
	})
	tap(func() { advanced.Set(!advanced.Peek()) }).Style(s.Width(s.Fill), s.Justify(s.Start), s.Padding(0, 0)).Children(func() {
		text("高级选项", 15, green())
		ui.Dynamic(func() {
			if advanced.Get() {
				symbol("ChevronUp", 17, green())
			} else {
				symbol("ChevronDown", 17, green())
			}
		})
	})
	ui.Show(advanced, func() {
		field("同步文件夹", dir)
		ui.Dynamic(func() {
			if target, e := dav.Target(base.Get(), targetDir()); e == nil {
				sub("同步位置：" + target)
			}
		})
		ui.Text(func() string {
			if (dav.Client{Target: strings.TrimSpace(base.Get())}).Jianguoyun() {
				return "坚果云兼容模式 · 自动建目录，首次通过临时文件建库。请等同步完成再切换设备。"
			}
			return "连接时会自动创建所需目录，写入并清理临时文件以检查同步是否安全。"
		}).Style(s.TextColor(muted()), s.FontSize(14))
		passwordField("恢复密钥（已有云库或读取历史时使用）", key)
		sub("仅备份一次会保存独立文件，不会开启同步。")
		flow(func() {
			link("只读历史", func() {
				withTarget(func(c dav.Client) {
					if core.KeyID(c.Key) == "" {
						notice.Set("请填写恢复密钥")
						return
					}
					ask("读取历史", c.Target+"backups/", "查看", func() { historyList(c, "") })
				})
			})
			link("仅备份一次", func() {
				withTarget(offerArchive)
			})
		})
		if state.Archive != "" {
			sub("最近独立备份 " + state.Archive)
		}
	})
}

func cloudHistory() {
	c := state.Cloud
	if c == nil || cred.Key == "" {
		notice.Set("请先连接并解锁，或到数据与同步选择只读历史")
		return
	}
	historyList(client(c, cred), state.Dataset)
}

// Manual file jobs respect the same foreground boundary as automatic sync.
func manualJob(work func(context.Context) (func(), error)) {
	if running || writing || !foreground {
		notice.Set("请等当前操作结束后重试")
		return
	}
	cx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	running = true
	stop = cancel
	go func() {
		done, e := work(cx)
		ctx.Post(func() {
			running = false
			stop = nil
			defer cancel()
			if !foreground || cx.Err() == context.Canceled {
				return
			}
			if e != nil {
				report(e)
				return
			}
			done()
		})
	}()
}
func archive(c dav.Client) {
	p := pack(state)
	manualJob(func(cx context.Context) (func(), error) {
		n, e := c.Archive(cx, p)
		return func() {
			q := state
			q.Archive = stamp() + " · " + n
			save(q, "", func(e error) {
				if e != nil {
					report(e)
					return
				}
				showSuccess("独立备份已回读 · " + n)
			})
		}, e
	})
}
func historyList(cl dav.Client, dataset string) {
	notice.progress("正在检查云端历史…")
	manualJob(func(cx context.Context) (func(), error) {
		names, e := cl.History(cx)
		return func() {
			notice.Set("")
			dialog = func() {
				title("云端历史")
				if len(names) == 0 {
					sub("尚无历史版本")
				}
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(ctx.Size().Get().Height*.6)).Children(func() {
					for _, n := range names {
						entry(n[:10]+" · "+n[11:19]+"  核验并预览", func() {
							modal.Set(false)
							manualJob(func(cx context.Context) (func(), error) {
								r, e := cl.Do(cx, "GET", "backups/"+n, "", "")
								if e != nil {
									return nil, e
								}
								if e = r.Expect(200); e != nil {
									return nil, e
								}
								p, e := cl.Decode(r)
								if e != nil {
									return nil, e
								}
								if dataset != "" && p.Dataset != dataset || n[11:] != p.ID+".due" {
									return nil, errors.New("历史库标识不一致")
								}
								return func() { preview(p) }, nil
							})
						})
					}
				})
			}
			modal.Set(true)
		}, e
	})
}
