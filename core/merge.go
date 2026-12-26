package core

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

type Difference struct{ Key, Title, Base, Local, Remote string }
type Merger struct {
	replacements map[string]string
	Choices      map[string]string
	Diff         []Difference
	Pending      int
}

func equal(a, b any) bool { return reflect.DeepEqual(a, b) }
func describe(v any) string {
	switch x := v.(type) {
	case Item:
		if x.Name == "" {
			return "无记录或已彻底删除"
		}
		s := x.Name + " · " + describe(x.History) + " " + x.Note
		if x.Icon != nil {
			s += " · " + describe(x.Icon)
		}
		if x.Deleted != nil {
			s += " · 移入回收站 " + *x.Deleted
		}
		return s
	case *ItemIcon:
		if x == nil {
			return "跟随分类"
		}
		return IconNames[x.Icon] + " · " + IconColors[x.Color] + "色"
	case Timeline:
		var b strings.Builder
		b.WriteString(x.Due)
		for _, e := range x.Events {
			fmt.Fprintf(&b, "\n%s  %s → %s  实付 %s", e.Date, e.From, e.To, e.Paid.String())
			if e.Undo != nil {
				b.WriteString("（已撤销）")
			}
		}
		return b.String()
	case *Money:
		return x.String()
	case *string:
		if x == nil {
			return "未分类"
		}
		return *x
	case Label:
		if x.Name == "" {
			return "已移除"
		}
		return fmt.Sprintf("%s · 图标 %d 配色 %d", x.Name, x.Icon+1, x.Color+1)
	}
	return fmt.Sprint(v)
}
func (m *Merger) choose(k, title string, b, l, r any) bool {
	m.Diff = append(m.Diff, Difference{k, title, describe(b), describe(l), describe(r)})
	if m.Choices[k] == "" {
		m.Pending++
	}
	return m.Choices[k] == "remote"
}
func field[T any](m *Merger, k, title string, b, l, r T, base bool) T {
	if equal(l, r) || base && equal(b, r) {
		return l
	}
	if base && equal(l, b) || m.choose(k, title, b, l, r) {
		return r
	}
	return l
}
func union[T any](a, b map[string]T) []string {
	k := maps.Clone(a)
	maps.Copy(k, b)
	return slices.Sorted(maps.Keys(k))
}
func (m *Merger) newID(k string) string {
	if m.replacements == nil {
		m.replacements = map[string]string{}
	}
	if m.replacements[k] == "" {
		m.replacements[k] = ID()
	}
	return m.replacements[k]
}
func (m *Merger) remap(x Item) Item {
	x = Clone(x)
	x.Deleted = nil
	x.Stamp = nil
	for i := range x.History.Events {
		e := &x.History.Events[i]
		e.ID = m.newID(e.ID)
		if e.Undo != nil {
			u := m.newID(*e.Undo)
			e.Undo = &u
		}
	}
	return x
}

