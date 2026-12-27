//go:build js || android

package main

import (
	"due/core"
	"fmt"
	"maps"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func choiceRow(name string, art func(), selected func() bool, choose func()) {
	tap(choose).Label(name).Style(s.Width(s.Fill), s.MinHeight(54), s.HitSlop(0), s.Padding(10, 14), s.Gap(12), s.Radius(14),
		s.Dynamic(func() s.Attr {
			if selected() {
				return s.Background(wash())
			}
			return s.Background(s.Transparent)
		}), s.Hover(s.Opacity(.8))).Children(func() {
		if art != nil {
			art()
		}
		text(name, 17, ink()).Style(s.Grow(1), s.MinWidth(0))
		ui.Show(selected, func() { symbol("CircleCheck", 23, green()) })
	})
}

func pickCategory(v *value, editor *ui.Route) {
	openSheet(func() {
		var create func()
		if editor != nil {
			create = func() {
				closeSheet()
				ctx.Post(func() {
					if writing || !editor.Active() {
						return
					}
					// Preserve the form and its scroll position until the new category returns.
					editor.KeepAlive(true)
					dirty = nil
					nextCategoryTarget = v
					open("/category/new")
				})
			}
		}
		sheetHeader("选择分类", "新建", create)
		sheetBody(0, func() {
			card(func() {
				ids := append([]string{"-"}, labelIDs(state.Data.Categories)...)
				if editor == nil {
					ids = append([]string{""}, ids...)
				}
				for _, id := range ids {
					art := func() {
						if id == "" {
							symbol("Folder", 26, green())
						} else {
							badgeSize(category(core.Item{Category: &id}), 30)
						}
					}
					choiceRow(categoryName(id), art, func() bool { return v.Get() == id }, func() { v.Set(id); closeSheet() })
				}
			})
		})
	})
}

func pickCurrency(v *value) {
	openSheet(func() {
		sheetHeader("选择币种", "", nil)
		names := map[string]string{"CNY": "人民币", "USD": "美元", "GBP": "英镑", "EUR": "欧元", "HKD": "港币", "JPY": "日元"}
		sheetBody(0, func() {
			card(func() {
				for _, code := range slices.Sorted(maps.Keys(core.Precision)) {
					choiceRow(code+"   "+names[code], nil, func() bool { return v.Get() == code }, func() { v.Set(code); closeSheet() })
				}
			})
		})
	})
}

func pickTags(tags *checks) {
	openSheet(func() {
		draft := ui.NewSignalFunc(maps.Clone(tags.Peek()), nil)
		text("选择标签", 18, ink()).Style(s.FontWeight(650), s.Margin(6, 4))
		sheetBody(58, func() {
			card(func() {
				choiceRow("新建标签", func() { symbol("CirclePlus", 23, green()) }, func() bool { return false }, func() {
					closeSheet()
					ctx.Post(func() {
						labelForm(true, "", func(id string) {
							toggle(draft, id)
							tags.Set(draft.Peek())
						})
					})
				})
				for _, id := range labelIDs(state.Data.Tags) {
					choiceRow(state.Data.Tags[id].Name, func() { symbol("Tag", 21, muted()) }, func() bool { return draft.Get()[id] }, func() { toggle(draft, id) })
				}
			})
		})
		sheetActions("完成", false, func() { tags.Set(draft.Peek()); closeSheet() })
	})
}

// Keep the first of the month as the cursor so 31 January advances to February.
func monthStart(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func monthBrowser(start time.Time, date *value, chooseMonth func(string)) {
	cursor := ui.NewSignal(monthStart(start))
	months := ui.NewSignal(date == nil)
	setMonth := func(next time.Time) {
		if next.Year() < 1 || next.Year() > 9999 {
			return
		}
		if date != nil {
			current, _ := time.Parse(time.DateOnly, date.Peek())
			last := next.AddDate(0, 1, -1).Day()
			date.Set(next.AddDate(0, 0, min(current.Day(), last)-1).Format(time.DateOnly))
		}
		cursor.Set(next)
	}
	move := func(by int) {
		if months.Peek() {
			by *= 12
		}
		setMonth(cursor.Peek().AddDate(0, by, 0))
	}
	nav := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center))
	nav.OverlayShortcut(0, ui.KeyPageUp, func() { move(-1) }).OverlayShortcut(0, ui.KeyPageDown, func() { move(1) })
	if date != nil {
		for key, delta := range map[ui.Key]int{ui.KeyLeft: -1, ui.KeyRight: 1, ui.KeyUp: -7, ui.KeyDown: 7} {
			nav.OverlayShortcut(0, key, func() {
				if months.Peek() {
					return
				}
				current, _ := time.Parse(time.DateOnly, date.Peek())
				next := current.AddDate(0, 0, delta)
				if next.Year() >= 1 && next.Year() <= 9999 {
					date.Set(next.Format(time.DateOnly))
					cursor.Set(monthStart(next))
				}
			})
		}
	}
	nav.Children(func() {
		tap(func() { move(-1) }).Label("上一页").Style(s.Width(44), s.Height(44)).Children(func() { symbol("ChevronLeft", 22, green()) })
		spacer()
		caption := func() string {
			if months.Get() {
				return cursor.Get().Format("2006 年")
			}
			if ctx.Size().Get().Width < 310 {
				return cursor.Get().Format("2006年1月")
			}
			return cursor.Get().Format("2006 年 1 月")
		}
		if date == nil {
			ui.Text(caption).Style(s.FontSize(19), s.FontWeight(650), s.TextColor(ink()))
		} else {
			tap(func() { months.Set(!months.Peek()) }).Style(s.Padding(0, 4)).Children(func() {
				ui.Text(caption).Style(s.FontSize(18), s.FontWeight(650), s.TextColor(ink()))
				ui.Dynamic(func() {
					if months.Get() {
						symbol("ChevronUp", 17, green())
					} else {
						symbol("ChevronDown", 17, green())
					}
				})
			})
		}
		spacer()
		tap(func() { move(1) }).Label("下一页").Style(s.Width(44), s.Height(44)).Children(func() { symbol("ChevronRight", 22, green()) })
	})
	ui.Dynamic(func() {
		first := cursor.Get()
		if months.Get() {
			height := float32(54)
			if date != nil {
				height = (32 + 6*calendarRowHeight()) / 4
			}
			for r := range 4 {
				row(func() {
					for col := range 3 {
						m := time.Date(first.Year(), time.Month(r*3+col+1), 1, 0, 0, 0, 0, time.UTC)
						b := tap(func() {
							if date == nil {
								chooseMonth(m.Format("2006-01"))
								closeSheet()
								return
							}
							setMonth(m)
							months.Set(false)
						}).Style(s.Grow(1), s.Width(0), s.MinHeight(height), s.HitSlop(0), s.Radius(16))
						if m.Equal(monthStart(start)) && date == nil || date != nil && m.Equal(first) {
							b.Style(s.Background(wash()))
						}
						b.Children(func() { text(m.Format("1 月"), 17, ink()) })
					}
				})
			}
			return
		}
		calendarGrid(first, date, cursor)
	})
}

