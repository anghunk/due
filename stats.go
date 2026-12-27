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
		tabHeading("统计", func() {
			tap(func() { move(day[:7]) }).Style(s.Background(wash()), s.MinHeight(33), s.Padding(5, 12), touchPad(6, 5)).Children(func() {
				symbol("CalendarDays", 15, green())
				text("回到本月", 13, green()).Style(s.FontWeight(550))
			})
		})
		ui.Dynamic(func() {
			rev.Get()
			m, sel, cur := month.Get(), selected.Get(), currency.Get()
			start, _ := time.Parse(time.DateOnly, m+"-01")
			last := start.AddDate(0, 1, -1)
			f := core.Filter{Start: m + "-01", End: last.Format(time.DateOnly)}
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
				ui.Column().Style(s.Width(s.Fill), s.Radius(22), s.Background(color("#ffffff", "#1c1d21")), s.Overflow(s.Clip)).Children(func() {
					calendarHeader(start, move)
					monthGrid(start, last.Day(), days, sel, func(d string) {
						if selected.Peek() == d {
							d = ""
						}
						selected.Set(d)
					})
					monthSummary(f, len(v.List), groups)
				})
			}
			detail := func() {
				count := len(v.List)
				if sel != "" {
					count = days[sel]
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
					row(func() {
						title := "到期清单"
						if sel != "" {
							d, _ := time.Parse(time.DateOnly, sel)
							title = d.Format("1 月 2 日") + " 到期"
						}
						text(title, dim(19, 16), ink()).Style(s.FontWeight(650))
						text(fmt.Sprintf("%d 件", count), 13, muted())
						if sel != "" {
							spacer()
							tap(func() { selected.Set("") }).Style(s.Padding(0), s.MinHeight(22), touchPad(9, 8)).Children(func() { text("查看全月", 13, green()) })
						}
					})
					card(func() {
						if count == 0 {
							statsEmpty("CalendarDays", "暂无到期事项")
						}
						for _, id := range v.List {
							if sel == "" || state.Data.Items[id].History.Due == sel {
								count--
								itemLine(id, v.Days[id], count == 0, true)
							}
						}
					})
				})
				paymentSummary(m, v.Totals, cur, func(k string) {
					if k == currency.Peek() {
						k = ""
					}
					currency.Set(k)
				})
			}
			if narrow() {
				calendar()
				detail()
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(24)).Children(func() {
					for _, fn := range []func(){calendar, detail} {
						ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(20)).Children(fn)
					}
				})
			}
		})
	}
}

func calendarHeader(start time.Time, move func(string)) {
	grad := morning
	if ctx.Theme().Dark {
		grad = dusk
	}
	ui.Column().Style(s.Width(s.Fill), ui.GradientFill(grad)).Children(func() {
		ui.Image(icons[8]).Fit(ui.FillBox).Style(s.Position(s.Absolute), s.Right(0), s.Bottom(0), s.Width(s.Percent(55)), s.Height(dim(54, 42)), s.Opacity(.55))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(dim(11, 7), float32(dim(20, 14)))).Children(func() {
			tap(func() {
				openPicker(func() {
					pickerHeader("选择月份", "本月", func() { move(day[:7]); closePicker() })
					pickerBody(0, func() { monthBrowser(start, nil, move) })
				})
			}).Style(s.Padding(0), s.MinHeight(38), touchPad(5, 7)).Children(func() {
				text(start.Format("2006 年 1 月"), dim(21, 18), color("#205544", "#e6f3ea")).Style(s.FontWeight(650))
				symbol("ChevronDown", 16, green())
			})
			spacer()
			step := func(n int, name, key string) {
				tap(func() { move(start.AddDate(0, n, 0).Format("2006-01")) }).Label(name).Style(s.Width(32), s.MinHeight(32), s.Padding(0), s.Background(color("#ffffff", "#20372f")), touchPad(6, 4)).Children(func() { symbol(key, 18, green()) })
			}
			step(-1, "上月", "ChevronLeft")
			step(1, "下月", "ChevronRight")
		})
	})
}

func monthGrid(start time.Time, length int, days map[string]int, sel string, selectDay func(string)) {
	offset := (int(start.Weekday()) + 6) % 7
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 7)).Children(func() {
		for week := -1; week*7 < offset+length; week++ {
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				for col, weekday := range []rune("一二三四五六日") {
					j := week*7 + col - offset + 1
					cell := ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Center))
					if week < 0 {
						fg := muted()
						if col >= 5 {
							fg = green()
						}
						cell.Style(s.Height(26)).Children(func() { text(string(weekday), 12, fg) })
						continue
					}
					if j < 1 || j > length {
						continue
					}
					dd := start.AddDate(0, 0, j-1).Format(time.DateOnly)
					count := days[dd]
					cell.Style(s.MinHeight(dim(45, 39)), s.Hover(s.Opacity(.75)), s.Cursor(s.CursorPointer)).Focusable().Label(fmt.Sprintf("%s，到期 %d 件", dd, count)).OnClick(func() { selectDay(dd) }).Children(func() {
						mark := ui.Column().Style(s.Width(dim(42, 36)), s.MaxWidth(s.Fill), s.MinHeight(dim(41, 36)), s.Align(s.Center), s.Justify(s.Center), s.Radius(13))
						fg, tint := ink(), green()
						switch {
						case dd == sel || dd == day && sel == "":
							mark.Style(s.Background(green()))
							fg, tint = color("#ffffff", "#142f26"), color("#dcf8ed", "#1d4939")
						case dd == day:
							mark.Style(s.BorderWidth(1), s.BorderColor(green()))
							fg = green()
						case count > 0:
							mark.Style(s.Background(wash()))
							fg = green()
						}
						mark.Children(func() {
							num := text(fmt.Sprint(j), dim(16, 14), fg)
							if count > 0 || dd == day || dd == sel {
								num.Style(s.FontWeight(650))
							}
							if count > 0 {
								text(fmt.Sprintf("%d件", count), 10, tint).Style(s.MaxLines(1))
							}
						})
					})
				}
			})
		}
	})
}

