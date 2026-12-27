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
	"unicode/utf8"
)

type value = ui.Signal[string]

func val(v string) *value { return ui.NewSignal(v) }
func inputLook() s.Attr {
	return s.Of(s.Height(dim(52, 45)), s.Radius(14), s.FontSize(dim(15, 14)), s.TextColor(ink()), s.Background(color("#ffffff", "#20332a")), s.BorderWidth(1), s.BorderColor(color("#dbe7df", "#405e50")), s.Padding(0, 16))
}
func labelText(t string) { text(t, 13, muted()).Style(s.MarginBottom(dim(9, 6))) }

// Scroll again after the soft keyboard changes the viewport. Following
// height and focus only leaves manual scrolling alone while typing.
func keepVisible(el ui.Element) {
	var height float32
	ui.AfterFrame(func() {
		if !narrow() || !el.FocusWithin() {
			height = 0
			return
		}
		insets := ctx.SafeArea().Get()
		now := ctx.Size().Get().Height - insets.Top - insets.Bottom
		if height == 0 || now < height {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		}
		height = now
	})
}
func field(label string, v *value) ui.Element {
	var el ui.Element
	stack(func() {
		if label != "" {
			labelText(label)
		}
		el = ui.TextInput(v).Style(s.Width(s.Fill), inputLook())
	})
	keepVisible(el)
	return el
}
func dateField(label string, v *value) ui.Element {
	var el ui.Element
	stack(func() {
		if label != "" {
			labelText(label)
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			calendarLabel := "选择" + label
			placeholder := "YYYY-MM-DD"
			if label == "" {
				calendarLabel = "选择到期日"
				placeholder = "选择日期或输入 YYYY-MM-DD"
			}
			el = ui.TextInput(v).Placeholder(placeholder).Style(s.Width(s.Fill), inputLook(), s.PaddingRight(48))
			choose := func() { pickDate(calendarLabel, v, el) }
			ui.Show(func() bool { return !el.Focused() && (narrow() || validDay(v.Get())) }, func() {
				tap(func() {
					if narrow() {
						choose()
					} else {
						el.Focus()
					}
				}).Style(s.Position(s.Absolute), s.Top(2), s.Left(2), s.Right(48), s.Bottom(2), s.Background(color("#ffffff", "#20332a")), s.Radius(14), s.Justify(s.Start), s.Padding(0, 13)).Children(func() {
					ui.Text(func() string {
						if v.Get() == "" {
							return "选择日期"
						}
						return dateCN(v.Get())
					}).Style(s.FontSize(16), s.MaxLines(1), s.Dynamic(func() s.Attr {
						if v.Get() == "" {
							return s.TextColor(muted())
						}
						return s.TextColor(ink())
					}))
				})
			})
			tap(choose).Label(calendarLabel).Style(s.Position(s.Absolute), s.Top(dim(5, 1)), s.Right(5), s.Width(44), touchPad(3, 2)).Children(func() { symbol("CalendarDays", 19, muted()) })
		})
	})
	keepVisible(el)
	return el
}
func moneyField(label string, a, c *value) ui.Element {
	var el ui.Element
	stack(func() {
		labelText(label)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), inputLook(), s.Padding(0, 4)).Children(func() {
			flat := s.Of(s.Height(40), s.Background(color("#ffffff", "#20332a")), s.BorderWidth(0), s.FontSize(15), s.TextColor(ink()))
			choose := func() { pickCurrency(c) }
			tap(choose).Style(s.Padding(0, 12)).Children(func() { ui.Text(c).Style(s.FontSize(15), s.TextColor(ink())) })
			el = ui.TextInput(a).Placeholder("选填").Style(flat, s.Grow(1), s.Width(0), s.MinWidth(0))
			tap(choose).Label("选择币种").Children(func() { symbol("ChevronDown", 19, muted()) })
		})
	})
	keepVisible(el)
	return el
}
func coin(m *core.Money) string {
	if m != nil {
		return m.Currency
	}
	return "CNY"
}