const dateFooterHeight = 58

// Fit six weeks above Save, allowing scrolling on very short screens.
func calendarRowHeight() float32 {
	h := sheetScrollHeight(sheetHeaderHeight + dateFooterHeight)
	return max(34, min(46, (h-12-44-32)/6)) // padding, month navigation, weekdays
}

func calendarGrid(first time.Time, date *value, cursor *ui.Signal[time.Time]) {
	height := calendarRowHeight()
	size := min(40, height-2, (ctx.Size().Get().Width-44)/7)
	offset := (int(first.Weekday()) + 6) % 7
	last := first.AddDate(0, 1, -1).Day()
	for week := -1; week < 6; week++ {
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			for col := range 7 {
				cell := ui.Box().Style(s.Width(0), s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
				n := week*7 + col - offset + 1
				if week < 0 {
					cell.Style(s.Height(32)).Children(func() { text(string([]rune("一二三四五六日")[col]), 14, muted()) })
					continue
				}
				d := first.AddDate(0, 0, n-1)
				if d.Year() < 1 || d.Year() > 9999 {
					continue
				}
				key := d.Format(time.DateOnly)
				cell.Style(s.Height(height), s.Radius(20), s.Hover(s.Background(wash())), s.Cursor(s.CursorPointer)).Focusable().Label(dateCN(key)).OnClick(func() { date.Set(key); cursor.Set(monthStart(d)) }).Children(func() {
					ui.DynamicOn(func() bool { return date.Get() == key }, func(active bool) {
						c := ink()
						if n < 1 || n > last {
							c = muted()
						}
						dot := ui.Box().Style(s.Width(size), s.MaxWidth(s.Fill), s.Height(size), s.Radius(20), s.Align(s.Center), s.Justify(s.Center))
						if active {
							dot.Style(s.Background(green()))
							c = bg()
						} else if key == day {
							dot.Style(s.BorderWidth(1), s.BorderColor(green()))
							c = green()
						}
						dot.Children(func() { text(fmt.Sprint(d.Day()), 17, c).Style(s.FontWeight(550)) })
					})
				})
			}
		})
	}
}

func pickDate(label string, v *value, input ui.Element) {
	openSheet(func() {
		start := v.Peek()
		if !validDay(start) {
			start = day
		}
		d, _ := time.Parse(time.DateOnly, start)
		draft := val(start)
		sheetHeader(label, "今天", func() { v.Set(day); closeSheet() })
		sheetBody(dateFooterHeight, func() {
			ui.Column().Style(s.Width(s.Fill), s.Background(color("#ffffff", "#1c1d21")), s.Radius(20), s.Padding(6)).Children(func() {
				monthBrowser(d, draft, nil)
			})
		})
		row(func() {
			link("手动输入", func() { closeSheet(); ctx.Post(func() { input.Focus() }) })
			link("清空", func() { v.Set(""); closeSheet() })
			spacer()
			btn("保存", func() { v.Set(draft.Peek()); closeSheet() })
		})
	})
}
