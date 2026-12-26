//go:build js || android

package main

import (
	"due/core"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

func home() {
	v := state.Data.View(day, "", core.Filter{})
	var upcoming []string
	n := 0
	for _, id := range v.List {
		if v.Days[id] >= 0 {
			upcoming = append(upcoming, id)
			if v.Days[id] < 7 {
				n++
			}
		}
	}
	t, _ := time.Parse(time.DateOnly, day)
	date := fmt.Sprintf("%d 月 %d 日 · 星期%s", t.Month(), t.Day(), string([]rune("日一二三四五六")[t.Weekday()]))
	if len(state.Data.Items) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(660), s.AlignSelf(s.Center), s.Gap(14)).Children(func() {
			landscape(date, "从第一件事开始", "记下名称和到期日就好。", true, nil)
			heading("还没有事项", false, nil)
			sub("数据先保存在这台设备上。换设备之前，请记得备份或连接 WebDAV。")
			call("添加第一件事", func() { open("/edit") })
			sub("已经用过到期清单？")
			card(func() {
				menuItem("ArchiveRestore", "从备份恢复", "", func() { open("/files") })
				menuItem("Cloud", "连接 WebDAV", "", func() { open("/cloud") })
			})
			ui.Text(cache).Style(s.TextColor(muted()), s.FontSize(13))
		})
		return
	}
	msg, desc := "未来 7 天暂无到期事项", ""
	if n > 0 {
		msg = fmt.Sprintf("未来 7 天，%d 件事到期", n)
		id := upcoming[0]
		name := []rune(state.Data.Items[id].Name)
		remaining := core.Left(v.Days[id])
		limit := 12
		if smallWidth := max(float32(276), ctx.Size().Get().Width); narrow() {
			if smallWidth < 300 {
				msg = fmt.Sprintf("7 天内 %d 件到期", n)
			}
			limit = min(limit, max(5, int((smallWidth-72)*.8/12)-len([]rune(remaining))-1))
		}
		if len(name) > limit {
			name = append(name[:limit-1], '…')
		}
		desc = string(name) + remaining + "。"
	}
	landscape(date, msg, desc, false, func() { listing(core.Filter{Start: day, End: core.Shift(day, 6)}) })
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.MarginTop(dim(15, 10))).Children(func() {
		text("最近到期", dim(23, 20), ink()).Style(s.FontWeight(650))
		spacer()
		tap(func() { listing(core.Filter{}) }).Style(s.Padding(0), s.MinHeight(26), touchPad(11, 4)).Children(func() { text("查看全部", 13, muted()); symbol("ChevronRight", 16, muted()) })
	})
	if len(upcoming) == 0 {
		if len(v.List) > 0 {
			entry("查看已过期事项", func() { listing(core.Filter{State: "past"}) })
		} else {
			entry("前往回收站", func() { open("/trash") })
		}
		return
	}
	card(func() {
		for index, id := range upcoming[:min(5, len(upcoming))] {
			itemLine(id, v.Days[id], index == min(5, len(upcoming))-1, false)
		}
	})
}
func badge(l core.Label) { badgeSize(l, dim(46, 40)) }
func badgeSize(l core.Label, size int) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		drawItemIcon(l.Icon, l.Color, size-2)
	})
}
func category(x core.Item) core.Label {
	l := core.Label{Name: "未分类", Icon: 6, Color: 5}
	if x.Category != nil {
		if cat, ok := state.Data.Categories[*x.Category]; ok {
			l = cat
		}
	}
	if x.Icon != nil {
		l.Icon, l.Color = x.Icon.Icon, x.Icon.Color
	}
	return l
}
func pill(n int) {
	c, b := color("#19775d", "#91d7bc"), color("#eef5f1", "#284438")
	if n <= 3 {
		c, b = red(), color("#fbeeea", "#542f29")
	} else if n <= 12 {
		c, b = color("#905509", "#ffd494"), color("#fcf3e4", "#473824")
	}
	ui.Box().Style(s.MinWidth(dim(74, 66)), s.Align(s.Center), s.Justify(s.Center), s.Padding(dim(7, 6), float32(dim(13, 9))), s.Background(b), s.Radius(24)).Children(func() { text(core.Left(n), dim(13, 12), c).Style(s.FontWeight(550)) })
}
func itemLine(id string, n int, last, compact bool) {
	x := state.Data.Items[id]
	l := category(x)
	b := bar(func() { open("/item/" + id) }).Style(s.MinHeight(dim(77, 75)), s.Gap(dim(16, 10)))
	if last {
		b.Style(s.BorderWidth(0))
	}
	if compact {
		b.Style(s.Gap(10), s.MinHeight(dim(77, 54)), s.Padding(6, 0))
	}
	b.Children(func() {
		if compact && narrow() {
			badgeSize(l, 34)
		} else {
			badge(l)
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Width(0), s.Gap(4)).Children(func() {
			text(x.Name, dim(16, 15), ink()).Style(s.MaxLines(2), s.FontWeight(550))
			if narrow() {
				text(x.History.Due+" 到期", 12, muted())
			} else {
				text(l.Name, 13, muted())
			}
		})
		if !narrow() && (!compact || ctx.Size().Get().Width >= 1020) {
			text(x.History.Due, 14, muted()).Style(s.MarginRight(16))
		}
		pill(n)
		if !narrow() {
			icon(9, 16, muted())
		}
	})
}
