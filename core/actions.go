package core

import (
	"crypto/rand"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

func ID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func JSON(v any) string     { b, _ := json.Marshal(v); return string(b) }
func Clone[T any](v T) T    { var x T; json.Unmarshal([]byte(JSON(v)), &x); return x }
func Same(a, b string) bool { return key(a) == key(b) }
func Fresh() Data {
	d := Data{map[string]Item{}, map[string]Label{}, map[string]Label{}, map[string]string{}}
	for i, n := range []string{"会员订阅", "保险合同", "数字资产", "家电保修", "个人证件"} {
		d.Categories[fmt.Sprintf("0abb5400-a120-41bf-b3de-e3951522280%d", i)] = Label{n, []int{0, 1, 2, 3, 5}[i], i}
	}
	return d
}
func ParseMoney(s, c string) (*Money, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	p, ok := Precision[c]
	a, b, point := strings.Cut(s, ".")
	if !ok || a == "" || len(a) > 12 || len(b) > p || point && b == "" || strings.Trim(a+b, "0123456789") != "" {
		return nil, errors.New("金额须非负，整数至多 12 位，小数位需符合币种")
	}
	n := strings.TrimLeft(a+b+strings.Repeat("0", p-len(b)), "0")
	if n == "" {
		n = "0"
	}
	return &Money{c, n}, nil
}
func (m *Money) Number() string {
	if m == nil {
		return ""
	}
	n := m.Minor
	p := Precision[m.Currency]
	if p == 0 {
		return n
	}
	for len(n) <= p {
		n = "0" + n
	}
	return n[:len(n)-p] + "." + n[len(n)-p:]
}
func (m *Money) String() string {
	if m == nil {
		return "未记录"
	}
	return m.Currency + " " + m.Number()
}
func (x Item) Active() []int {
	var a []int
	for i, e := range x.History.Events {
		if e.Undo == nil {
			a = append(a, i)
		}
	}
	return a
}
func (x *Item) Renew(i int, r Event, today string) error {
	a := x.Active()
	h := &x.History
	if r.Date > today || !date(r.Date) {
		return errors.New("续期日须有效且不晚于今天")
	}
	if i < 0 {
		r.ID = ID()
		r.Seq = len(h.Events) + 1
		r.From = h.Due
		h.Events = append(h.Events, r)
		h.Due = r.To
		return nil
	}
	k := slices.Index(a, i)
	if k < 0 {
		return errors.New("记录已撤销")
	}
	old := h.Events[i]
	r.ID = old.ID
	r.Seq = old.Seq
	if k > 0 {
		r.From = old.From
	}
	h.Events[i] = r
	if k+1 < len(a) {
		h.Events[a[k+1]].From = r.To
	} else {
		h.Due = r.To
	}
	return nil
}
func (x *Item) Undo() {
	a := x.Active()
	if len(a) == 0 {
		return
	}
	e := &x.History.Events[a[len(a)-1]]
	u := ID()
	e.Undo = &u
	x.History.Due = e.From
}
func (d Data) Remove(kind, id string) {
	d.Tombstones[kind+"/"+id] = ID()
	switch kind {
	case "items":
		delete(d.Items, id)
	case "categories":
		delete(d.Categories, id)
	case "tags":
		delete(d.Tags, id)
	}
	d.Unlink()
}
func (d Data) Unlink() {
	for id, x := range d.Items {
		if x.Category != nil && d.Categories[*x.Category].Name == "" {
			x.Category = nil
			d.Items[id] = x
		}
		for k := range x.Tags {
			if d.Tags[k].Name == "" {
				delete(x.Tags, k)
			}
		}
	}
}
func Shift(day string, n int) string {
	t, _ := time.Parse(time.DateOnly, day)
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}
func Left(n int) string {
	switch {
	case n < 0:
		return fmt.Sprintf("已过期 %d 天", -n)
	case n == 0:
		return "今天到期"
	case n == 1:
		return "明天到期"
	}
	return fmt.Sprintf("还有 %d 天", n)
}
func (d Data) Category(x Item) string {
	if x.Category == nil {
		return "未分类"
	}
	return d.Categories[*x.Category].Name
}
func (d Data) CSV(today string, events bool) string {
	var b strings.Builder
	b.WriteRune('\uFEFF')
	w := csv.NewWriter(&b)
	row := func(s ...string) {
		for i, t := range s {
			u := strings.TrimSpace(t)
			if u != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(u)[0]) || strings.HasPrefix(t, "\t") || strings.HasPrefix(t, "\r") {
				s[i] = "'" + t
			}
		}
		w.Write(s)
	}
	if events {
		row("事项ID", "名称", "原到期日", "新到期日", "续期日", "实付", "币种")
	} else {
		row("事项ID", "名称", "到期日", "状态", "分类", "标签", "参考金额", "币种", "备注")
	}
	v := d.View(today, "", Filter{})
	currency := func(m *Money) string {
		if m == nil {
			return ""
		}
		return m.Currency
	}
	for _, id := range v.List {
		x := d.Items[id]
		if events {
			for _, r := range x.History.Events {
				if r.Undo == nil {
					row(id, x.Name, r.From, r.To, r.Date, r.Paid.Number(), currency(r.Paid))
				}
			}
			continue
		}
		var tags []string
		for k := range x.Tags {
			tags = append(tags, d.Tags[k].Name)
		}
		slices.Sort(tags)
		status := "即将到期"
		if v.Days[id] < 0 {
			status = "已过期"
		} else if v.Days[id] > 30 {
			status = "有效中"
		}
		row(id, x.Name, x.History.Due, status, d.Category(x), strings.Join(tags, "、"), x.Ref.Number(), currency(x.Ref), x.Note)
	}
	w.Flush()
	return b.String()
}
