//go:build js || android

package main

import (
	"crypto/sha256"
	"due/core"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"reflect"
	"sync"
	"time"
)

type Connection struct {
	Target, User, Generation, ETag, Success, Failure, Backup string
	Paused                                                   bool
	Base                                                     core.Package
	Conflict                                                 *core.Package
	Choices                                                  map[string]string
}
type Attempt struct {
	VersionID, ParentID, Dataset string
	Pending                      []string
}
type State struct {
	Checksum            string
	Attempt             *Attempt
	Archive             string
	Format, Rev         int
	Dataset, Day, Theme string
	Large               bool
	Data                core.Data
	Pending             []string
	Copies              []core.Package
	Cloud               *Connection
}
type Credentials struct{ Password, Key string }

var (
	state                 State
	cred                  Credentials
	ctx                   *ui.Context
	rev                   = ui.NewSignal(0)
	notice                = ui.NewSignal("")
	cache                 = ui.NewSignal("正在准备离线资源")
	status                = ui.NewSignal("仅本机")
	writing, refreshAgain bool
	foreground            = true
	storage               sync.Mutex
	day                   = today()
)

func stamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func pack(s State) core.Package {
	return core.Package{Schema: 1, Dataset: s.Dataset, Export: stamp(), ID: core.ID(), Data: s.Data}
}
func protect(s *State) {
	s.Copies = append([]core.Package{pack(*s)}, s.Copies...)
	if len(s.Copies) > 7 {
		s.Copies = s.Copies[:7]
	}
	s.Day = day
}

