//go:build js || android

package main

import (
	"due/core"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Only creation from an item form has a selection to return.
var nextCategoryTarget *value

func newCategoryPage() func() {
	target := nextCategoryTarget
	nextCategoryTarget = nil
	return func() {
		name, msg := val(""), val("")

		icon, shade := ui.NewSignal(0), ui.NewSignal(0)
		dirty = func() bool { return name.Peek() != "" || icon.Peek() != 0 || shade.Peek() != 0 }
		heading("新建分类", true, nil)
		row(func() {
			ui.Dynamic(func() { badge(core.Label{Icon: icon.Get(), Color: shade.Get()}) })
			input := ui.TextInput(name).Label("分类名称").Placeholder("请输入分类名称").Style(inputLook(), s.Width(0), s.Grow(1))
			keepVisible(input)
		})
		ui.Watch(name.Get, func(_, _ string) { msg.Set("") })
		ui.Show(func() bool { return msg.Get() != "" }, func() { ui.Text(msg).Style(s.FontSize(13), s.TextColor(red())) })
		appearanceTitle("分类图标")
		ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			for i := range categoryShapes {
				tap(func() { icon.Set(i) }).Label(core.IconNames[i]).Style(s.Width(0), s.Grow(1), s.MaxWidth(54), s.Height(46), s.Padding(0), s.Radius(13), s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						if icon.Get() == i {
							return s.Of(s.Background(wash()), s.BorderColor(green()))
						}
						return s.Of(s.Background(color("#ffffff", "#1c1d21")), s.BorderColor(line()))
					})).Children(func() { ui.Dynamic(func() { drawCategory(i, shade.Get(), 28) }) })
			}
		})
		appearanceTitle("图标颜色")
		ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			for j, c := range core.IconColors {
				tap(func() { shade.Set(j) }).Label(c).Style(s.Width(0), s.Grow(1), s.MaxWidth(54), s.Padding(0)).Children(func() {
					ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), s.Background(s.Hex(categoryColors[j][1])), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Show(func() bool { return shade.Get() == j }, func() { ui.Icon(selectionTick).Style(s.Width(19), s.Height(19), s.TextColor(s.Hex("#ffffff"))) })
					})
				})
			}
		})
		call("保存分类", func() {
			n := strings.TrimSpace(name.Peek())
			if n == "" {
				msg.Set("请输入分类名称")
				return
			}
			if utf8.RuneCountInString(n) > 20 {
				msg.Set("分类名称最多 20 个字符")
				return
			}
			d := core.Clone(state.Data)
			id := core.ID()
			d.Categories[id] = core.Label{Name: n, Icon: icon.Peek(), Color: shade.Peek()}
			if err := d.Check(); err != nil {
				msg.Set(err.Error())
				return
			}
			change(d, false, func() {
				if target != nil {
					target.Set(id)
				}
				finish()
			})
		})
	}
}
