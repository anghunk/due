//go:build js || android

package main

import (
	"runtime"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func enableListRefresh(scroll ui.Element, position *ui.ScrollState, home bool) {
	refreshing := ui.NewSignal(false)
	start := func() {
		began := time.Now()
		reload(func() {
			// Even a fast local read should give visible feedback.
			ctx.After(max(0, 360*time.Millisecond-time.Since(began)), func() { refreshing.Set(false) })
		})
	}
	if runtime.GOOS == "android" {
		if position != nil {
			scroll.TrackScroll(position)
		}
		// A pull at the top also triggers MyGo's touch scrollbar flash.
		scroll.Scrollbars(false).PullToRefresh(refreshing, start)
		return
	}

	// MyGo does not overscroll on the web. Only claim a downward pull
	// that started at the top, never a scroll back through the list.
	if position == nil {
		position = ui.NewScrollState()
	}
	const threshold = 88
	distance := ui.NewSignal(float32(0))
	ui.Watch(func() bool {
		return !narrow() && distance.Get() == 0 && !refreshing.Get()
	}, func(visible, _ bool) {
		scroll.Scrollbars(visible)
	})
	var finger uint64
	var tracking bool
	scroll.TrackScroll(position).OnTouch(func(t ui.Touch) {
		if t.Phase == ui.TouchBegan {
			tracking = !tracking && !refreshing.Peek() && position.Y() <= 0
			finger = t.ID
			distance.Set(0)
			return
		}
		if !tracking || finger != t.ID {
			return
		}
		dy, dx := t.Y-t.StartY, t.X-t.StartX
		if t.Phase == ui.TouchMoved && position.Y() <= 0 && dy >= -6 && max(dx, -dx) < max(dy, 12) {
			distance.Set(max(0, min(dy, threshold)))
			return
		}
		if t.Phase == ui.TouchEnded && distance.Peek() >= threshold && position.Y() <= 0 {
			refreshing.Set(true)
			start()
		}
		tracking = false
		distance.Set(0)
	})
	ui.Show(func() bool { return refreshing.Get() || distance.Get() > 8 }, func() {
		top := 12
		if home {
			top = dim(88, 72)
		}
		ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Justify(s.Center),
			s.Enter(s.Y(-16), s.Opacity(0)), s.Exit(s.Y(-16), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond}})).Children(func() {
			ui.Row().Style(s.Gap(7), s.Padding(9, 14), s.Align(s.Center), s.Background(wash()), s.Radius(20)).Children(func() {
				ui.Show(refreshing, func() {
					ui.Spinner().Style(s.Width(16), s.Height(16))
					text("正在刷新…", 13, green())
				}, func() {
					symbol("RefreshCw", 16, green()).Style(s.Dynamic(func() s.Attr { return s.Rotate(270 * distance.Get() / threshold) }))
					ui.Text(func() string {
						if distance.Get() >= threshold {
							return "松开刷新"
						}
						return "下拉刷新"
					}).Style(s.FontSize(13), s.TextColor(green()))
				})
			})
		})
	})
}
