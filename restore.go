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

type Review struct {
	Source  core.Package
	Base    core.Data
	Rev     int
	Choices map[string]string
	Submit  func(core.Data)
	Cloud   bool
}

var pending *Review

func review(p core.Package, b core.Data, submit func(core.Data)) {
	choices := map[string]string{}
	if c := state.Cloud; submit != nil && c != nil && c.Conflict != nil && c.Conflict.ID == p.ID {
		maps.Copy(choices, c.Choices)
	}
	pending = &Review{p, b, state.Rev, choices, submit, submit != nil}
	open("/restore/" + core.ID())
}
func preview(p core.Package) { review(p, core.Data{}, nil) }
func summary(d core.Data) string {
	v := d.View(day, "", core.Filter{})
	n := 0
	for _, x := range d.Items {
		n += len(x.Active())
	}
	msg := fmt.Sprintf("当前 %d 件，回收站 %d 件，续期 %d 笔，删除标记 %d 个", len(v.List), len(d.Items)-len(v.List), n, len(d.Tombstones))
	for _, c := range slices.Sorted(maps.Keys(v.Totals)) {
		t := v.Totals[c]
		m := core.Money{Currency: c, Minor: t.Minor}
		msg += fmt.Sprintf("\n%s · %d 笔", m.String(), t.Count)
	}
	return msg
}
func restorePage() func() {
	p := pending
	pending = nil
	if p == nil {
		return func() {
			heading("恢复预览", true, nil)
			sub("预览已关闭，请重新选择来源")
		}
	}
	return func() {
		later := func() {
			if c := state.Cloud; p.Cloud && c != nil && c.Conflict != nil && c.Conflict.ID == p.Source.ID && p.Rev == state.Rev {
				q := state
				conn := *c
				conn.Choices = maps.Clone(p.Choices)
				q.Cloud = &conn
				save(q, "", func(e error) {
					if e != nil {
						report(e)
					} else {
						back()
					}
				})
			} else {
				back()
			}
		}
		d := p.Source.Data
		added, updated, duplicates := 0, 0, 0
		var addedNames []string
		deleted := 0
		for id, x := range state.Data.Items {
			if x.Deleted == nil && (d.Tombstones["items/"+id] != "" || d.Items[id].Deleted != nil) {
				deleted++
			}
		}
		names := map[string]bool{}
		for _, x := range state.Data.Items {
			names[x.Name] = true
		}
		for _, id := range slices.Sorted(maps.Keys(d.Items)) {
			x := d.Items[id]
			if y, ok := state.Data.Items[id]; !ok {
				added++
				if len(addedNames) < 3 {
					addedNames = append(addedNames, x.Name)
				}
				if names[x.Name] {
					duplicates++
				}
			} else if changed(x, y) {
				updated++
			}
		}
		m := core.Merger{Choices: p.Choices}
		result := m.Merge(p.Base, state.Data, d)
		conflict := len(m.Diff) > 0
		if conflict {
			heading("选择保留的版本", true, func() { soft("稍后处理", later) })
		} else {
			heading(map[bool]string{true: "同步预览", false: "恢复预览"}[p.Cloud], true, func() { soft("取消", back) })
		}
		summaries := func() {
			ask("核对差异", "来源 "+localTime(p.Source.Export)+"\n"+summary(d)+"\n\n本机 "+summary(state.Data)+fmt.Sprintf("\n新增 %d · 变化 %d · 删除 %d · 冲突 %d · 同名不同 ID %d（均保留）", added, updated, deleted, len(m.Diff), duplicates), "返回预览", func() {})
		}
		if !conflict {
			noteCard(localTime(p.Source.Export)+map[bool]string{true: " 的同步数据", false: " 的备份"}[p.Cloud], "将合并到本机，请先核对变动。")
			stack(func() {
				bar(summaries).Style(s.MinHeight(dim(79, 60))).Children(func() {
					symbol("CirclePlus", 19, green())
					ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(4)).Children(func() {
						text("将添加", 16, ink()).Style(s.FontWeight(550))
						if len(addedNames) > 0 {
							sub(strings.Join(addedNames, "、"))
						}
					})
					sub(fmt.Sprintf("%d 件", added))
					symbol("ChevronRight", 16, muted())
				})
				menuLine("FileCheck", "内容相同", fmt.Sprintf("%d 件", len(d.Items)-added-updated), 62, summaries)
				if updated+deleted+duplicates > 0 {
					menuLine("History", "变化 / 删除 / 同名", fmt.Sprintf("%d / %d / %d", updated, deleted, duplicates), 62, summaries)
				}
				menuLine("CircleCheck", "需要处理", "0 件", 62, summaries)
				delta := "无"
				if changed(result.View(day, "", core.Filter{}).Totals, state.Data.View(day, "", core.Filter{}).Totals) {
					delta = "查看明细"
				}
				menuLine("Wallet", "支出变化", delta, 62, func() {
					ask("支出变化", "当前\n"+summary(state.Data)+"\n\n合并后\n"+summary(result), "返回预览", func() {})
				})
			})
			sub("确认前请核对")
			sub("会先保存本机快照。合并完成后，新增内容将同步到其他已连接的设备。")
		}
		for _, v := range m.Diff {
			historyID := strings.TrimSuffix(strings.TrimPrefix(v.Key, "items/"), "/history")
			timeline := strings.HasSuffix(v.Key, "/history") && strings.HasPrefix(v.Key, "items/")
			if timeline {
				title := strings.TrimSuffix(v.Title, " · 到期日与全部续期")
				hint := "到期日与续期记录不同，请选择完整的一份。"
				if v.Base != "" {
					d, _, _ := strings.Cut(v.Base, "\n")
					hint = "两边的续期记录不同。原到期日为 " + dateCN(d) + "。"
				}
				noteCard(title, hint)
			} else {
				noteCard(v.Title, "请核对两个版本，保留其中一份。")
			}
			if strings.Contains(v.Key, "/rename/") {
				n := val(p.Choices[v.Key])
				field("新名称", n)
				ui.Watch(n.Get, func(t, _ string) { p.Choices[v.Key] = t })
				continue
			}
			if v.Base != "" && !(timeline && narrow()) {
				sub("原值   " + v.Base)
			}
			if strings.HasPrefix(v.Key, "unlink/") {
				u := ui.NewSignal(p.Choices[v.Key] != "")
				ui.Checkbox(u, "确认解除关联")
				ui.Watch(u.Get, func(on, _ bool) {
					if on {
						p.Choices[v.Key] = "local"
					} else {
						delete(p.Choices, v.Key)
					}
				})
				continue
			}
			choice := val(p.Choices[v.Key])
			expanded := ui.NewSignal(false)
			short := timeline && narrow()
			if short {
				left, right := state.Data.Items[historyID], d.Items[historyID]
				if historyLine(left) == historyLine(right) {
					expanded.Set(true)
				}
			}
			for k, label := range []string{"这台设备", map[bool]string{true: "云端", false: "备份"}[p.Cloud]} {
				key := []string{"local", "remote"}[k]
				tap(func() { choice.Set(key); p.Choices[v.Key] = key }).Style(s.Width(s.Fill), s.Radius(16), s.MinHeight(80), s.Padding(15, 19), s.BorderWidth(1), s.Dynamic(func() s.Attr {
					if choice.Get() == key {
						return s.Of(s.Background(color("#edf7f1", "#284438")), s.BorderColor(color("#a1c9b7", "#91d7bc")))
					}
					return s.Of(s.Background(bg()), s.BorderColor(line()))
				})).Children(func() {
					ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(8)).Children(func() {
						text(label, 15, ink()).Style(s.FontWeight(600))
						if short {
							item := []core.Item{state.Data.Items[historyID], d.Items[historyID]}[k]
							text(historyLine(item), 14, ink())
							ui.Show(expanded, func() { historyDetails(item) })
						} else {
							text([]string{v.Local, v.Remote}[k], 14, ink())
						}
					})
					ui.Dynamic(func() {
						symbol(map[bool]string{true: "CircleCheck", false: "Circle"}[choice.Get() == key], 19, green())
					})
				})
			}
			if short {
				row(func() {
					ui.Dynamic(func() {
						label := "展开完整续期记录"
						if expanded.Get() {
							label = "收起完整续期记录"
						}
						soft(label, func() { expanded.Set(!expanded.Peek()) })
					})
				})
				if v.Base != "" {
					ui.Show(expanded, func() { sub("原版本\n" + v.Base) })
				}
			}
		}
		if conflict {
			sub("只会计入所选的记录。确认前可导出副本，稍后再核对。")
			flow(func() { soft("核对差异", summaries); soft("导出本机副本", func() { encrypted(pack(state)) }) })
		}
		ui.Dynamic(func() {
			rev.Get()
			if state.Rev != p.Rev {
				sub("预览已过期，请返回重新读取")
				return
			}
			flow(func() {
				label := map[bool]string{true: "预览并同步", false: "确认合并"}[p.Cloud]
				if conflict {
					label = "预览选择"
				}
				call(label, func() {
					result := m.Merge(p.Base, state.Data, d)
					if m.Pending > 0 {
						notice.Set("请逐项处理全部差异")
						return
					}
					if e := result.Check(); e != nil {
						report(e)
						return
					}
					ask("确认合并", summary(result)+"\n已连接时，合并结果将同步至其他设备。", "确认合并", func() {
						if state.Rev != p.Rev {
							notice.Set("预览已过期")
							return
						}
						if p.Cloud {
							p.Submit(result)
						} else {
							change(result, true, finish)
						}
					})
				})
				link("另存来源", func() { encrypted(p.Source) })
				if !p.Cloud {
					danger("替换本机", func() {
						if len(state.Pending) > 0 || state.Cloud != nil && state.Cloud.Conflict != nil {
							notice.Set("请先处理待传操作和冲突")
							return
						}
						ask("替换本机？", "将保存当前快照并断开同步，不更改云端。保留已有永久删除标记。", "继续", func() {
							ctx.Post(func() {
								ask("再次确认替换", summary(d), "替换本机", func() {
									if state.Rev != p.Rev {
										notice.Set("预览已过期")
										return
									}
									tmp := core.Fresh()
									clear(tmp.Categories)
									maps.Copy(tmp.Tombstones, state.Data.Tombstones)
									result := m.Merge(core.Data{}, tmp, d)
									if m.Pending > 0 {
										notice.Set("存在已彻底删除的内容，请使用合并恢复")
										return
									}
									q := state
									protect(&q)
									q.Data = result
									q.Dataset = p.Source.Dataset
									old := q.Cloud
									q.Cloud = nil
									q.Attempt = nil
									save(q, "", func(e error) {
										if e != nil {
											report(e)
											return
										}
										if old != nil {
											secret(old.Generation, []byte{})
										}
										cred = Credentials{}
										finish()
										showSaved()
									})
								})
							})
						})
					})
				}
			})
		})
	}
}

func historyLine(item core.Item) string {
	active := item.Active()
	if len(active) == 0 {
		return "到期日 " + item.History.Due + " · 无有效续期"
	}
	last := item.History.Events[active[len(active)-1]]
	return "续至 " + item.History.Due + " · " + last.Paid.String()
}
func historyDetails(item core.Item) {
	for _, e := range slices.Backward(item.History.Events) {
		detail := e.Date + " 实付 " + e.Paid.String()
		if e.Undo != nil {
			detail += "（已撤销）"
		}
		text(e.From+" → "+e.To+"\n"+detail, 13, muted())
	}
}