// Merge never interprets absence in a backup as a deletion.
func (m *Merger) Merge(b, l, r Data) Data {
	m.Pending = 0
	m.Diff = nil
	out := Clone(l)
	for k, id := range r.Tombstones {
		if out.Tombstones[k] == "" {
			out.Tombstones[k] = id
		}
	}
	labels := func(kind string, base, left, right, dst map[string]Label) {
		for _, id := range union(left, right) {
			k := kind + "/" + id
			a, ok := base[id]
			x, lok := left[id]
			y, rok := right[id]
			if out.Tombstones[k] != "" {
				delete(dst, id)
				if lok && x != a || rok && y != a {
					use := m.choose(k, "已删除的分类或标签 · 保留将创建新标识", a, x, y)
					if use && rok {
						dst[m.newID(id)] = y
					} else if !use && lok {
						dst[m.newID(id)] = x
					}
				}
				continue
			}
			if !lok {
				dst[id] = y
				continue
			}
			if !rok {
				continue
			}
			dst[id] = Label{field(m, k+"/name", x.Name+" · 名称", a.Name, x.Name, y.Name, ok), field(m, k+"/icon", x.Name+" · 图标", a.Icon, x.Icon, y.Icon, ok), field(m, k+"/color", x.Name+" · 配色", a.Color, x.Color, y.Color, ok)}
		}
		names := map[string]bool{}
		for _, id := range slices.Sorted(maps.Keys(dst)) {
			v := dst[id]
			if names[key(v.Name)] {
				k := kind + "/rename/" + id
				m.Diff = append(m.Diff, Difference{k, "同名冲突 · 请为其中一项改名", "", v.Name, v.Name})
				if n := strings.TrimSpace(m.Choices[k]); n != "" {
					v.Name = n
					dst[id] = v
				} else {
					m.Pending++
				}
			}
			names[key(v.Name)] = true
		}
	}
	labels("categories", b.Categories, l.Categories, r.Categories, out.Categories)
	labels("tags", b.Tags, l.Tags, r.Tags, out.Tags)
	for _, id := range union(l.Items, r.Items) {
		k := "items/" + id
		a, ok := b.Items[id]
		x, lok := l.Items[id]
		y, rok := r.Items[id]
		if out.Tombstones[k] != "" {
			delete(out.Items, id)
			if lok && !equal(x, a) || rok && !equal(y, a) {
				use := m.choose(k, "彻底删除 · 保留内容将作为新事项恢复", a, x, y)
				if use && rok {
					out.Items[m.newID(id)] = m.remap(y)
				} else if !use && lok {
					out.Items[m.newID(id)] = m.remap(x)
				}
			}
			continue
		}
		switch {
		case !lok || rok && equal(x, a):
			out.Items[id] = Clone(y)
		case !rok || equal(y, a) || equal(x, y):
			continue
		case !equal(x.Deleted, y.Deleted) || !equal(x.Deleted, a.Deleted) || !equal(x.Stamp, y.Stamp):
			out.Items[id] = Clone(field(m, k, x.Name+" · 删除或恢复", a, x, y, ok))
		default:
			z := Clone(x)
			z.Name = field(m, k+"/name", x.Name+" · 名称", a.Name, x.Name, y.Name, ok)
			z.Note = field(m, k+"/note", x.Name+" · 备注", a.Note, x.Note, y.Note, ok)
			z.Icon = field(m, k+"/icon", x.Name+" · 事项图标", a.Icon, x.Icon, y.Icon, ok)
			z.Category = field(m, k+"/category", x.Name+" · 分类", a.Category, x.Category, y.Category, ok)
			z.Ref = field(m, k+"/ref", x.Name+" · 参考金额", a.Ref, x.Ref, y.Ref, ok)
			z.History = field(m, k+"/history", x.Name+" · 到期日与全部续期", a.History, x.History, y.History, ok)
			for _, t := range union(x.Tags, y.Tags) {
				if field(m, k+"/tag/"+t, x.Name+" · 标签", a.Tags[t], x.Tags[t], y.Tags[t], ok) {
					z.Tags[t] = true
				} else {
					delete(z.Tags, t)
				}
			}
			out.Items[id] = z
		}
	}
	for _, id := range slices.Sorted(maps.Keys(out.Items)) {
		x := out.Items[id]
		if x.Category != nil && out.Categories[m.replacements[*x.Category]].Name != "" {
			cid := m.replacements[*x.Category]
			x.Category = &cid
			out.Items[id] = x
		}
		for tag := range x.Tags {
			if tid := m.replacements[tag]; tid != "" && out.Tags[tid].Name != "" {
				delete(x.Tags, tag)
				x.Tags[tid] = true
			}
		}
		if x.Category != nil && out.Categories[*x.Category].Name == "" || slices.ContainsFunc(slices.Collect(maps.Keys(x.Tags)), func(k string) bool { return out.Tags[k].Name == "" }) {
			k := "unlink/" + id
			m.Diff = append(m.Diff, Difference{k, x.Name + " 的分类或标签已移除", "", "解除关联", "解除关联"})
			if m.Choices[k] == "" {
				m.Pending++
			}
		}
	}
	out.Unlink()
	return out
}
