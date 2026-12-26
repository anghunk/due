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
)

func labelIDs(m map[string]core.Label) []string {
	ids := slices.Sorted(maps.Keys(m))
	slices.SortStableFunc(ids, func(a, b string) int { return strings.Compare(m[a].Name, m[b].Name) })
	return ids
}
func selectCategory(v *value, all bool) {
	ids := append([]string{"-"}, labelIDs(state.Data.Categories)...)
	if all {
		ids = append([]string{""}, ids...)
	} else {
		ids = append(ids, "new")
	}
	selection := v
	if !all {
		selection = val(v.Peek())
		ui.Watch(v.Get, func(k, _ string) { selection.Set(k) })
		ui.Watch(selection.Get, func(k, prev string) {
			if k == "new" {
				selection.Set(prev)
				ctx.Post(func() { labelForm(false, "", v.Set) })
			} else {
				v.Set(k)
			}
		})
	}
	ui.SelectNamed(selection, ids, func(k string) string {
		if k == "new" {
			return "＋ 新建分类"
		}
		if k == "-" {
			return "未分类"
		}
		if k == "" {
			return "全部分类"
		}
		if l, ok := state.Data.Categories[k]; ok {
			return l.Name
		}
		return "分类已移除"
	}).Style(s.Width(0), s.MinWidth(0), s.Grow(1), inputLook())
}

type checks = ui.Signal[map[string]bool]

