//go:build js || android

package main

import (
	"context"
	"due/core"
	"due/dav"
	"errors"
	"fmt"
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
	case c.Paused:
		v = "已暂停"
	case cred.Key == "":
		v = "待解锁"
	case running:
		v = "同步中"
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
		startSync(false)
	}
}
func client(c *Connection, k Credentials) dav.Client {
	return dav.Client{Target: c.Target, User: c.User, Password: k.Password, Key: k.Key}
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
				return out, errors.New("目录已变化，请重新测试连接")
			}
			list, e := c.List(cx, "", "1")
			if e != nil {
				return out, e
			}
			history, e := c.List(cx, "backups/", "1")
			if e != nil {
				return out, e
			}
			if len(list) != 1 || list[0] != "backups" || len(history) != 0 {
				return out, errors.New("目录非空，已停止初始化")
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
		check, e := c.Write(cx, p, r.Tag)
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
func startSync(manual bool) {
	c := state.Cloud
	if c == nil || running || writing {
		return
	}
	if cred.Key == "" {
		notice.Set("请先解锁")
		return
	}
	if c.Conflict != nil {
		if manual {
			resolve(c)
		}
		return
	}
	runSync(client(c, cred), nil, nil, false)
}
func resolve(c *Connection) {
	if cred.Key == "" {
		notice.Set("请先解锁")
		return
	}
	review(*c.Conflict, c.Base.Data, func(d core.Data) {
		if state.Cloud != nil && state.Cloud.Generation == c.Generation && state.Cloud.Conflict != nil && state.Cloud.Conflict.ID == c.Conflict.ID {
			runSync(client(c, cred), &d, c.Conflict, false)
		}
	})
}
func runSync(c dav.Client, chosen *core.Data, source *core.Package, pair bool) {
	if running || writing || !foreground {
		return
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
					} else if chosen != nil {
						notice.Set("已核对并保存")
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

func probe(c dav.Client) {
	if running || writing {
		return
	}
	if !online() {
		notice.Set("当前设备离线，请检查飞行模式或网络连接后重试")
		return
	}
	running = true
	updateStatus()
	notice.Set("正在检测目录和条件写入…")
	cx, cancel := context.WithCancel(context.Background())
	stop = cancel
	go func() {
		e := c.Probe(cx)
		var p core.Package
		var r dav.Reply
		if e == nil {
			r, e = c.Read(cx, "state.due")
			if r.Code == 404 {
				list, err := c.List(cx, "", "1")
				history, err2 := c.List(cx, "backups/", "1")
				switch {
				case err != nil:
					e = err
				case err2 != nil:
					e = err2
				case len(history) > 0:
					e = errors.New("主文件缺失，请先查看云端历史")
				case len(list) == 1 && list[0] == "backups":
					e = nil
				case slices.ContainsFunc(list, func(name string) bool { return strings.HasPrefix(name, "probe-") }):
					e = errors.New("同步目录中有旧的 probe- 文件。请核对并移出此前的测试文件，或选择新的空目录。")
				default:
					e = errors.New("主文件缺失或目录非空，请核对路径或从历史找回")
				}
			} else if e == nil {
				p, e = c.Decode(r)
				if e == nil && p.Version == 0 {
					e = errors.New("主文件版本异常")
				}
			}
		}
		ctx.Post(func() {
			running = false
			stop = nil
			updateStatus()
			defer cancel()
			if cx.Err() != nil {
				return
			}
			if errors.Is(e, dav.ErrLimited) {
				notice.Set("双向同步检测未通过，本机数据已保留")
				ask("此服务未通过同步检测", e.Error()+"\n\n可改用独立备份。换设备时需下载备份文件，用密钥手动导入。", "仅备份一次", func() {
					ctx.Post(func() { offerArchive(c) })
				})
				return
			}
			if e != nil {
				report(e)
				return
			}
			notice.Set("当前设备已通过条件写入检测")
			old := state.Cloud
			same := old != nil && old.Target == c.Target && old.User == c.User
			if same {
				if p.Version == 0 || old.Base.Dataset != p.Dataset || old.Base.Version > p.Version || old.Base.Version == p.Version && changed(old.Base, p) {
					notice.Set("原目录主文件缺失或身份异常，禁止覆盖")
					return
				}
				cred = Credentials{c.Password, c.Key}
				secret(old.Generation, []byte(core.JSON(cred)))
				lastError = ""
				updateStatus()
				startSync(true)
				return
			}
			show := func(k string) {
				c.Key = k
				if p.Version == 0 {
					p = pack(state)
					p.Dataset = core.ID()
				}
				base := core.Data{}
				if p.Version == 0 {
					base = state.Data
				} else if !changed(state.Data, core.Fresh()) {
					base = state.Data
				}
				review(p, base, func(d core.Data) { runSync(c, &d, &p, true) })
			}
			if p.Version == 0 {
				keyForm(show)
			} else {
				show(c.Key)
			}
		})
	}()
}

const defaultSyncDir = "due-sync"

func cloudPage() func() {
	return func() {
		base, dir, user, password, key := val("https://"), val(defaultSyncDir), val(""), val(""), val("")
		if c := state.Cloud; c != nil {
			base.Set(strings.TrimSuffix(c.Target, "/"))
			raw := base.Peek()
			i := strings.LastIndex(raw, "/")
			part, _ := url.PathUnescape(raw[i+1:])
			dir.Set(part)
			base.Set(raw[:i+1])
			user.Set(c.User)
		}
		heading("数据与同步", true, nil)
		showConfig := ui.NewSignal(state.Cloud != nil && cred.Key == "")
		ui.Dynamic(func() {
			rev.Get()
			c := state.Cloud
			if c == nil {
				noteCard("仅本机", "连接自己的 WebDAV 后，在前台自动同步。")
				if !showConfig.Get() {
					call("连接 WebDAV", func() { showConfig.Set(true) })
				}
				return
			}
			desc := fmt.Sprintf("%d 项待上传", len(state.Pending))
			if c.Success != "" {
				desc = localTime(c.Success) + " 完成核对 · " + desc
			}
			if !online() {
				desc += " · 离线"
			}
			noteCard(status.Get(), desc)
			stack(func() {
				menuLine("Cloud", "WebDAV", "/"+dir.Get(), 62, func() { showConfig.Set(!showConfig.Peek()) })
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
			sub("在两台设备间使用")
			sub("电脑和手机连接同一目录。打开到期清单并解锁后会自动检查更新，离线修改会先保存在本机。")
			if c.Conflict != nil {
				m := core.Merger{}
				m.Merge(c.Base.Data, state.Data, c.Conflict.Data)
				sub(fmt.Sprintf("待核对差异 %d 处", len(m.Diff)))
			}
			if lastError != "" {
				sub(lastError)
			}
			if c.Conflict != nil {
				btn("查看差异", func() { resolve(c) })
			}
			if cred.Key != "" {
				call("立即同步", func() { startSync(true) })
			} else {
				call("解锁", func() { showConfig.Set(true) })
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
		ui.Show(showConfig, func() {
			sub("连接 / 解锁 · 只检测当前设备，另一端需独立验证")
			field("HTTPS 服务根地址", base)
			field("同步文件夹（自动创建）", dir)
			field("用户名", user)
			stack(func() {
				labelText("应用密码")
				keepVisible(ui.TextInput(password).Password(true).Style(inputLook(), s.Width(s.Fill)))
			})
			stack(func() {
				labelText("已有云库请填恢复密钥")
				keepVisible(ui.TextInput(key).Password(true).Style(inputLook(), s.Width(s.Fill)))
			})
			targetDir := func() string {
				name := strings.TrimSpace(dir.Get())
				if name == "" && state.Cloud == nil {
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
				if user.Peek() == "" || password.Peek() == "" {
					notice.Set("请填写用户名与应用密码")
					return
				}
				fn(dav.Client{Target: target, User: user.Peek(), Password: password.Peek(), Key: strings.TrimSpace(key.Peek())})
			}
			ui.Dynamic(func() {
				if target, err := dav.Target(base.Get(), targetDir()); err == nil {
					sub("同步位置：" + target)
				}
			})
			sub("测试时会自动创建缺少的同步文件夹和 backups 子目录，并写入、清理临时测试文件。")
			call("测试连接", func() {
				withTarget(func(c dav.Client) {
					dir.Set(targetDir())
					probe(c)
				})
			})
			sub("无法安全同步时，可单独备份到指定目录，或用原密钥读取历史。")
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
		row(func() { soft("导出本机备份", func() { open("/files") }) })
	}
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
				notice.Set("独立备份已回读 · " + n)
			})
		}, e
	})
}
func historyList(cl dav.Client, dataset string) {
	notice.Set("正在检查云端历史…")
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
