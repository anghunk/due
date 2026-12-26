//go:build js || android

package main

import (
	"due/core"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"maps"
	"slices"
	"strings"
	"time"
)

func statsPage() func() {
	return func() {
		month, selected, currency := val(day[:7]), val(""), val("")
		move := func(v string) {
			if validDay(v + "-01") {
				month.Set(v)
				selected.Set("")
				currency.Set("")
			}
		}
		shift := func(n int) {
			t, _ := time.Parse(time.DateOnly, month.Peek()+"-01")
			move(t.AddDate(0, n, 0).Format("2006-01"))
		}
		heading("统计", false, func() { soft("回到本月", func() { move(day[:7]) }) })
		ui.Dynamic(func() {
			rev.Get()
			m, sel, cur := month.Get(), selected.Get(), currency.Get()
			first := m + "-01"
			start, _ := time.Parse(time.DateOnly, first)
			last := start.AddDate(0, 1, -1)
			f := core.Filter{Start: first, End: last.Format(time.DateOnly)}
			v := state.Data.View(day, m, f)
			days, groups := map[string]int{}, map[string]int{}
			for _, id := range v.List {
				x := state.Data.Items[id]
				days[x.History.Due]++
				cat := "-"
				if x.Category != nil {
					cat = *x.Category
				}
				groups[cat]++
			}
			calendar := func() {
				row(func() {
					tap(func() { shift(-1) }).Label("上月").Children(func() { symbol("ChevronLeft", 19, ink()) })
					spacer()
					tap(func() {
						dialog = func() {
							title("选择月份")
							v := val(month.Peek())
							field("YYYY-MM", v)
							btn("确定", func() {
								if validDay(v.Peek() + "-01") {
									move(v.Peek())
									modal.Set(false)
								}
							})
						}
						modal.Set(true)
					}).Children(func() { text(start.Format("2006 年 1 月"), dim(19, 16), ink()).Style(s.FontWeight(650)) })
					spacer()
					tap(func() { shift(1) }).Label("下月").Children(func() { symbol("ChevronRight", 19, ink()) })

				})

				offset := (int(start.Weekday()) + 6) % 7
				for week := -1; week*7 < offset+last.Day(); week++ {
					ui.Row().Style(s.Width(s.Fill), s.Gap(dim(7, 3))).Children(func() {
						for i := range 7 {
							j := week*7 + i - offset + 1
							dd := fmt.Sprintf("%s-%02d", m, j)
							cell := ui.Column().Style(s.Width(0), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Radius(32), s.Padding(3, 0))
							if week < 0 {
								cell.Children(func() { sub(string([]rune("一二三四五六日")[i])) })
								continue
							}
							if j < 1 || j > last.Day() {
								continue
							}
							cell.Style(s.MinHeight(dim(38, 29)), touchPad(1, 1), s.Hover(s.Opacity(.75)), s.Cursor(s.CursorPointer)).Focusable().OnClick(func() {
								if selected.Peek() == dd {
									selected.Set("")
								} else {
									selected.Set(dd)
								}
							})
							fg := ink()
							if dd == sel || dd == day && sel == "" {
								cell.Style(s.Background(green()))
								fg = bg()
							} else if dd == day {
								cell.Style(s.BorderWidth(1), s.BorderColor(green()))
							}
							cell.Children(func() {
								text(fmt.Sprint(j), 14, fg)
								if days[dd] > 0 {
									text(fmt.Sprint(days[dd]), dim(10, 9), color("#9b5015", "#ffdb91")).Style(s.Background(color("#fff0dc", "#473824")), s.Radius(10), s.Padding(1, 4), s.Position(s.Absolute), s.Right(dim(4, 0)), s.Bottom(0))
								}
							})
						}
					})
				}
				tap(func() { listing(f) }).Style(s.AlignSelf(s.Start), s.Padding(0), s.MarginTop(dim(8, 4)), s.MinHeight(22), touchPad(2, 5)).Children(func() { sub(fmt.Sprintf("本月到期 · %d 件", len(v.List))) })
				flow(func() {
					for _, id := range slices.Sorted(maps.Keys(groups)) {
						name := "未分类"
						if id != "-" {
							name = state.Data.Categories[id].Name
						}
						tap(func() { g := f; g.Category = id; listing(g) }).Style(s.Padding(0), s.MinHeight(24), touchPad(3, 4)).Children(func() { sub(fmt.Sprintf("%s %d 件", name, groups[id])) })
					}
				})
			}
			detail := func() {
				t, count := "到期清单", len(v.List)
				if sel != "" {
					t = sel + " 到期"
					count = days[sel]
				}
				row(func() {
					text(t, dim(19, 16), ink()).Style(s.FontWeight(650), s.MarginTop(dim(7, 0)))
					spacer()
					sub(fmt.Sprintf("%d 件", count))
				})
				if count == 0 {
					sub("没有到期事项")
				}
				stack(func() {
					for _, id := range v.List {
						if sel == "" || state.Data.Items[id].History.Due == sel {
							count--
							itemLine(id, v.Days[id], count == 0, true)
						}
					}
				})
				text("本月续期实付", 14, muted()).Style(s.MarginTop(dim(16, 6)))
				if len(v.Totals) == 0 {
					sub("还没有记录实付")
				}
				for _, k := range slices.Sorted(maps.Keys(v.Totals)) {
					total := v.Totals[k]
					amount := core.Money{Currency: k, Minor: total.Minor}
					entry(fmt.Sprintf("%s   ·   %d 笔", amount.String(), total.Count), func() {
						if cur == k {
							currency.Set("")
						} else {
							currency.Set(k)
						}
					})
					if cur == k {
						for _, id := range slices.Sorted(maps.Keys(state.Data.Items)) {
							x := state.Data.Items[id]
							if x.Deleted != nil {
								continue
							}
							for _, e := range x.History.Events {
								if e.Undo == nil && e.Paid != nil && e.Paid.Currency == k && strings.HasPrefix(e.Date, m) {
									entry(x.Name+"   "+e.Date+"   "+e.Paid.String(), func() { open("/item/" + id) })
								}
							}
						}
					}
				}
			}
			if narrow() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(calendar)
				detail()
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(64), s.MarginTop(6)).Children(func() {
					for i, fn := range []func(){calendar, detail} {
						ui.Column().Style(s.Grow([]float32{1.05, 1}[i]), s.Width(0), s.Gap(7)).Children(fn)
					}
				})
			}
		})
	}
}