// Keep validation next to its field, including while the IME resizes the view.
type fieldIssue struct {
	source  *value
	message string
}
type feedback = ui.Signal[fieldIssue]

func inlineError(issue *feedback, source *value) {
	ui.Watch(source.Get, func(_, _ string) {
		if issue.Peek().source == source {
			issue.Set(fieldIssue{})
		}
	})
	ui.Show(func() bool { return issue.Get().source == source }, func() {
		ui.Text(func() string { return issue.Get().message }).Style(s.FontSize(13), s.TextColor(red()), s.MarginTop(-7))
	})
}
func fail(issue *feedback, source *value, el ui.Element, msg string) {
	issue.Set(fieldIssue{source, msg})
	el.Focus()
}

func validDay(d string) bool { t, e := time.Parse(time.DateOnly, d); return e == nil && t.Year() > 0 }
func finish() {
	dirty = nil
	back()
}
func missing() { title("事项已移除"); entry("前往回收站", func() { open("/trash") }) }
func guardItem(id string, old core.Item) bool {
	if now := state.Data.Items[id]; changed(now, old) {
		if now.Name == "" || now.Deleted != nil {
			notice.Set("记录已被删除，请复制输入后返回核对。")
		} else {
			ask("资料已变化", "请复制输入后返回核对，避免覆盖其他设备。\n原资料 "+old.Name+" · "+old.History.Due+" · "+old.Ref.String()+"\n"+old.Note+"\n当前 "+now.Name+" · "+now.History.Due+" · "+now.Ref.String()+"\n"+now.Note, "继续编辑", func() {})
		}
		return false
	}
	return true
}
func itemName(n, categoryID *value, draft *ui.Signal[iconChoice]) ui.Element {
	var input ui.Element
	row(func() {
		listArt("FileCheck")
		text("事项名称", 16, ink()).Style(s.FontWeight(600))
	})
	row(func() {
		input = ui.TextInput(n).Placeholder("请输入事项名称").Label("事项名称").Style(
			inputLook(), s.Width(0), s.Grow(1), s.MinWidth(0), s.FontSize(16),
			s.PlaceholderColor(muted()), s.Focused(s.BorderColor(green())),
		)
		tap(func() {
			k := categoryID.Peek()
			pickItemIcon(draft, n.Peek(), category(core.Item{Category: &k}))
		}).Label("选择事项图标").Style(inputLook(), s.Width(dim(52, 45)), s.Padding(0), s.NoShrink(true)).Children(func() {
			ui.Dynamic(func() {
				rev.Get()
				k := categoryID.Get()
				badgeSize(category(core.Item{Category: &k, Icon: draft.Get().resolve(n.Get())}), dim(34, 30))
			})
		})
	})
	keepVisible(input)
	return input
}

