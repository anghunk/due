//go:build js || android

package main

import (
	"embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed android/previews/*.png
var iconAssets embed.FS

// Keep the header and appearance picker bound to the same local selection.
var currentIcon = ui.NewSignal("Sea")
var iconBitmaps = map[string]*ui.Bitmap{}

func iconBitmap(key string) *ui.Bitmap {
	if key == "" {
		key = "Sea"
	}
	if bitmap := iconBitmaps[key]; bitmap != nil {
		return bitmap
	}
	data, err := iconAssets.ReadFile("android/previews/" + key + ".png")
	if err != nil {
		panic(err)
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	iconBitmaps[key] = bitmap
	return bitmap
}

var selectionTick = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M3 8 6.5 11.5 13 5"/></svg>`))

func appearanceTitle(t string) {
	text(t, 16, ink()).Style(s.FontWeight(600), s.MarginTop(6), s.MarginBottom(4))
}
func appearanceDivider() {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(line()), s.MarginTop(12), s.MarginBottom(6))
}

func appearance() {
	if !narrow() {
		heading("外观", true, nil)
	}
	appearanceTitle("显示模式")
	row(func() {
		for _, theme := range []string{"跟随系统", "浅色", "深色"} {
			appearanceOption(theme, func() bool { return state.Theme == theme }, func() {
				if state.Theme == theme {
					return
				}
				p := state
				p.Theme = theme
				save(p, "", report)
			}, func() { themePreview(theme) })
		}
	})
	appearanceDivider()
	row(func() {
		text("字号", 16, ink()).Style(s.FontWeight(600))
		spacer()
		ui.Row().Style(s.Padding(3), s.Radius(11), s.Background(color("#eff2ef", "#22362e"))).Children(func() {
			for i, label := range []string{"标准", "放大"} {
				large := i == 1
				button := tap(func() {
					if state.Large == large {
						return
					}
					p := state
					p.Large = large
					save(p, "", report)
				}).Label(label+"字号").Style(s.Padding(0), s.Width(74), s.MinHeight(36), s.Radius(8))
				c := muted()
				if state.Large == large {
					button.Style(s.Background(bg()))
					c = green()
				}
				button.Children(func() { text(label, 14+2*i, c).Style(s.FontWeight(550)) })
			}
		})
	})
	launcherIcons()
}

// Both pickers use the same small check on the artwork, keeping the full column tappable.
func appearanceOption(label string, selected func() bool, change, draw func()) {
	tap(change).Label(label).Style(s.Width(0), s.Grow(1), s.Padding(0), s.HitSlop(0)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Column().Children(func() {
				draw()
				ui.Show(selected, func() {
					ui.Box().Style(s.Position(s.Absolute), s.Bottom(-5), s.Right(-5), s.Width(23), s.Height(23), s.Radius(12), s.Background(green()), s.BorderWidth(2), s.BorderColor(bg()), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Icon(selectionTick).Style(s.Width(13), s.Height(13), s.TextColor(bg())) })
				})
			})
			ui.Dynamic(func() {
				if selected() {
					text(label, 14, green()).Style(s.FontWeight(600))
				} else {
					text(label, 14, muted())
				}
			})
		})
	})
}

// Use the same landscape as the home page. Split the system preview at its center.
func themePreview(theme string) {
	w := min(88, max(60, int(ctx.Size().Get().Width-72)/3-10))
	h := w * 5 / 4
	inset := w / 10
	gap := (h - 2 - 2*inset - 4 - 2*8 - h*4/10) / 3
	ui.Box().Style(s.Width(w), s.Height(h), s.Overflow(s.Clip), s.Radius(13), s.BorderWidth(1), s.BorderColor(color("#d8e2dc", "#496055"))).Children(func() {
		for _, dark := range []bool{false, true} {
			if dark && theme == "浅色" || !dark && theme == "深色" {
				continue
			}
			left := 0
			if dark && theme == "跟随系统" {
				left = w / 2
			}
			bgColor, headline, detail, sky := "#fffefa", "#34584b", "#d5e3db", "#dbf0e9"
			opacity := float32(1)
			if dark {
				bgColor, headline, detail, sky = "#1c3029", "#cee7da", "#426258", "#264c42"
				opacity = .64
			}
			ui.Box().Style(s.Position(s.Absolute), s.Left(left), s.Top(0), s.Bottom(0), s.Right(0), s.Overflow(s.Clip), s.Background(s.Hex(bgColor))).Children(func() {
				ui.Column().Style(s.Position(s.Absolute), s.Left(-left), s.Top(0), s.Width(w-2), s.Padding(inset, 6), s.Gap(gap)).Children(func() {
					ui.Box().Style(s.Width(w/3), s.Height(4), s.Radius(2), s.Background(s.Hex(headline)))
					ui.Box().Style(s.Width(s.Fill), s.Height(h*4/10), s.Radius(6), s.Overflow(s.Clip), s.Background(s.Hex(sky))).Children(func() {
						ui.Image(icons[8]).Fit(ui.FillBox).Style(s.Position(s.Absolute), s.Bottom(0), s.Right(0), s.Width(s.Fill), s.Height(h*3/10), s.Opacity(opacity))
					})
					for _, length := range []int{w / 2, w / 3} {
						ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Radius(3), s.Background(s.Hex(detail)))
							ui.Box().Style(s.Width(length), s.Height(3), s.Radius(2), s.Background(s.Hex(detail)))
						})
					}
				})
			})
		}
	})
}