func monthSummary(f core.Filter, total int, groups map[string]int) {
	keys := slices.Sorted(maps.Keys(groups))
	slices.SortStableFunc(keys, func(a, b string) int { return groups[b] - groups[a] })
	label := func(id string) core.Label {
		if id == "-" {
			return core.Label{Name: "未分类", Color: 5}
		}
		return state.Data.Categories[id]
	}
	chip := func(id string) {
		l := label(id)
		tap(func() { g := f; g.Category = id; listing(g) }).Style(s.MinHeight(29), s.MaxWidth(s.Fill), s.Padding(4, 10), s.Background(bg()), touchPad(4, 3)).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex(categoryColors[l.Color][1])))
			text(l.Name, 13, ink()).Style(s.MaxLines(1), s.MaxWidth(s.Percent(65)))
			text(fmt.Sprint(groups[id]), 13, ink()).Style(s.FontWeight(650))
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(0, float32(dim(20, 15)))).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1, 0, 0, 0), s.BorderColor(line()), s.Padding(11, 0), s.Gap(10)).Children(func() {
			row(func() {
				tap(func() { listing(f) }).Style(s.Padding(0), s.MinHeight(30), touchPad(6, 5)).Children(func() {
					text("本月到期", 14, ink()).Style(s.FontWeight(550))
					text(fmt.Sprint(total), 19, green()).Style(s.FontWeight(700))
					text("件", 13, muted())
					symbol("ChevronRight", 14, muted())
				})
				if len(keys) == 1 {
					spacer()
					ui.Row().Style(s.MaxWidth(s.Percent(50)), s.MinWidth(0)).Children(func() { chip(keys[0]) })
				}
			})
			if len(keys) > 1 {
				ui.Row().Style(s.Width(s.Fill), s.Height(6), s.Gap(2), s.Radius(3), s.Overflow(s.Clip)).Children(func() {
					for _, id := range keys {
						ui.Box().Style(s.Width(0), s.Grow(float32(groups[id])), s.Height(6), s.Background(s.Hex(categoryColors[label(id).Color][1])))
					}
				})
				flow(func() {
					for _, id := range keys {
						chip(id)
					}
				})
			}
		})
	})
}

func statsEmpty(key, msg string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.MinHeight(dim(68, 54))).Children(func() {
		ui.Box().Style(s.Width(33), s.Height(33), s.Radius(12), s.Align(s.Center), s.Justify(s.Center), s.Background(wash())).Children(func() { symbol(key, 18, green()) })
		text(msg, 14, muted())
	})
}

func paymentSummary(m string, totals map[string]core.Total, cur string, toggle func(string)) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
		text("本月续期实付", dim(19, 16), ink()).Style(s.FontWeight(650))
		card(func() {
			if len(totals) == 0 {
				statsEmpty("Wallet", "暂无实付记录")
			}
			for i, k := range slices.Sorted(maps.Keys(totals)) {
				total := totals[k]
				amount := core.Money{Currency: k, Minor: total.Minor}
				b := bar(func() { toggle(k) })
				if i == len(totals)-1 && cur != k {
					b.Style(s.BorderWidth(0))
				}
				b.Children(func() {
					listArt("Wallet")
					text(amount.String(), dim(18, 16), ink()).Style(s.Grow(1), s.FontWeight(650))
					text(fmt.Sprintf("%d 笔", total.Count), 13, muted())
					key := "ChevronDown"
					if cur == k {
						key = "ChevronUp"
					}
					symbol(key, 16, muted())
				})
				if cur != k {
					continue
				}
				remaining := total.Count
				for _, id := range slices.Sorted(maps.Keys(state.Data.Items)) {
					x := state.Data.Items[id]
					if x.Deleted != nil {
						continue
					}
					for _, e := range x.History.Events {
						if e.Undo != nil || e.Paid == nil || e.Paid.Currency != k || !strings.HasPrefix(e.Date, m) {
							continue
						}
						remaining--
						detail := bar(func() { open("/item/" + id) })
						if remaining == 0 && i == len(totals)-1 {
							detail.Style(s.BorderWidth(0))
						}
						detail.Children(func() {
							ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(4)).Children(func() {
								text(x.Name, 14, ink()).Style(s.MaxLines(2))
								text(e.Date, 12, muted())
							})
							text(e.Paid.String(), 14, ink()).Style(s.MaxWidth(s.Percent(55)), s.FontWeight(550))
							symbol("ChevronRight", 14, muted())
						})
					}
				}
			}
		})
	})
}