func editor(route *ui.Route, id string, bindSave func(func())) func() {
	old, found := state.Data.Items[id]
	if id != "" && (!found || old.Deleted != nil) {
		return missing
	}
	return func() {
		x := core.Clone(old)
		cat := "-"
		if x.Category != nil {
			cat = *x.Category
		}
		if !found {
			cat = router.Query("category")
			if cat == "" {
				cat = "-"
			}
			x.Tags = map[string]bool{}
			x.History.Events = []core.Event{}
		}
		ui.Dynamic(func() {
			if narrow() {
				return
			}
			caption := "添加事项"
			if found {
				caption = "编辑事项"
			}
			heading(caption, true, func() { soft("取消", back) })
		})
		n, d, a, c, note, categoryID := val(x.Name), val(x.History.Due), val(x.Ref.Number()), val(coin(x.Ref)), val(x.Note), val(cat)
		// Only new items start in automatic mode. A saved icon or category
		// preference must survive opening and renaming an existing item.
		draftIcon := ui.NewSignal(iconChoice{auto: !found, fixed: x.Icon})
		more := ui.NewSignal(found)
		tags := ui.NewSignalFunc(x.Tags, nil)
		unsaved := func() bool {
			return n.Peek() != old.Name || changed(draftIcon.Peek().resolve(n.Peek()), old.Icon) || d.Peek() != old.History.Due || note.Peek() != old.Note || a.Peek() != old.Ref.Number() || c.Peek() != coin(old.Ref) || categoryID.Peek() != cat || changed(tags.Peek(), x.Tags)
		}
		ui.Watch(route.Active, func(active, _ bool) {
			if active {
				route.KeepAlive(false)
				dirty = unsaved
			}
		})
		issue := ui.NewSignal(fieldIssue{})
		var name, date, amount, notes ui.Element
		// Repaint controls on theme changes without resetting the draft.
		ui.DynamicOn(func() [2]bool { return [2]bool{ctx.Theme().Dark, narrow()} }, func(_ [2]bool) {
			name = itemName(n, categoryID, draftIcon)
			inlineError(issue, n)
			row(func() {
				listArt("CalendarDays")
				text("到期日", 16, ink()).Style(s.FontWeight(600))
				spacer()
				ui.Text(func() string {
					t, err := time.Parse(time.DateOnly, d.Get())
					if err != nil || t.Year() == 0 {
						return ""
					}
					now, _ := time.Parse(time.DateOnly, day)
					days := (t.Unix() - now.Unix()) / 86400
					if days == 0 {
						return "今天到期"
					}
					if days < 0 {
						return fmt.Sprintf("已过期 %d 天", -days)
					}
					return fmt.Sprintf("还有 %d 天", days)
				}).Style(s.TextColor(green()), s.FontSize(13))
			})
			date = dateField("", d)
			inlineError(issue, d)
			tap(func() { ctx.Blur(); more.Set(!more.Peek()) }).Style(s.Width(s.Fill), s.Radius(0), s.Justify(s.Start), s.Gap(9), s.MinHeight(58), s.Padding(12, 0), s.MarginTop(7), s.BorderWidth(1, 0, 0), s.BorderColor(line())).Children(func() {
				listArt("Tag")
				text("更多信息", 16, ink()).Style(s.FontWeight(600), s.NoShrink(true))
				spacer()
				ui.Dynamic(func() {
					if more.Get() {
						symbol("ChevronUp", 18, muted())
						return
					}
					hint := "分类、标签、金额和备注"
					if ctx.Size().Get().Width < 365 {
						hint = "选填"
					}
					rev.Get()
					if l, ok := state.Data.Categories[categoryID.Get()]; ok {
						hint = l.Name
					} else if len(tags.Get()) > 0 || note.Get() != "" || a.Get() != "" {
						hint = "已填写"
					}
					text(hint, 13, muted()).Style(s.MaxWidth(s.Percent(50)), s.MaxLines(1))
					symbol("ChevronDown", 18, muted())
				})
			})
			ui.Show(more, func() {
				ui.DynamicOn(rev.Get, func(_ int) {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(dim(20, 12)), s.Wrap(true), s.MarginTop(dim(-10, -5))).Children(func() {
						ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(134)).Children(func() {
							labelText("分类")
							row(func() {
								selectCategory(categoryID, route)
							})
						})
						ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(134)).Children(func() {
							labelText("标签")
							tap(func() { pickTags(tags) }).Style(s.Width(s.Fill), inputLook()).Children(func() {
								ui.Text(func() string {
									var names []string
									for _, k := range slices.Sorted(maps.Keys(tags.Get())) {
										names = append(names, state.Data.Tags[k].Name)
									}
									if len(names) == 0 {
										return "选择标签"
									}
									return strings.Join(names, "、")
								}).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.TextColor(ink()))
								symbol("Tag", 19, muted())
							})
						})
					})
				})
				amount = moneyField("参考金额", a, c)
				inlineError(issue, a)
				stack(func() {
					labelText("备注")
					notes = ui.TextArea(note).Placeholder("补充说明或续期方式").Lines(1, 8).Style(s.Width(s.Fill), inputLook(), s.MinHeight(dim(52, 45)), s.Dynamic(func() s.Attr {
						return s.Height(max(dim(52, 45), min(180, 28+22*(1+strings.Count(note.Get(), "\n")+len([]rune(note.Get()))/dim(42, 20)))))
					}), s.Padding(12, 16))
					keepVisible(notes)
				})
				inlineError(issue, note)
			})
		})
		save := func() {
			if !guardItem(id, old) {
				return
			}
			y := core.Clone(old)
			y.Name = strings.TrimSpace(n.Peek())
			y.Icon = draftIcon.Peek().resolve(y.Name)
			y.Note = note.Peek()
			y.Tags = tags.Peek()
			y.Category = nil
			if k := categoryID.Peek(); k != "-" {
				y.Category = &k
			}
			if y.Name == "" || utf8.RuneCountInString(y.Name) > 80 {
				fail(issue, n, name, "名称须为 1 至 80 个字符")
				return
			}
			if !validDay(d.Peek()) {
				fail(issue, d, date, "请填写有效日期，例如 2026-12-27")
				return
			}
			var e error
			y.Ref, e = core.ParseMoney(a.Peek(), c.Peek())
			if e != nil {
				if !more.Peek() {
					more.Set(true)
					issue.Set(fieldIssue{a, e.Error()})
					return
				}
				fail(issue, a, amount, e.Error())
				return
			}
			if utf8.RuneCountInString(y.Note) > 2000 {
				if !more.Peek() {
					more.Set(true)
					issue.Set(fieldIssue{note, "备注不能超过 2,000 个字符"})
					return
				}
				fail(issue, note, notes, "备注不能超过 2,000 个字符")
				return
			}
			y.History.Due = d.Peek()
			if !found {
				y.History.Events = []core.Event{}
			}
			active := y.Active()
			msg := ""
			if len(active) > 0 && d.Peek() != old.History.Due {
				y.History.Events[active[len(active)-1]].To = d.Peek()
				msg = "将同步纠正末笔续期日期，保留实付。"
			}
			for k, z := range state.Data.Items {
				if k != id && z.Deleted == nil && core.Same(z.Name, y.Name) && z.History.Due == y.History.Due {
					msg += "已有同名同日事项，仍要保存吗？"
					break
				}
			}
			commit := func() {
				if !guardItem(id, old) {
					return
				}
				key := id
				if !found {
					key = core.ID()
				}
				mutate(func(data core.Data) { data.Items[key] = y }, false, finish)
			}
			if msg != "" {
				ask("核对修改", msg, "继续保存", commit)
			} else {
				commit()
			}
		}
		bindSave(save)
		ui.Show(func() bool { return !narrow() }, func() { call("保存事项", save) })
	}
}
func renewForm(id, event string) func() {
	old, ok := state.Data.Items[id]
	if !ok || old.Deleted != nil {
		return missing
	}
	i := -1
	active := old.Active()
	r := core.Event{From: old.History.Due, Date: day}
	currency := coin(old.Ref)
	t := "续期"
	if event != "" {
		for _, j := range active {
			if old.History.Events[j].ID == event {
				i = j
			}
		}
		if i < 0 {
			return missing
		}
		r = old.History.Events[i]
		currency = coin(r.Paid)
		t = "纠正续期"
	}
	return func() {
		heading(map[bool]string{true: "纠正续期", false: "记录续期"}[i >= 0], true, func() { soft("取消", back) })
		noteCard(old.Name, "原到期日　"+dateCN(r.From))
		from, to, when, a, c := val(r.From), val(r.To), val(r.Date), val(r.Paid.Number()), val(currency)
		dirty = func() bool {
			return from.Peek() != r.From || to.Peek() != r.To || when.Peek() != r.Date || a.Peek() != r.Paid.Number() || c.Peek() != currency
		}
		if i >= 0 && active[0] == i {
			dateField("原到期日", from)
		}
		issue := ui.NewSignal(fieldIssue{})
		date := dateField("新到期日", to)
		inlineError(issue, to)
		paidDay := dateField("续期日", when)
		inlineError(issue, when)
		amount := moneyField("实付金额（选填）", a, c)
		inlineError(issue, a)
		ui.Text(func() string {
			d, payment := to.Get(), when.Get()
			if !validDay(d) {
				return "填写新的到期日。免费请填 0，留空不计入实付。"
			}
			result := "将续至 " + dateCN(d)
			m, e := core.ParseMoney(a.Get(), c.Get())
			if e == nil && m != nil && validDay(payment) {
				month, _ := time.Parse(time.DateOnly, payment)
				result += "，这笔 " + m.String() + " 会计入 " + month.Format("1 月") + "支出"
			}
			return result + "。"
		}).Style(s.TextColor(muted()), s.FontSize(14))
		call("确认"+t, func() {
			if !guardItem(id, old) {
				return
			}
			if !validDay(to.Peek()) || to.Peek() <= from.Peek() {
				fail(issue, to, date, "请填写晚于原到期日的有效日期")
				return
			}
			if !validDay(when.Peek()) || when.Peek() > day {
				fail(issue, when, paidDay, "续期日无效或晚于今天")
				return
			}
			m, e := core.ParseMoney(a.Peek(), c.Peek())
			if e != nil {
				fail(issue, a, amount, e.Error())
				return
			}
			x := core.Clone(old)
			e = x.Renew(i, core.Event{From: from.Peek(), To: to.Peek(), Date: when.Peek(), Paid: m}, day)
			if e != nil {
				report(e)
				return
			}
			data := core.Clone(state.Data)
			data.Items[id] = x
			if e = data.Check(); e != nil {
				report(e)
				return
			}
			msg := from.Peek() + " → " + to.Peek() + "\n" + when.Peek() + " 实付 " + m.String()
			if i >= 0 && i != active[len(active)-1] {
				msg += "\n下一笔原到期日一并调整为 " + to.Peek()
			}
			ask(t, msg, "确认保存", func() {
				if guardItem(id, old) {
					mutate(func(d core.Data) { d.Items[id] = x }, false, finish)
				}
			})
		})
	}
}
func detailHeader(id string, width float32, compact bool) {
	side := s.Of(s.Width(0), s.Grow(1), s.MinWidth(0), s.Align(s.Center))
	ui.Row().Style(s.Width(s.Fill), s.MaxWidth(width), s.MinHeight(dim(72, 58)), s.Padding(0, 18), s.Align(s.Center)).Children(func() {
		ui.Row().Style(side, s.Justify(s.Start)).Children(func() {
			tap(back).Label("返回").Style(s.Width(44), s.Padding(0), s.MarginLeft(-10)).Children(func() {
				symbol("ChevronLeft", 23, ink())
			})
		})
		text("事项详情", dim(21, 18), ink()).Style(s.FontWeight(650))
		ui.Row().Style(side, s.Justify(s.End)).Children(func() {
			ui.Show(func() bool {
				rev.Get()
				x, ok := state.Data.Items[id]
				return ok && x.Deleted == nil
			}, func() {
				tap(func() { open("/edit/" + id) }).Label("编辑事项").Style(
					s.Background(green()), s.MinHeight(36), s.Padding(7, 14), s.Gap(5), touchPad(6, 3),
				).Children(func() {
					if !compact {
						symbol("Pencil", 16, bg())
					}
					text("编辑", 15, bg()).Style(s.FontWeight(600))
				})
			})
		})
	})
}

