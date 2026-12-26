package main

import (
	"database/sql"
	"due/core"

	"errors"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	_ "github.com/mattn/go-sqlite3"
	"io"

	"os"
	"path/filepath"
	"time"
)

var db *sql.DB

func today() string { return time.Now().Format(time.DateOnly) }
func online() bool  { return mygo.Network.Status().Online }

func setup() {
	currentIcon.Set(activeLauncher())
	// The app can override Android's theme without changing system settings.
	ui.Watch(func() bool { return ctx.Theme().Dark }, func(dark, _ bool) {
		if dark {
			mygo.SystemBars.SetStyle(mygo.BarStyleLight)
		} else {
			mygo.SystemBars.SetStyle(mygo.BarStyleDark)
		}
	})
	mygo.Network.OnChanged(func(n mygo.NetworkStatus) {
		ctx.Post(func() {
			updateStatus()
			if n.Online && foreground {
				schedule(0)
			}
		})
	})
	mygo.App.OnDidBecomeActive(func() { ctx.Post(func() { active(true) }) })
	mygo.App.OnDidResignActive(func() { ctx.Post(func() { active(false) }) })
}
func secret(id string, b []byte) []byte {
	if b == nil {
		v, _ := mygo.Secrets.Get(id)
		return v
	}
	if len(b) == 0 {
		if e := mygo.Secrets.Delete(id); e != nil {
			ctx.Post(func() { notice.Set("未能移除设备凭据，请检查系统密钥库") })
		}
	} else {
		if e := mygo.Secrets.Set(id, b); e != nil {
			ctx.Post(func() { notice.Set("未能安全保存凭据，重开后需再次解锁") })
		}
	}
	return nil
}
func bridge(op string, args ...any) (string, error) {
	switch op {
	case "read":
		if db == nil {
			dir, e := mygo.App.Path(mygo.PathUserData)
			if e != nil {
				return "", e
			}
			if e = os.MkdirAll(dir, 0700); e != nil {
				return "", e
			}
			db, e = sql.Open("sqlite3", filepath.Join(dir, "due.db")+"?_foreign_keys=on&_busy_timeout=4000&_synchronous=FULL")
			if e != nil {
				return "", e
			}
			db.SetMaxOpenConns(1)
		}
		if _, e := db.Exec("CREATE TABLE IF NOT EXISTS journal(id INTEGER PRIMARY KEY CHECK(id=1),rev INTEGER NOT NULL,body TEXT NOT NULL)"); e != nil {
			return "", e
		}
		var raw string
		e := db.QueryRow("SELECT body FROM journal WHERE id=1").Scan(&raw)
		if e == sql.ErrNoRows {
			return "", nil
		}
		return raw, e
	case "save":
		rev := args[1].(int)
		var r sql.Result
		var e error
		if rev == 0 {
			r, e = db.Exec("INSERT INTO journal VALUES(1,1,?)", args[0])
		} else {
			r, e = db.Exec("UPDATE journal SET rev=rev+1,body=? WHERE id=1 AND rev=?", args[0], rev)
		}
		if e != nil {
			return "", errors.New("写入失败，请检查设备空间")
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return "", errors.New("版本已变化，请重新打开")
		}
	case "cache":
		return "已可离线打开", nil
	case "pick":
		files, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择到期清单备份"})
		if e != nil || len(files) == 0 {
			return "", e
		}
		f, e := os.Open(files[0])
		if e != nil {
			return "", e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, core.Limit+1))
		return string(b), e
	case "export":
		f, e := os.CreateTemp("", "due-*")
		if e != nil {
			return "", e
		}
		defer os.Remove(f.Name())
		_, e = f.WriteString(args[1].(string))
		ce := f.Close()
		if e != nil {
			return "", e
		}
		if ce != nil {
			return "", ce
		}
		path, e := mygo.Dialog.SaveCopy(f.Name(), args[0].(string))
		if e != nil || path == "" {
			return "", e
		}
		return "已保存文件", nil
	}
	return "", nil
}
