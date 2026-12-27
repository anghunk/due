//go:build js || android

package main

import (
	"due/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

func dim(web, mobile int) int {
	if narrow() {
		return mobile
	}
	return web
}
func symbol(k string, n int, c s.Color) {
	ui.Icon(symbols[k]).Style(s.Width(n), s.Height(n), s.TextColor(c))
}
// Wide layouts have no bottom tabs, so provide a way back to home.
func tabHeading(name string, action func()) {
	ui.DynamicOn(narrow, func(small bool) { heading(name, !small, action) })
}
func heading(name string, secondary bool, action func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(dim(14, 9)), s.MinHeight(38), s.MarginTop(4), s.MarginBottom(dim(9, 1))).Children(func() {
		if secondary {
			tap(back).Style(s.Padding(0), s.MinHeight(36), touchPad(6, 14)).Label("返回").Children(func() { symbol("ArrowLeft", 19, ink()) })
		}
		size := dim(24, 20)
		if !secondary {
			size = dim(32, 27)
		}
		text(name, size, ink()).Style(s.FontWeight(650), s.Grow(1))
		if action != nil {
			action()
		}
	})
}
func soft(label string, fn func()) {
	tap(fn).Style(s.Padding(0), s.MinHeight(34), touchPad(7, 11)).Children(func() { text(label, dim(14, 13), green()).Style(s.FontWeight(550)) })
}
func call(label string, fn func()) {
	b := tap(fn).Style(s.Background(green()), s.MinHeight(48), s.MinWidth(170), s.Padding(13, 24), s.MarginTop(6), s.Dynamic(func() s.Attr {
		if narrow() {
			return s.Width(s.Fill)
		}
		return s.AlignSelf(s.Start)
	}))
	b.Children(func() { text(label, 15, bg()).Style(s.FontWeight(600)) })
}
func menuItem(k, label, detail string, fn func()) { menuLine(k, label, detail, 52, fn) }
func menuLine(k, label, detail string, height int, fn func()) {
	bar(fn).Style(s.MinHeight(dim(height, 52)), s.Padding(11, 0)).Children(func() {
		listArt(k)
		text(label, dim(16, 15), ink()).Style(s.Grow(1), s.FontWeight(550))
		if detail != "" {
			text(detail, dim(14, 13), muted()).Style(s.MaxWidth(s.Percent(55)))
		}
		symbol("ChevronRight", 16, color("#90a49b", "#b7cdc2"))
	})
}
func stack(fn func()) { ui.Column().Style(s.Width(s.Fill)).Children(fn) }
func card(fn func()) {
	ui.Column().Style(s.Width(s.Fill), s.Background(color("#ffffff", "#1c1d21")), s.Radius(22), s.Padding(0, float32(dim(20, 14))), s.Overflow(s.Clip)).Children(fn)
}
func noteCard(t, desc string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.MinHeight(dim(106, 80)), s.Justify(s.Center), s.Background(wash()), s.Padding(dim(22, 14), float32(dim(24, 17))), s.Radius(21)).Children(func() {
		text(t, 20, green()).Style(s.FontWeight(650))
		text(desc, dim(14, 13), green())
	})
}
func dateCN(v string) string {
	if d, e := time.Parse(time.DateOnly, v); e == nil {
		return d.Format("2006 年 1 月 2 日")
	}
	return v
}
func localTime(v string) string {
	if d, e := time.Parse(time.RFC3339, v); e == nil {
		d = d.Local()
		if d.Format(time.DateOnly) == day {
			return d.Format("今天 15:04")
		}
		return d.Format("2006-01-02 15:04")
	}
	return v
}

var morning = ui.LinearGradient{From: s.Hex("#e8f5ed"), To: s.Hex("#d4eeea"), Angle: 110}
var dusk = ui.LinearGradient{From: s.Hex("#1c4237"), To: s.Hex("#315449"), Angle: 110}

func landscapeWithIcon(label core.Label, t, desc string, fn func()) {
	landscapeCard(label.Name, t, desc, true, fn, &label)
}
func landscape(k, t, desc string, compact bool, fn func()) {
	landscapeCard(k, t, desc, compact, fn, nil)
}
func landscapeCard(k, t, desc string, compact bool, fn func(), label *core.Label) {
	el := ui.Column()
	if fn != nil {
		el = el.Focusable().OnClick(fn).Style(s.Cursor(s.CursorPointer))
	}
	grad := morning
	opacity := float32(1)
	if ctx.Theme().Dark {
		grad = dusk
		opacity = .68
	}
	w, h, height := dim(57, 77), dim(100, 50), dim(178, 166)
	if compact {
		w, h, height = dim(48, 65), dim(80, 46), dim(147, 132)
	}
	py, px, gap := dim(31, 24), dim(36, 18), dim(15, 13)
	if compact {
		py, px, gap = dim(23, 18), dim(28, 18), 10
	}
	// Keep the illustration pinned to the bottom when a long title grows the card.
	bottom := 12
	if narrow() {
		bottom = 56
		if compact {
			bottom = 43
		}
	}
	el.Style(s.Width(s.Fill), s.MinHeight(height), s.Overflow(s.Clip), s.Radius(24), ui.GradientFill(grad)).Children(func() {
		ui.Image(icons[8]).Fit(ui.FillBox).Style(s.Position(s.Absolute), s.Right(0), s.Bottom(0), s.Width(s.Percent(float32(w))), s.Height(float32(height*h)/100), s.Opacity(opacity))
		ui.Column().Style(s.Width(s.Fill), s.Padding(py, float32(px), float32(bottom)), s.Gap(gap), s.Align(s.Start)).Children(func() {
			tint := color("#467663", "#cde5d6")
			if label == nil {
				text(k, 13, tint)
			} else {
				row(func() { badgeSize(*label, 34); text(k, 13, tint).Style(s.Grow(1)) })
			}
			text(t, dim(30, 21), color("#205544", "#e6f3ea")).Style(s.FontWeight(650), s.MaxWidth(s.Percent(float32(dim(75, 100))))).Selectable()
			if desc != "" {
				text(desc, dim(14, 12), tint).Style(s.MaxWidth(s.Percent(float32(dim(65, 80)))))
			}
		})
	})
}
