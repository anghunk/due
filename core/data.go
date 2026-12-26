package core

import (
	"encoding/json"
	"errors"
	"golang.org/x/text/unicode/norm"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type Money struct {
	Currency string `json:"currency"`
	Minor    string `json:"minor"`
}
type Label struct {
	Name  string `json:"name"`
	Icon  int    `json:"iconKey"`
	Color int    `json:"colorKey"`
}
type Event struct {
	ID   string  `json:"id"`
	Seq  int     `json:"seq"`
	From string  `json:"fromOn"`
	To   string  `json:"toOn"`
	Date string  `json:"renewedOn"`
	Paid *Money  `json:"paid"`
	Undo *string `json:"undoId"`
}
type Timeline struct {
	Due    string  `json:"dueOn"`
	Events []Event `json:"renewals"`
}

// Icon indices are persisted in backups. Append new entries without renumbering.
var IconNames = [...]string{
	"视频", "汽车", "服务器", "咖啡", "健身", "证件", "文件夹", "音乐", "云盘", "游戏",
	"阅读", "耳机", "相机", "电影", "手机", "电脑", "网络", "邮箱", "域名", "安全",
	"银行卡", "钱包", "账单", "保险", "礼物", "购物", "会员", "优惠券", "工作", "合同",
	"住宅", "水费", "电费", "医疗", "宠物", "飞机", "火车", "旅行", "生日", "收藏",
}
var IconColors = [...]string{"紫", "蓝", "绿", "棕", "粉", "松"}

type ItemIcon struct {
	Icon  int `json:"iconKey"`
	Color int `json:"colorKey"`
}
type Item struct {
	Icon     *ItemIcon       `json:"icon,omitempty"`
	Name     string          `json:"name"`
	Category *string         `json:"categoryId"`
	Tags     map[string]bool `json:"tags"`
	Note     string          `json:"note"`
	Ref      *Money          `json:"reference"`
	History  Timeline        `json:"history"`
	Deleted  *string         `json:"deletedOn"`
	Stamp    *string         `json:"deletedAt"`
}
type Data struct {
	Items      map[string]Item   `json:"items"`
	Categories map[string]Label  `json:"categories"`
	Tags       map[string]Label  `json:"tags"`
	Tombstones map[string]string `json:"tombstones"`
}
type Package struct {
	Schema  int    `json:"schemaVersion"`
	Dataset string `json:"datasetId"`
	Export  string `json:"exportedAt"`
	Version int    `json:"version"`
	ID      string `json:"versionId"`
	Parent  string `json:"parentId"`
	Data    Data   `json:"data"`
}

var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var integer = regexp.MustCompile("^(0|[1-9][0-9]*)$")
var Precision = map[string]int{"CNY": 2, "USD": 2, "GBP": 2, "EUR": 2, "HKD": 2, "JPY": 0}

func key(s string) string {
	return strings.Map(func(c rune) rune {
		if c >= 'A' && c <= 'Z' {
			return c + 32
		}
		return c
	}, norm.NFC.String(strings.TrimSpace(s)))
}
func validName(s string, n int) bool {
	return s != "" && s == strings.TrimSpace(s) && !strings.ContainsAny(s, "\r\n\u2028\u2029") && utf8.RuneCountInString(s) <= n
}
func date(s string) bool { t, e := time.Parse(time.DateOnly, s); return e == nil && t.Year() > 0 }
func stamp(s string) bool {
	_, e := time.Parse(time.RFC3339, s)
	return e == nil && strings.HasSuffix(s, "Z")
}
func valid(m *Money) bool {
	if m == nil {
		return true
	}
	p, ok := Precision[m.Currency]
	return ok && len(m.Minor) <= 12+p && integer.MatchString(m.Minor)
}
func (p Package) Check() error {
	if p.Schema != 1 || !uuid.MatchString(p.Dataset) || !stamp(p.Export) || p.Version < 0 || p.Version > 2147483647 || !uuid.MatchString(p.ID) || (p.Version > 1 && !uuid.MatchString(p.Parent)) || (p.Version <= 1 && p.Parent != "") {
		return errors.New("备份版本或标识异常，请检查文件或升级")
	}
	return p.Data.Check()
}
func (d Data) Check() error {
	if d.Items == nil || d.Categories == nil || d.Tags == nil || d.Tombstones == nil {
		return errors.New("数据不完整")
	}
	ids := map[string]bool{}
	take := func(id string) bool {
		if ids[id] || !uuid.MatchString(id) {
			return false
		}
		ids[id] = true
		return true
	}
	for k, v := range d.Tombstones {
		kind, id, _ := strings.Cut(k, "/")
		if !slices.Contains([]string{"items", "categories", "tags"}, kind) || !take(id) || !uuid.MatchString(v) {
			return errors.New("删除标记异常")
		}
	}
	for i, group := range []map[string]Label{d.Categories, d.Tags} {
		names := map[string]bool{}
		for id, l := range group {
			k := key(l.Name)
			if !take(id) || !validName(l.Name, 20) || names[k] || i == 0 && k == "未分类" || l.Icon < 0 || l.Icon > 6 || l.Color < 0 || l.Color > 5 || i == 1 && (l.Icon != 0 || l.Color != 0) {
				return errors.New("分类或标签重复、名称无效或图标不支持")
			}
			names[k] = true
		}
	}
	for id, x := range d.Items {
		if !take(id) || !validName(x.Name, 80) || utf8.RuneCountInString(x.Note) > 2000 || !date(x.History.Due) || !valid(x.Ref) || x.Tags == nil || x.History.Events == nil {
			return errors.New("请检查事项名称、日期、金额和备注")
		}
		if i := x.Icon; i != nil && (i.Icon < 0 || i.Icon >= len(IconNames) || i.Color < 0 || i.Color >= len(IconColors)) {
			return errors.New("事项图标或颜色不支持")
		}
		if x.Category != nil && d.Categories[*x.Category].Name == "" {
			return errors.New("分类不存在")
		}
		for t, v := range x.Tags {
			if !v || d.Tags[t].Name == "" {
				return errors.New("标签不存在")
			}
		}
		if (x.Deleted == nil) != (x.Stamp == nil) || x.Deleted != nil && (!date(*x.Deleted) || !stamp(*x.Stamp)) {
			return errors.New("删除日期异常")
		}
		last, when := "", ""
		for i, r := range x.History.Events {
			if !take(r.ID) || r.Seq != i+1 || !valid(r.Paid) || !date(r.From) || !date(r.To) || !date(r.Date) || r.To <= r.From || r.To < r.Date {
				return errors.New("新到期日须晚于原到期日且不早于续期日，请核对金额与日期")
			}
			if r.Undo != nil {
				if !take(*r.Undo) {
					return errors.New("撤销记录异常")
				}
				continue
			}
			if last != "" && r.From != last || when > r.Date {
				return errors.New("相邻续期日期顺序有误")
			}
			last, when = r.To, r.Date
		}
		if last != "" && last != x.History.Due {
			return errors.New("最后一次续期与到期日不一致")
		}
	}
	return nil
}

type Filter struct {
	Q, Category, Start, End, State, Sort string
	Tags                                 []string
	Trash                                bool
}
type Total struct {
	Minor string `json:"minor"`
	Count int    `json:"count"`
}

type Result struct {
	List   []string
	Days   map[string]int
	Totals map[string]Total
}

func (d Data) View(today, month string, f Filter) Result {
	list := []string{}
	days := map[string]int{}
	totals := map[string]Total{}
	now, _ := time.Parse(time.DateOnly, today)
	q := key(f.Q)
loop:
	for id, x := range d.Items {
		if (x.Deleted != nil) != f.Trash {
			continue
		}
		due := x.History.Due
		t, _ := time.Parse(time.DateOnly, due)
		delta := int((t.Unix() - now.Unix()) / 86400)
		days[id] = delta
		if !f.Trash {
			for _, r := range x.History.Events {
				if r.Undo == nil && r.Paid != nil && strings.HasPrefix(r.Date, month) {
					c := r.Paid.Currency
					v := totals[c]
					a := new(big.Int)
					a.SetString(v.Minor, 10)
					b, _ := new(big.Int).SetString(r.Paid.Minor, 10)
					totals[c] = Total{a.Add(a, b).String(), v.Count + 1}
				}
			}
		}
		c := "-"
		hay := []string{x.Name}
		if !f.Trash {
			hay = append(hay, x.Note)
			if x.Category != nil {
				c = *x.Category
				hay = append(hay, d.Categories[c].Name)
			} else {
				hay = append(hay, "未分类")
			}
			for t := range x.Tags {
				hay = append(hay, d.Tags[t].Name)
			}
		}
		if f.Category != "" && f.Category != c || due < f.Start || f.End != "" && due > f.End || f.State == "past" && delta >= 0 || f.State == "soon" && (delta < 0 || delta > 30) || f.State == "later" && delta <= 30 {
			continue
		}
		for _, tag := range f.Tags {
			if !x.Tags[tag] {
				continue loop
			}
		}
		if q != "" && !slices.ContainsFunc(hay, func(s string) bool { return strings.Contains(key(s), q) }) {
			continue
		}
		list = append(list, id)
	}
	slices.SortFunc(list, func(a, b string) int {
		x, y := d.Items[a], d.Items[b]
		if f.Trash && *x.Stamp != *y.Stamp {
			return strings.Compare(*y.Stamp, *x.Stamp)
		}
		if f.Sort != "name" && x.History.Due != y.History.Due {
			n := strings.Compare(x.History.Due, y.History.Due)
			if f.Sort == "desc" {
				return -n
			}
			return n
		}
		if n := strings.Compare(key(x.Name), key(y.Name)); n != 0 {
			return n
		}
		return strings.Compare(a, b)
	})
	return Result{list, days, totals}
}
func Strict(raw string, out any) error {
	if !utf8.ValidString(raw) || !json.Valid([]byte(raw)) {
		return errors.New("文件损坏")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(out) != nil {
		return errors.New("结构不支持，请检查文件或升级")
	}
	return nil
}
