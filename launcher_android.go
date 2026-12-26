package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var launcherChoices = []struct{ key, label string }{
	{"Sea", "海风蓝"}, {"Lime", "青柠绿"}, {"Sunset", "晚霞粉"},
}

func activeLauncher() string {
	for _, item := range launcherChoices {
		if mygo.Shell.OpenExternal("due-icon:is:"+item.key) == nil {
			return item.key
		}
	}
	return ""
}

func launcherIcons() {
	selected := currentIcon
	appearanceDivider()
	appearanceTitle("桌面图标")
	row(func() {
		for _, item := range launcherChoices {
			appearanceOption(item.label, func() bool { return selected.Get() == item.key }, func() {
				if selected.Get() == item.key {
					return
				}
				if err := mygo.Shell.OpenExternal("due-icon:set:" + item.key); err != nil {
					selected.Set(activeLauncher())
					notice.Set("切换失败，请重新选择桌面图标")
					return
				}
				selected.Set(item.key)
				notice.Set("")
			}, func() {
				ui.Image(iconBitmap(item.key)).Style(s.Width(58), s.Height(58))
			})
		}
	})
	text("图标形状由手机桌面决定。", 12, muted()).Style(s.MarginTop(4))
}