func toggle(tags *checks, k string) {
	t := maps.Clone(tags.Peek())
	if t[k] {
		delete(t, k)
	} else {
		t[k] = true
	}
	tags.Set(t)
}
func chip(name string, on func() bool, click func()) {
	tap(click).Style(s.MinHeight(dim(36, 32)), touchPad(8, 2), s.Padding(dim(8, 7), float32(dim(17, 8))), s.Dynamic(func() s.Attr {
		if on() {
			return s.Background(wash())
		}
		return s.Background(color("#f3f7f4", "#20332a"))
	})).Children(func() {
		ui.Text(name).Style(s.FontSize(dim(14, 12)), s.Dynamic(func() s.Attr {
			if on() {
				return s.Of(s.TextColor(green()), s.FontWeight(650))
			}
			return s.Of(s.TextColor(muted()), s.FontWeight(400))
		}))
	})
}
func tagChip(tags *checks, k string) {
	chip("#"+state.Data.Tags[k].Name, func() bool { return tags.Get()[k] }, func() { toggle(tags, k) })
}
func group(tags bool, d core.Data) map[string]core.Label {
	if tags {
		return d.Tags
	}
	return d.Categories
}
func matches(tags bool, id string) core.Filter {
	if tags {
		return core.Filter{Tags: []string{id}}
	}
	return core.Filter{Category: id}
}
func labelForm(tags bool, id string, done func(string)) {
	old := group(tags, state.Data)[id]
	dialog = func() {
		n := val(old.Name)
		i, c := ui.NewSignal(old.Icon), ui.NewSignal(old.Color)
		title(map[bool]string{true: "标签", false: "分类"}[tags])
		field("名称 · 最多 20 个字符", n)
		if !tags {
			ui.Dynamic(func() { badge(core.Label{Icon: i.Get(), Color: c.Get()}) })
			flow(func() {
				for j := range categoryShapes {
					tap(func() { i.Set(j) }).Style(s.Padding(5), s.Radius(11), s.Dynamic(func() s.Attr {
						if j == i.Get() {
							return s.Background(wash())
						}
						return s.Background(bg())
					})).Children(func() { ui.Dynamic(func() { drawCategory(j, c.Get(), 27) }) })
				}
			})
			flow(func() {
				for j, t := range []string{"紫", "蓝", "绿", "棕", "粉", "松"} {
					chip(t, func() bool { return c.Get() == j }, func() { c.Set(j) })
				}
			})
		}
		msg := val("")
		ui.Text(msg).Style(s.TextColor(red()))
		flow(func() {
			link("取消", func() { modal.Set(false) })
			btn("保存", func() {
				if group(tags, state.Data)[id] != old {
					msg.Set("名称已变化，请重开")
					return
				}
				d := core.Clone(state.Data)
				k := id
				if k == "" {
					k = core.ID()
				}
				group(tags, d)[k] = core.Label{Name: strings.TrimSpace(n.Peek()), Icon: i.Peek(), Color: c.Peek()}
				if e := d.Check(); e != nil {
					msg.Set(e.Error())
					return
				}
				change(d, false, func() {
					modal.Set(false)
					if done != nil {
						done(k)
					}
				})
			})
			if id != "" {
				danger("移除", func() {
					n := len(state.Data.View(day, "", matches(tags, id)).List)
					modal.Set(false)
					ctx.Post(func() {
						ask("移除 "+old.Name, fmt.Sprintf("解除 %d 件当前事项及回收站中的关联，保留事项和历史。", n), "确认移除", func() {
							if group(tags, state.Data)[id] == old {
								mutate(func(d core.Data) { d.Remove(map[bool]string{true: "tags", false: "categories"}[tags], id) }, true, nil)
							}
						})
					})
				})
			}
		})
	}
	modal.Set(true)
}
func groupsPage() func() {
	return func() {
		tags := ui.NewSignal(false)
		heading("分类", false, func() {
			ui.Dynamic(func() {
				soft(map[bool]string{true: "＋ 新建标签", false: "＋ 新建分类"}[tags.Get()], func() { labelForm(tags.Peek(), "", nil) })
			})
		})
		row(func() {
			chip("分类", func() bool { return !tags.Get() }, func() { tags.Set(false) })
			chip("标签", tags.Get, func() { tags.Set(true) })

		})
		ui.Dynamic(func() {
			rev.Get()
			t := tags.Get()
			g := group(t, state.Data)
			ids := labelIDs(g)
			if !t {
				slices.Sort(ids)
				ids = append(ids, "-")
			}
			counts := map[string]int{}
			for _, x := range state.Data.Items {
				if x.Deleted != nil {
					continue
				}
				if t {
					for k := range x.Tags {
						counts[k]++
					}
				} else if x.Category == nil {
					counts["-"]++
				} else {
					counts[*x.Category]++
				}
			}
			if len(ids) == 0 {
				sub("还没有标签，可以为事项添加多个标签。")
			}
			stack(func() {
				for _, id := range ids {
					l := g[id]
					if id == "-" {
						l = category(core.Item{})
					}
					bar(func() { listing(matches(t, id)) }).Style(s.MinHeight(dim(73, 60))).Children(func() {
						if !t {
							badgeSize(l, dim(40, 35))
						} else {
							listArt("Tag")
						}
						text(l.Name, dim(16, 15), ink()).Style(s.FontWeight(550), s.Grow(1))
						sub(fmt.Sprintf("%d 件", counts[id]))
						symbol("ChevronRight", 16, muted())
					})
				}
			})
		})
	}
}
func listPage(f core.Filter, focus bool) func() {
	return func() {
		q, cat, start, end, filter, order := val(f.Q), val(f.Category), val(f.Start), val(f.End), val(f.State), val(f.Sort)
		set := map[string]bool{}
		for _, id := range f.Tags {
			set[id] = true
		}
		tags := ui.NewSignalFunc(set, nil)
		expand := ui.NewSignal(cat.Peek() != "" || len(set) > 0 || f.Start != "" || f.End != "")
		reset := func() {
			for _, v := range []*value{q, cat, start, end, filter, order} {
				v.Set("")
			}
			tags.Set(map[string]bool{})
		}
		placeholder := "搜索事项、分类、标签或备注"
		if f.Trash {
			heading("回收站", true, func() { soft("清空", func() { purge(state.Data.View(day, "", core.Filter{Trash: true}).List) }) })
			sub("移入后保留 30 天。恢复时，续期记录和对应的支出也会一同回来。")
			placeholder = "搜索已删除的事项"
		} else {
			heading("全部事项", true, func() {
				tap(func() { expand.Set(!expand.Peek()) }).Style(s.Padding(0), s.MinHeight(34), touchPad(7, 3)).Children(func() { text("筛选", 14, green()); symbol("SlidersHorizontal", 19, green()) })
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			input := ui.TextInput(q).Placeholder(placeholder).Style(s.Width(s.Fill), inputLook(), s.PaddingRight(52))
			if focus {
				ctx.Post(func() { input.Focus() })
			}
			tap(func() {
				if q.Peek() != "" {
					q.Set("")
				}
				input.Focus()
			}).Style(s.Position(s.Absolute), s.Right(4)).Children(func() {
				ui.Dynamic(func() {
					if q.Get() != "" {
						text("清除", 14, green())
					} else {
						symbol("Search", 19, muted())
					}
				})
			})
		})
		if !f.Trash {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(dim(10, 5)), s.MarginTop(4)).Children(func() {
				for i, name := range []string{"全部", "已过期", "即将到期", "有效中"} {
					v := []string{"", "past", "soon", "later"}[i]
					chip(name, func() bool { return filter.Get() == v }, func() { filter.Set(v) })
				}
			})
			ui.Show(expand, func() {
				flow(func() {
					soft("重置", reset)
					soft("＋ 添加事项", func() { open("/edit?category=" + cat.Peek()) })
				})
				ui.Dynamic(func() {
					rev.Get()
					k := cat.Get()
					if l, ok := state.Data.Categories[k]; ok {
						soft("编辑分类 · "+l.Name, func() { labelForm(false, k, nil) })
					}
					for _, id := range slices.Sorted(maps.Keys(tags.Get())) {
						if l, ok := state.Data.Tags[id]; ok {
							soft("编辑标签 · "+l.Name, func() { labelForm(true, id, nil) })
						}
					}
				})
				ui.DynamicOn(rev.Get, func(_ int) {
					row(func() { selectCategory(cat, true) })
					flow(func() {
						for _, id := range labelIDs(state.Data.Tags) {
							tagChip(tags, id)
						}
					})
				})
				dateField("起始日", start)
				dateField("截止日", end)
			})
		}
		ui.Dynamic(func() {
			rev.Get()
			v := core.Filter{Q: q.Get(), Category: cat.Get(), Tags: slices.Sorted(maps.Keys(tags.Get())), Start: start.Get(), End: end.Get(), State: filter.Get(), Sort: order.Get(), Trash: f.Trash}
			if v.Start != "" && !validDay(v.Start) || v.End != "" && !validDay(v.End) || v.End != "" && v.Start > v.End {
				sub("请核对起止日期")
				return
			}
			if !expand.Get() && (v.Category != "" || len(v.Tags) > 0 || v.Start != "" || v.End != "") {
				flow(func() {
					if v.Category != "" {
						name := "未分类"
						if v.Category != "-" {
							name = state.Data.Categories[v.Category].Name
						}
						link(name+" ×", func() { cat.Set("") })
					}
					for _, id := range v.Tags {
						link("#"+state.Data.Tags[id].Name+" ×", func() { toggle(tags, id) })
					}
					if v.Start != "" {
						link("从 "+v.Start+" ×", func() { start.Set("") })
					}
					if v.End != "" {
						link("至 "+v.End+" ×", func() { end.Set("") })
					}
				})
			}
			out := state.Data.View(day, "", v)
			if !f.Trash {
				row(func() {
					sub(fmt.Sprintf("共 %d 件", len(out.List)))
					spacer()

					tap(func() { order.Set(map[string]string{"": "desc", "desc": "name", "name": ""}[order.Peek()]) }).Style(s.Padding(0), s.MinHeight(23), touchPad(10, 3)).Children(func() {
						text(map[string]string{"": "到期日从近到远", "desc": "到期日从远到近", "name": "名称升序"}[v.Sort], 13, muted())
						symbol("ArrowDownWideNarrow", 18, muted())
					})
				})
			}
			if len(out.List) == 0 {
				link("没有匹配事项 · 清空筛选", reset)
			}
			ui.Column().Style(s.Width(s.Fill), s.MarginTop(map[bool]int{true: -14, false: -7}[f.Trash])).Children(func() {
				for index, id := range out.List {
					if f.Trash {
						trashRow(id)
					} else {
						itemLine(id, out.Days[id], index == len(out.List)-1, false)
					}
				}
			})
		})
	}
}
func purge(ids []string) {
	if len(ids) == 0 {
		return
	}
	r := state.Rev
	n := 0
	for _, id := range ids {
		n += len(state.Data.Items[id].Active())
	}
	ask("彻底删除？", fmt.Sprintf("%d 件事项、%d 笔续期将无法恢复到统计，删除标记会同步到其他设备。旧备份仍可能含有正文。", len(ids), n), "彻底删除", func() {
		if r != state.Rev {
			notice.Set("数据已变化，请重新核对")
			return
		}
		mutate(func(d core.Data) {
			for _, id := range ids {
				d.Remove("items", id)
			}
		}, true, nil)
	})
}
func trashRow(id string) {
	x := state.Data.Items[id]
	ui.Row().Style(s.Width(s.Fill), s.Padding(16, 0), s.Align(s.Center), s.Gap(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(line())).Children(func() {
		badgeSize(category(x), dim(40, 35))
		ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(4)).Children(func() {
			text(x.Name, 16, ink()).Style(s.FontWeight(550))
			text(*x.Deleted+" 删除 · "+core.Shift(*x.Deleted, 30)+" 清理", 13, muted())
		})
		link("恢复", func() {
			ask("恢复 "+x.Name, fmt.Sprintf("归入%s，恢复 %d 笔有效续期和相关支出。", category(x).Name, len(x.Active())), "确认恢复", func() {
				if guardItem(id, x) {
					mutate(func(d core.Data) { y := d.Items[id]; y.Deleted = nil; y.Stamp = nil; d.Items[id] = y }, false, nil)
				}
			})
		})
	})
	ui.Column().Style(s.Padding(20, 0), s.Align(s.Start), s.Gap(4)).Children(func() {
		sub("原到期日　" + x.History.Due)
		tap(func() { purge([]string{id}) }).Style(s.Padding(0), s.MinHeight(32)).Children(func() { text("彻底删除", 14, red()) })
	})
}
