//go:build js || android

package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var sheetOpen = ui.NewSignal(false)
var sheetContent func()

func openSheet(content func()) {
	ctx.Blur()
	sheetContent = content
	sheetOpen.Set(true)
}

func closeSheet() { sheetOpen.Set(false) }

func sheetLayer() {
	ui.DialogBase(sheetOpen, func(back, panel ui.Element) {
		back.Style(s.Background(s.RGBA(8, 12, 18, .42)), s.Justify(s.End), s.Align(s.Center))
		// DialogBase fades the backdrop along with the panel. Move by the
		// panel's own height so short confirmations and tall lists both dock.
		panel.Style(s.Width(s.Fill), s.MaxWidth(480), s.Radius(26, 26, 0, 0), s.Gap(10),
			s.Dynamic(func() s.Attr {
				safe := ctx.SafeArea().Get()
				return s.Of(s.Background(color(lightBackground, "#131518")),
					s.Padding(10, 16+safe.Right, 18+safe.Bottom, 16+safe.Left))
			}),
			s.Enter(s.TranslatePercent(0, 100), s.Opacity(0)),
			s.Exit(s.TranslatePercent(0, 100), s.Opacity(0)),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: 270 * time.Millisecond, Ease: ui.CubicBezier(.2, .8, .2, 1)},
				ExitDuration: 200 * time.Millisecond, ExitEase: ui.EaseIn,
				Pose: true, Opacity: true,
			}))
		ui.Box().Style(s.AlignSelf(s.Center), s.Width(36), s.Height(4), s.Radius(2), s.Background(color("#c9cdd3", "#50545c")))
		content := sheetContent
		sheetContent = nil
		content()
	})
}

const sheetHeaderHeight = 54 // includes the gap below the header

func sheetScrollHeight(reserve float32) float32 {
	safe := ctx.SafeArea().Get()
	h := ctx.Size().Get().Height - safe.Top - safe.Bottom
	// Allow room for the handle, padding and a visible strip of backdrop.
	return max(0, h-42-min(64, h*.09)-reserve)
}

// Keep controls outside the scroller reachable above the system keyboard.
func sheetScroll(reserve float32, fn func()) {
	scroll := ui.ScrollView().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr {
		return s.MaxHeight(sheetScrollHeight(reserve))
	}))
	ui.Watch(narrow, func(small, _ bool) { scroll.Scrollbars(!small) })
	scroll.Children(fn)
}

func sheetBody(reserve float32, fn func()) {
	sheetScroll(sheetHeaderHeight+reserve, fn)
}

func openFormSheet(content func()) {
	openSheet(func() {
		sheetScroll(0, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(4)).Children(content)
		})
	})
}

func sheetHeader(label, action string, accept func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		tap(closeSheet).Style(s.Width(56), s.MinHeight(44), s.Padding(0)).Children(func() { text("取消", 16, muted()) })
		spacer()
		text(label, 18, ink()).Style(s.FontWeight(650))
		spacer()
		if accept == nil {
			ui.Box().Style(s.Width(56))
			return
		}
		tap(accept).Style(s.Width(56), s.MinHeight(44), s.Padding(0)).Children(func() { text(action, 16, green()).Style(s.FontWeight(650)) })
	})
}

func ask(t, msg, yes string, fn func()) {
	confirmSheet(t, yes, false, func() { text(msg, 15, muted()).Selectable() }, fn)
}

func askDestructive(t, msg, yes string, fn func()) {
	confirmSheet(t, yes, true, func() { text(msg, 15, muted()).Selectable() }, fn)
}

func confirmSheet(t, yes string, destructive bool, body, fn func()) {
	openSheet(func() {
		sheetScroll(58, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(6, 4, 10)).Children(func() {
				title(t)
				body()
			})
		})
		sheetActions(yes, destructive, func() {
			closeSheet()
			fn()
		})
	})
}

func sheetActions(yes string, destructive bool, fn func()) {
	row(func() {
		button := s.Of(s.Width(0), s.Grow(1), s.MinHeight(48), s.Padding(8, 6), s.HitSlop(0))
		tap(closeSheet).Style(button, s.Background(color("#e6e8ec", "#2b2e34"))).Children(func() {
			text("取消", 16, ink()).Style(s.FontWeight(550))
		})
		fill, label := green(), bg()
		if destructive {
			fill, label = color("#b73d34", "#ffafa3"), color("#ffffff", "#42140f")
		}
		tap(fn).Style(button, s.Background(fill)).Children(func() {
			text(yes, 16, label).Style(s.FontWeight(600))
		})
	})
}