// Local schema 2 adds corruption detection. Business files remain version 1.
// Hash the canonical journal with the checksum field cleared. This guards
// against accidental corruption, not against other software on the device.
func checksum(s State) string {
	s.Checksum = ""
	return fmt.Sprintf("%x", sha256.Sum256([]byte(core.JSON(s))))
}
func encode(s State) string { s.Checksum = checksum(s); return core.JSON(s) }
func read() (State, error) {
	storage.Lock()
	defer storage.Unlock()
	raw, e := bridge("read")
	if e != nil {
		return State{}, e
	}
	if raw == "" {
		s := State{Format: 2, Rev: 1, Data: core.Fresh(), Dataset: core.ID(), Theme: "跟随系统"}
		_, e = bridge("save", encode(s), 0, "")
		return s, e
	}
	var s State
	if core.Strict(raw, &s) != nil || (s.Format != 1 && s.Format != 2) || s.Format == 2 && s.Checksum != checksum(s) || s.Rev < 1 || pack(s).Check() != nil {
		return State{}, errors.New("本机数据损坏或版本过高，请保留原库并检查更新")
	}
	for _, p := range s.Copies {
		if p.Check() != nil {
			return State{}, errors.New("本机快照异常，已停止写入")
		}
	}
	if c := s.Cloud; c != nil && (c.Base.Check() != nil || c.Base.Dataset != s.Dataset || c.Conflict != nil && c.Conflict.Check() != nil) {
		return State{}, errors.New("同步基准异常，已停止写入")
	}
	if s.Format == 1 {
		// Build and verify the entire candidate before replacing the old journal.
		s.Copies = append([]core.Package{pack(s)}, s.Copies...)
		s.Copies = s.Copies[:min(7, len(s.Copies))]
		s.Format = 2
		s.Rev++
		raw = encode(s)
		var next State
		if core.Strict(raw, &next) != nil || next.Checksum != checksum(next) || changed(s.Data, next.Copies[0].Data) || changed(next.Pending, s.Pending) || changed(next.Cloud, s.Cloud) {
			return State{}, errors.New("迁移检查失败，已保留原库")
		}
		if _, e = bridge("save", raw, s.Rev-1, ""); e != nil {
			return State{}, e
		}
		s = next
	}
	return s, nil
}
func refresh() {
	if writing {
		refreshAgain = true
		return
	}
	go func() {
		s, e := read()
		ctx.Post(func() {
			if writing {
				refreshAgain = true
				return
			}
			if e != nil {
				notice.Set("暂时无法打开本机数据。" + e.Error())
				return
			}
			if s.Rev <= state.Rev {
				return
			}
			if state.Cloud == nil || s.Cloud == nil || s.Cloud.Generation != state.Cloud.Generation {
				cred = Credentials{}
				if s.Cloud != nil {
					core.Strict(string(secret(s.Cloud.Generation, nil)), &cred)
				}
			}
			first := state.Rev == 0
			apply(s)
			maintain()
			if first {
				schedule(0)
			} else if len(s.Pending) > 0 {
				schedule(3 * time.Second)
			}
		})
	}()
}
func apply(s State) {
	theme := state.Theme != s.Theme || state.Rev == 0
	large := state.Large != s.Large
	state = s
	if theme {
		l, d := themes()
		switch s.Theme {
		case "深色":
			ctx.SetTheme(d)
		case "浅色":
			ctx.SetTheme(l)
		default:
			ctx.SetThemes(l, d)
		}
	}
	if large {
		if s.Large {
			ctx.SetZoom(1.16)
		} else {
			ctx.SetZoom(1)
		}
	}
	redraw()
	updateStatus()
}
func redraw() { rev.Set(rev.Peek() + 1) }
func save(s State, token string, done func(error)) {
	if writing || state.Rev != s.Rev || state.Rev == 0 {
		done(errors.New("数据已变化，请重新核对"))
		return
	}
	if e := s.Data.Check(); e != nil {
		done(e)
		return
	}
	writing = true
	s.Rev++
	go func() {
		storage.Lock()
		_, e := bridge("save", encode(s), s.Rev-1, token)
		storage.Unlock()
		ctx.Post(func() {
			writing = false
			if e == nil {
				apply(s)
			} else {
				refreshAgain = true
			}
			done(e)
			if refreshAgain {
				refreshAgain = false
				refresh()
			}
		})
	}()
}
func report(e error) {
	if e != nil {
		notice.Set(e.Error())
	}
}
func change(d core.Data, force bool, done func()) {
	if writing {
		return
	}
	if e := d.Check(); e != nil {
		report(e)
		return
	}
	s := state
	if force || s.Day != day {
		protect(&s)
	}
	s.Data = d
	if s.Cloud != nil && s.Cloud.Choices != nil {
		c := *s.Cloud
		c.Choices = nil
		s.Cloud = &c
	}
	if s.Cloud != nil {
		s.Pending = append(append([]string{}, s.Pending...), core.ID())
	}
	save(s, "", func(e error) {
		if e != nil {
			report(e)
			return
		}
		showSaved()
		if done != nil {
			done()
		}
		schedule(3 * time.Second)
	})
}
func mutate(fn func(core.Data), force bool, done func()) {
	d := core.Clone(state.Data)
	fn(d)
	change(d, force, done)
}
func maintain() {
	if state.Rev == 0 || writing || !foreground {
		return
	}
	if t := today(); day != t {
		day = t
		redraw()
	}
	if state.Cloud != nil && state.Cloud.Conflict != nil {
		return
	}
	var expired []string
	for id, x := range state.Data.Items {
		if x.Deleted != nil && core.Shift(*x.Deleted, 30) <= day {
			expired = append(expired, id)
		}
	}
	if len(expired) > 0 {
		mutate(func(d core.Data) {
			for _, id := range expired {
				d.Remove("items", id)
			}
		}, true, nil)
	}
}
func active(on bool) {
	foreground = on
	if on {
		refresh()
		maintain()
		schedule(0)
	} else {
		cancelSync()
	}
	updateStatus()
}
func changed(a, b any) bool { return !reflect.DeepEqual(a, b) }
func prepareCache() {
	go func() {
		v, e := bridge("cache")
		ctx.Post(func() {
			if e != nil {
				cache.Set(e.Error())
			} else {
				cache.Set(v)
			}
		})
	}()
}

var successMessageID uint64

func successNotice() bool {
	m := notice.Get()
	return m == "已保存在本机" || m == "同步完成"
}
func showSaved() { showSuccess("已保存在本机") }
func showSuccess(message string) {
	successMessageID++
	id := successMessageID
	notice.Set(message)
	time.AfterFunc(2300*time.Millisecond, func() {
		ctx.Post(func() {
			if successMessageID == id && notice.Peek() == message {
				notice.Set("")
			}
		})
	})
}
