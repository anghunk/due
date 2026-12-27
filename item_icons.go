//go:build js || android

package main

import (
	"due/core"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The first seven keys reuse the original category artwork. The other glyphs
// share a 24-unit canvas, rounded strokes and a two-tone tile.
var itemPaths = [len(core.IconNames)]string{
	7: "M10 17V6L20 4V15M10 8L20 6M10 17a3.5 2.6 0 1 1-7 0 3.5 2.6 0 1 1 7 0M20 15a3.5 2.6 0 1 1-7 0 3.5 2.6 0 1 1 7 0",
	"M7 18a5 5 0 0 1-1-9.9A6.5 6.5 0 0 1 18.5 10 4.1 4.1 0 0 1 18 18ZM9 13l3-3 3 3M12 10v8",
	"M8 6h8q4 0 5 6l1 5q0 4-4 1l-3-3H9l-3 3q-4 3-4-1l1-5q1-6 5-6ZM6 11h4M8 9v4M15 12h.2M18 10h.2",
	10: "M12 7Q8 4 3 5v13q5-1 9 2 4-3 9-2V5q-5-1-9 2v13",
	"M4 15v-3a8 8 0 0 1 16 0v3M4 13h4v7H6q-2 0-2-2ZM20 13h-4v7h2q2 0 2-2Z",
	"M5 7h3l2-3h4l2 3h3q2 0 2 2v9q0 2-2 2H5q-2 0-2-2V9q0-2 2-2ZM16 13a4 4 0 1 1-8 0 4 4 0 1 1 8 0",
	"M3 10h18v9H3ZM3 10 2 6l18-3 1 4ZM7 5l3 3M14 4l3 3",
	"M8 2.5h8q2 0 2 2v15q0 2-2 2H8q-2 0-2-2v-15q0-2 2-2ZM10.5 18.5h3",
	"M4 16V6h16v10ZM2 19h20",
	"M2 9Q12 0 22 9M5 12.5q7-6 14 0M8 16q4-3.5 8 0M12 19h.1",
	"M5 5h14q2 0 2 2v10q0 2-2 2H5q-2 0-2-2V7q0-2 2-2ZM3 7l9 7 9-7",
	"M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3q-8 9 0 18 8-9 0-18",
	"M5 10h14v10H5ZM8 10V7a4 4 0 0 1 8 0v3M12 14v2",
	20: "M5 5h14q2 0 2 2v10q0 2-2 2H5q-2 0-2-2V7q0-2 2-2ZM3 10h18M7 15h3",
	"M4 8l13-5v5M4 8h16v12H4ZM20 12h-5a2 2 0 0 0 0 4h5",
	"M5 3h14v18l-3.5-2-3.5 2-3.5-2L5 21ZM9 7h6M9 11h6M9 15h3",
	"M12 2.5 20 6v6q0 6-8 9-8-3-8-9V6ZM8 12l3 3 5-6",
	"M3 8h18v4H3ZM5 12v8h14v-8M12 8v12M12 8C0 8 8-3 12 8c4-11 12 0 0 0",
	"M5 8h14l2 12H3ZM9 10V7a3 3 0 0 1 6 0v3",
	"M3 7l5 5 4-8 4 8 5-5-2 10H5ZM6 20h12",
	"M3 6h18v4a2 2 0 0 0 0 4v4H3v-4a2 2 0 0 0 0-4ZM15 7v2M15 12v1M15 16v1",
	"M3 7h18v12H3ZM9 7V4h6v3M3 11q9 4 18 0M12 12v3",
	"M18 11V3H5v18h8M9 7h5M9 11h3M13 18l7-7 2 2-7 7-3 1Z",
	30: "M2 11 12 3l10 8M5 9v11h14V9M10 20v-6h4v6",
	"M12 2C9 7 5 10 5 14a7 7 0 0 0 14 0c0-4-4-7-7-12ZM9 14q0 3 3 3",
	"M14 2 4 14h7l-1 8 10-13h-7Z",
	"M9 3h6v6h6v6h-6v6H9v-6H3V9h6Z",
	"M6 17q6-12 12 0 1 5-6 3-7 2-6-3ZM5 10a1 1.6 0 1 1-2 0 1 1.6 0 1 1 2 0M10 6a1 1.6 0 1 1-2 0 1 1.6 0 1 1 2 0M16 6a1 1.6 0 1 1-2 0 1 1.6 0 1 1 2 0M21 10a1 1.6 0 1 1-2 0 1 1.6 0 1 1 2 0",
	"M12 2q2 0 2 6l7 5v2l-7-2v4l2 3v1l-4-1-4 1v-1l2-3v-4l-7 2v-2l7-5q0-6 2-6Z",
	"M8 3h8q3 0 3 3v9q0 3-3 3H8q-3 0-3-3V6q0-3 3-3ZM5 11h14M8 14.5h.2M16 14.5h.2M8 18l-3 3M16 18l3 3",
	"M5 7h14v12H5ZM9 7V3h6v4M9 11v4M15 11v4M8 19v2M16 19v2",
	"M4 10h16v10H4ZM4 14q2 3 4 0 2 3 4 0 2 3 4 0 2 3 4 0M7 7V5M12 7V3M17 7V5",
	"M12 20 4 12C-1 6 7 0 12 7c5-7 13-1 8 5Z",
}

var itemArt [len(itemPaths)][len(categoryColors)]*ui.SVG

func drawItemIcon(key, shade, size int) {
	if key < len(categoryShapes) {
		drawCategory(key, shade, size)
		return
	}
	img := itemArt[key][shade]
	if img == nil {
		palette := categoryColors[shade]
		svg := fmt.Sprintf(`<svg viewBox="0 0 32 32"><rect x="1" y="1" width="30" height="30" rx="9" fill="%s"/><path d="M1 22V10Q1 1 10 1h12q7 0 8.5 6Q22 18 1 22" fill="%s"/><path transform="translate(4 4)" fill="none" stroke="#ffffff" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round" d="%s"/></svg>`, palette[0], palette[1], itemPaths[key])
		img = ui.MustParseSVG([]byte(svg))
		itemArt[key][shade] = img
	}
	ui.Image(img).Style(s.Width(size), s.Height(size))
}

// Automatic matching is a draft option. Only the resulting icon (or nil
// for category inheritance) is stored with the item.
type iconChoice struct {
	auto  bool
	fixed *core.ItemIcon
}

func (c iconChoice) resolve(name string) *core.ItemIcon {
	if c.auto {
		return core.SuggestItemIcon(name)
	}
	return c.fixed
}

func pickItemIcon(draft *ui.Signal[iconChoice], name string, inherited core.Label) {
	ctx.Blur()
	dialog = func() {
		choice := ui.NewSignal(draft.Peek())
		resolved := ui.NewMemo(func() *core.ItemIcon { return choice.Get().resolve(name) })
		preview := func() core.ItemIcon {
			if icon := resolved.Get(); icon != nil {
				return *icon
			}
			return core.ItemIcon{Icon: inherited.Icon, Color: inherited.Color}
		}
		inherits := func() bool { return resolved.Get() == nil }
		pick := func(icon core.ItemIcon) {
			choice.Set(iconChoice{fixed: &icon})
		}
		row(func() {
			title("事项图标")
			spacer()
			chip("自动匹配", func() bool { return choice.Get().auto }, func() { choice.Set(iconChoice{auto: true}) })
			chip("跟随分类", func() bool { return !choice.Get().auto && inherits() }, func() { choice.Set(iconChoice{}) })
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr { return s.MaxHeight(max(float32(72), ctx.Size().Get().Height-246)) }), s.Gap(6)).Children(func() {
			for group, label := range []string{"常用与订阅", "数码与服务", "财务与办公", "生活与出行"} {
				text(label, 13, muted()).Style(s.MarginTop(6), s.FontWeight(550))
				iconGrid(group, preview, inherits, pick)
			}
		})
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			for i, name := range core.IconColors {
				tap(func() { pick(core.ItemIcon{Icon: preview().Icon, Color: i}) }).Label(name+"色").Style(s.Grow(1), s.Width(0), s.HitSlop(0), s.Padding(0)).Children(func() {
					ui.Box().Style(s.Width(29), s.Height(29), s.Radius(15), s.Background(s.Hex(categoryColors[i][1])), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Show(func() bool { return preview().Color == i }, func() { symbol("CircleCheck", 22, s.Hex("#ffffff")) })
					})
				})
			}
		})
		row(func() {
			link("取消", func() { modal.Set(false) })
			spacer()
			ui.Text(func() string {
				if inherits() {
					return "跟随分类"
				}
				return core.IconNames[preview().Icon]
			}).Style(s.FontSize(13), s.TextColor(muted()), s.MinWidth(0))
			spacer()
			btn("完成", func() {
				draft.Set(choice.Peek())
				modal.Set(false)
			})
		})
	}
	modal.Set(true)
}

func iconGrid(group int, preview func() core.ItemIcon, follow func() bool, pick func(core.ItemIcon)) {
	ui.Column().Style(s.Width(s.Fill), s.Background(color("#ffffff", "#202125")), s.Radius(18), s.Padding(5)).Children(func() {
		for line := range 2 {
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				for col := range 5 {
					key := group*10 + line*5 + col
					tap(func() { pick(core.ItemIcon{Icon: key, Color: preview().Color}) }).Label(core.IconNames[key]).Style(s.Width(s.Percent(20)), s.MinHeight(48), s.HitSlop(0), s.Padding(0), s.Radius(13), s.Dynamic(func() s.Attr {
						if preview().Icon == key && !follow() {
							return s.Of(s.Background(wash()), s.BorderWidth(2), s.BorderColor(green()))
						}
						return s.BorderWidth(0)
					})).Children(func() {
						ui.DynamicOn(func() int { return preview().Color }, func(c int) { drawItemIcon(key, c, 33) })
					})
				}
			})
		}
	})
}
