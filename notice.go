//go:build js || android

package main

import (
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// One toast ID lets a result replace its progress message and reset the timer.
const noticeID = "due-notice"

type noticeCenter struct {
	message *ui.Signal[string]
}

var notice = noticeCenter{message: ui.NewSignal("")}

func (n noticeCenter) Set(message string) {
	n.show(message, "info", 6*time.Second)
}

func (n noticeCenter) progress(message string) {
	n.show(message, "progress", -1)
}

func showSaved() { showSuccess("已保存在本机") }

func showSuccess(message string) {
	timeout := 2300 * time.Millisecond
	if utf8.RuneCountInString(message) > 12 {
		timeout = 4 * time.Second
	}
	notice.show(message, "success", timeout)
}

func (n noticeCenter) show(message, kind string, timeout time.Duration) {
	n.message.Set(message)
	if message == "" {
		ctx.CloseToast(noticeID)
		return
	}
	// Loading failures belong next to the retry button until the library opens.
	if rev.Peek() == 0 {
		return
	}
	ctx.AddToast(ui.Toast{
		ID: noticeID, Title: message, Type: kind, Timeout: timeout,
		OnClose: func() { n.message.Set("") },
	})
}

func noticeViewport() {
	ui.ToastViewportBase(func(v ui.Element) {
		v.PassThrough(true).Style(s.AlignSelf(s.Center), s.Align(s.Center), s.Dynamic(func() s.Attr {
			safe := ctx.SafeArea().Get()
			width := ctx.Size().Get().Width - 2*max(safe.Left, safe.Right) - 32
			top := dim(20, 12)
			if currentPage() == "" {
				top = dim(88, 72)
			}
			// The exiting toast no longer contributes to layout. Keep its parent
			// centered at the same width until the final frame.
			return s.Of(s.MarginTop(safe.Top+float32(top)), s.Width(max(0, min(width, 460))))
		}))
	}, func(t ui.ToastParts) {
		t.Root.Style(s.MaxWidth(s.Fill),
			s.Enter(s.Y(-64), s.Scale(.96), s.Opacity(0)),
			s.Exit(s.Y(-46), s.Opacity(0)),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.CubicBezier(.2, .85, .28, 1.08)},
				ExitDuration: 190 * time.Millisecond, ExitEase: ui.EaseIn,
			}))
		t.CloseButton().Label(t.Title+"，点按关闭").Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.MaxWidth(s.Fill),
			s.Padding(10, 19, 10, 12), s.Gap(10), s.MinHeight(44), s.Radius(23),
			s.Background(color("#F2FCF7", "#305249")), s.BorderWidth(1), s.BorderColor(color("#CDE8DC", "#496D61")),
			s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(16, 65, 49, .12)}),
			s.Cursor(s.CursorPointer), s.Pressed(s.Opacity(.86)),
		).Children(func() {
			mint := color("#168565", "#9AEBC8")
			switch t.Type {
			case "success":
				symbol("CircleCheck", 22, mint).Style(s.NoShrink(true))
			case "progress":
				spin := ui.Keyframes([]ui.Keyframe{
					{Value: 0}, {At: 900 * time.Millisecond, Value: 360, Ease: ui.Linear},
				}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
				symbol("RefreshCw", 20, mint).Style(s.NoShrink(true), ui.LivePose(ui.AnimatedPose{Rotate: spin}))
			default:
				symbol("Info", 21, color("#A56516", "#FFCE89")).Style(s.NoShrink(true))
			}
			text(t.Title, 14, color("#235B49", "#EFFBF5")).Style(s.FontWeight(500))
		})
	})
}