func detail(id string) {
	x, ok := state.Data.Items[id]
	if !ok || x.Deleted != nil {
		missing()
		return
	}
	v := state.Data.View(day, "", core.Filter{})
	edit := func() { open("/edit/" + id) }
	landscapeWithIcon(category(x), x.Name, core.Left(v.Days[id]), func() {
		k := "-"
		if x.Category != nil {
			k = *x.Category
		}
		listing(core.Filter{Category: k})
	})
	card(func() {
		menuItem("CalendarDays", "到期日", x.History.Due, edit)
		if len(x.Tags) == 0 {
			menuItem("Tag", "标签", "未添加", edit)
		}
		for _, k := range slices.Sorted(maps.Keys(x.Tags)) {
			menuItem("Tag", "标签", state.Data.Tags[k].Name, func() { listing(core.Filter{Tags: []string{k}}) })
		}
		menuItem("Wallet", "参考金额", x.Ref.String(), edit)
		if x.Note != "" {
			sub("备注")
			text(x.Note, 16, ink()).Selectable()
		}
	})
	a := x.Active()
	if len(a) == 0 {
		sub("暂无续期记录")
	} else {
		sub("续期记录")
	}
	for j, i := range slices.Backward(a) {
		e := x.History.Events[i]
		expanded := ui.NewSignal(false)
		bar(func() { expanded.Set(!expanded.Peek()) }).Children(func() {
			listArt("History")
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() { text(e.Date, 16, ink()).Style(s.FontWeight(550)); text("续至 "+e.To, 13, muted()) })
			text(e.Paid.String(), 14, muted())
			symbol("ChevronRight", 16, muted())
		})
		ui.Show(expanded, func() {
			sub(e.From + " → " + e.To)
			flow(func() {
				link("纠正", func() { open("/renew/" + id + "?event=" + e.ID) })
				if j == len(a)-1 {
					danger("撤销续期", func() {
						askDestructive("撤销末笔续期", "恢复至 "+e.From+"，从统计移除 "+e.Paid.String(), "确认撤销", func() {
							if guardItem(id, x) {
								mutate(func(d core.Data) { y := d.Items[id]; y.Undo(); d.Items[id] = y }, true, nil)
							}
						})
					})
				}
			})
		})
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		action := s.Of(s.MinHeight(36), s.Padding(4, 10), s.Gap(5), touchPad(6, 3))
		tap(func() { open("/renew/" + id) }).Label("续期").Style(action).Children(func() {
			symbol("RefreshCw", 15, green())
			text("续期", 14, green()).Style(s.FontWeight(550))
		})
		ui.Box().Style(s.Width(1), s.Height(14), s.Background(line()))
		tap(func() { confirmTrash(id, x) }).Label("移入回收站").Style(action).Children(func() {
			symbol("Trash2", 15, muted())
			text("移入回收站", 14, muted())
		})
	})
}

func confirmTrash(id string, x core.Item) {
	confirmSheet("移入回收站？", "确认移入", true, func() {
		history := "暂无续期"
		impact := "事项将从清单和统计中隐藏。"
		if n := len(x.Active()); n > 0 {
			history = fmt.Sprintf("%d 笔续期", n)
			impact = "事项将从清单中隐藏，相关支出不再计入统计。"
		}
		card(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(14, 0), s.Gap(12), s.Align(s.Center)).Children(func() {
				badgeSize(category(x), 40)
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					text(x.Name, 17, ink()).Style(s.FontWeight(600))
					text(x.History.Due+" 到期 · "+history, 13, muted())
				})
			})
		})
		text(impact, 15, muted())
		row(func() {
			symbol("History", 17, green())
			text("30 天内可在回收站恢复", 14, green()).Style(s.FontWeight(550))
		})
	}, func() {
		if !guardItem(id, x) {
			return
		}
		mutate(func(d core.Data) {
			y := d.Items[id]
			dd, ts := day, stamp()
			y.Deleted = &dd
			y.Stamp = &ts
			d.Items[id] = y
		}, false, finish)
	})
}
