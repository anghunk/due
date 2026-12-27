//go:build js || android

package main

import (
	"due/core"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

const homeBatch = 10

type homeFeed struct {
	page   *ui.Route
	scroll *ui.ScrollState
	limit  *ui.Signal[int]
}

func newHomeFeed(r *ui.Route) *homeFeed {
	return &homeFeed{page: r, scroll: ui.NewScrollState(), limit: ui.NewSignal(homeBatch)}
}

func (feed *homeFeed) render() {
	v := state.Data.View(day, "", core.Filter{})
	first := ""
	n := 0
	for _, id := range v.List {
		if v.Days[id] >= 0 && v.Days[id] < 7 {
			if n == 0 {
				first = id
			}
			n++
		}
	}
	t, _ := time.Parse(time.DateOnly, day)
	date := fmt.Sprintf("%d 月 %d 日 · 星期%s", t.Month(), t.Day(), string([]rune("日一二三四五六")[t.Weekday()]))
	if len(state.Data.Items) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(660), s.AlignSelf(s.Center), s.Gap(14)).Children(func() {
			landscape(date, "还没有事项", "记下名称和到期日就好。", true, nil)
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
		name := []rune(state.Data.Items[first].Name)
		remaining := core.Left(v.Days[first])
		limit := 12
		if smallWidth := max(float32(276), ctx.Size().Get().Width); narrow() {
			if smallWidth < 300 {
				msg = fmt.Sprintf("7 天内 %d 件到期", n)
			}
			limit = min(limit, max(5, int((smallWidth-68)*.65/12)-len([]rune(remaining))-1))
		}
		if len(name) > limit {
			name = append(name[:limit-1], '…')
		}
		desc = string(name) + remaining + "。"
	}
	landscape(date, msg, desc, false, func() { listing(core.Filter{Start: day, End: core.Shift(day, 6)}) })
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.MarginTop(dim(8, 2))).Children(func() {
		text("全部事项", dim(23, 20), ink()).Style(s.FontWeight(650))
		text(fmt.Sprintf("%d 件", len(v.List)), 13, muted()).Style(s.MarginLeft(8))
		spacer()
		tap(func() { open("/list/" + core.ID() + "?filters=1") }).Style(s.Padding(0), s.MinHeight(26), touchPad(11, 4)).Children(func() { symbol("SlidersHorizontal", 16, green()); text("筛选", 13, green()) })
	})
	total := len(v.List)
	if total == 0 {
		entry("前往回收站", func() { open("/trash") })
		return
	}
	card(func() {
		ui.For(func() []string { return v.List[:min(feed.limit.Get(), total)] }, func(id string) string { return id }, func(id string) {
			itemLine(id, v.Days[id], id == v.List[total-1], false)
		})
	})
	if total > homeBatch {
		feed.footer(total)
	}
}

func (feed *homeFeed) footer(total int) {
	loading := ui.NewSignal(false)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	load := func() {
		if loading.Peek() || feed.limit.Peek() >= total {
			return
		}
		loading.Set(true)
		cancel = ctx.After(200*time.Millisecond, func() {
			if feed.page.Active() {
				feed.limit.Set(min(total, feed.limit.Peek()+homeBatch))
			}
			loading.Set(false)
		})
	}
	ui.Watch(func() bool {
		y := feed.scroll.Y()
		return feed.page.Active() && y > 0 && feed.scroll.MaxY()-y < 140
	}, func(near, _ bool) {
		if near {
			load()
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(38), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		ui.Dynamic(func() {
			switch {
			case loading.Get():
				ui.Spinner().Style(s.Width(16), s.Height(16))
				text("正在加载…", 13, muted())
			case feed.limit.Get() >= total:
				text(fmt.Sprintf("已显示全部 %d 件事项", total), 13, muted())
			default:
				tap(load).Style(s.MinHeight(36)).Children(func() {
					text("加载更多", 13, green())
					symbol("ChevronDown", 15, green())
				})
			}
		})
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
