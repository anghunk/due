//go:build js || android

package main

import (
	"due/core"
	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"runtime"
	"strings"
	"time"
)

var router = ui.NewRouter("/")
var modal = ui.NewSignal(false)
var dialog func()
var dirty func() bool
var routes = []string{"/", "/groups", "/stats", "/me"}
var titles = []string{"首页", "分类", "统计", "我的"}
var nextFilter core.Filter
var focusSearch bool

func main() {
	mygo.App.SetName("Due")
	mygo.App.SetLanguages("zh-Hans")
	mygo.App.SetLocale("zh-Hans")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "到期清单 · Due", Content: ui.View(root), BackgroundColor: "light-dark(#f3f4f7, #101113)"})
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
}
func themes() (*ui.Theme, *ui.Theme) {
	return ui.LightTheme().WithAccent(s.Hex("#14765e")), ui.DarkTheme().WithAccent(s.Hex("#91d7bc"))
}
func color(l, d string) s.Color {
	if ctx.Theme().Dark {
		return s.Hex(d)
	}
	return s.Hex(l)
}
func bg() s.Color    { return color("#f3f4f7", "#101113") }
func ink() s.Color   { return color("#191c20", "#f5f5f7") }
func green() s.Color { return color("#14765e", "#91d7bc") }
func muted() s.Color { return color("#626771", "#b5bbc4") }
func wash() s.Color  { return color("#e6f4ee", "#284438") }
func line() s.Color  { return color("#e6e7eb", "#333539") }
func red() s.Color   { return color("#ac4030", "#ffac99") }
func narrow() bool   { return ctx.Size().Get().Width < 760 || runtime.GOOS == "android" }
func text(t string, size int, c s.Color) ui.Element {
	return ui.Text(t).Style(s.TextColor(c), s.FontSize(size), s.MinWidth(0))
}
func title(t string) { text(t, 21, ink()).Style(s.FontWeight(s.Bold)) }
func sub(t string)   { ui.Text(t).Style(s.FontSize(14), s.TextColor(muted), s.MinWidth(0)) }
func row(fn func())  { ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(fn) }
func flow(fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(fn)
}
func spacer()                  { ui.Box().Style(s.Grow(1)) }
func icon(i, n int, c s.Color) { ui.Icon(icons[i]).Style(s.Width(n), s.Height(n), s.TextColor(c)) }

// Increase touch targets without scaling the artwork inside them.
func touchPad(vertical, horizontal float32) s.Attr {
	if !narrow() {
		return s.HitSlop(0)
	}
	return s.HitSlop(vertical, horizontal)
}
func tap(fn func()) ui.Element {
	return ui.Row().Focusable().OnClick(fn).Style(s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), touchPad(3, 0), s.Gap(6), s.MinHeight(42), s.Padding(6, 10), s.Radius(24), s.Hover(s.Opacity(.83)))
}
func link(t string, fn func()) { tap(fn).Children(func() { text(t, 15, green()) }) }
func btn(t string, fn func()) {
	tap(fn).Style(s.Background(green()), s.Padding(10, 20), s.Hover(s.Opacity(.87))).Children(func() { text(t, 15, bg()).Style(s.FontWeight(600)) })
}
func danger(t string, fn func()) { tap(fn).Children(func() { text(t, 15, red()) }) }
func bar(fn func()) ui.Element {
	return tap(fn).Style(s.Width(s.Fill), s.HitSlop(0), s.Radius(0), s.Justify(s.Start), s.Padding(12, 0), s.MinHeight(dim(62, 54)), s.Gap(dim(14, 10)), s.BorderWidth(0, 0, 1, 0), s.BorderColor(line()))
}
func entry(t string, fn func()) {
	bar(fn).Children(func() { text(t, 16, ink()).Style(s.Grow(1)); icon(9, 17, muted()) })
}
func open(path string) { notice.Set(""); router.Push(path) }
func back() {
	if router.CanGoBack() {
		router.Back()
	} else {
		router.Replace("/")
	}
}
func listing(f core.Filter) { nextFilter = f; open("/list/" + core.ID()) }
func ask(t, msg, yes string, fn func()) {
	dialog = func() {
		title(t)
		ui.ScrollView().Style(s.MaxHeight(ctx.Size().Get().Height*.53), s.Width(s.Fill)).Children(func() { text(msg, 15, ink()).Selectable() })
		flow(func() { link("取消", func() { modal.Set(false) }); btn(yes, func() { modal.Set(false); fn() }) })
	}
	modal.Set(true)
}
func root() {
	ctx = ui.Current()
	noticeViewport()
	setup()
	prepareCache()
	refresh()
	router.BeforeNavigate = func(e ui.NavigationEvent) bool {
		if pickerOpen.Peek() {
			closePicker()
			return false
		}
		if modal.Peek() {
			modal.Set(false)
			return false
		}
		if writing {
			return false
		}
		if dirty != nil && dirty() {
			ask("放弃修改？", "取消可继续编辑，放弃后输入不会保存。", "放弃修改", func() {
				dirty = nil
				if e.Kind == ui.NavigateBack {
					back()
				} else if e.Kind == ui.NavigateForward {
					router.Forward()
				} else {
					open(e.To)
				}
			})
			return false
		}
		dirty = nil
		notice.Set("")
		return true
	}
	ui.Shortcut(0, ui.KeyEscape, func() {
		if pickerOpen.Peek() {
			closePicker()
		} else if modal.Peek() {
			modal.Set(false)
		} else if router.CanGoBack() {
			back()
		}
	})
	pickerLayer()
	ui.Dialog(modal, func(p ui.Element) { p.Style(s.Gap(16), s.Padding(20), s.Background(bg())); dialog() })
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Dynamic(func() s.Attr { return s.Background(bg()) })).Children(func() {
		ui.DynamicOn(func() bool { return rev.Get() > 0 }, func(ok bool) {
			if !ok {
				spacer()
				title("到期清单 · Due")
				ui.Text(func() string {
					if message := notice.message.Get(); message != "" {
						return message
					}
					return "正在读取本机数据…"
				})
				link("重试", refresh)
				spacer()
				return
			}
			router.View(page).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
			floatingNavigation()
		})
	})
	go func() {
		for range time.Tick(time.Second) {
			ctx.Post(tick)
		}
	}()
}
func page(r *ui.Route) {
	parts := strings.Split(strings.TrimPrefix(r.Path(), "/"), "/")
	name, id := parts[0], ""
	if len(parts) > 1 {
		id = parts[1]
	}
	if name == "edit" || name == "renew" || name == "restore" || name == "cloud" || name == "category" {
		r.KeepAlive(false)
	}
	f, focus := nextFilter, focusSearch
	if name == "list" {
		nextFilter = core.Filter{}
		focusSearch = false
	}
	primary := primaryPage(name)
	// Switch tabs without sliding the entire frame.
	if primary {
		r.Transition(ui.PageNone)
	}
	width := float32(696)
	if (primary && name != "me") || name == "list" {
		width = 992
	}
	var body, saveItem func()
	var feed *homeFeed
	switch name {
	case "edit":
		body = editor(r, id, func(save func()) { saveItem = save })
	case "category":
		body = newCategoryPage()
	case "renew":
		body = renewForm(id, r.Query("event"))
	case "list":
		body = listPage(f, focus, r.Query("filters") == "1")
	case "trash":
		body = listPage(core.Filter{Trash: true}, false, false)
	case "stats":
		body = statsPage()
	case "groups":
		body = groupsPage()
	case "cloud":
		body = cloudPage()
	case "files":
		body = filesPage
	case "restore":
		body = restorePage()
	case "about":
		body = about
	case "intro":
		body = productIntro
	case "appearance":
		body = appearance
	case "me":
		body = settings
	case "item":
		body = func() { detail(id) }
	default:
		feed = newHomeFeed(r)
		body = feed.render
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(func() [3]bool {
			return [3]bool{narrow(), ctx.Theme().Dark, ctx.Size().Get().Width < 300}
		}, func(mode [3]bool) {
			if name == "item" {
				detailHeader(id, width, mode[2])
			} else if (name == "appearance" || name == "edit") && narrow() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(0, 8), s.MinHeight(54), s.Align(s.Center)).Children(func() {
					tap(back).Label("返回").Style(s.Width(44), s.Padding(0)).Children(func() { symbol("ChevronLeft", 23, ink()) })
					spacer()
					caption := "外观"
					if name == "edit" {
						caption = "添加事项"
						if id != "" {
							caption = "编辑事项"
						}
					}
					text(caption, 18, ink()).Style(s.FontWeight(650))
					spacer()
					ui.Box().Style(s.Width(44))
				})
			} else if name == "" && mode[0] {
				homeHeader()
			}
		})
		scroll := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center))
		switch name {
		case "":
			enableListRefresh(scroll, feed.scroll, true)
		case "list", "trash":
			enableListRefresh(scroll, nil, false)
		default:
			ui.Watch(narrow, func(small, _ bool) { scroll.Scrollbars(!small) })
		}
		scroll.Children(func() {
			gap := 14
			if name == "edit" || name == "renew" {
				gap = dim(17, 13)
			}
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(width), s.Dynamic(func() s.Attr {
				if !narrow() {
					switch name {
					case "":
						return s.Padding(98, 18, 40)
					case "item":
						return s.Padding(4, 18, 40)
					default:
						return s.Padding(18, 18, 40)
					}
				}
				if name == "edit" || name == "appearance" || name == "item" {
					return s.Padding(4, 18, 40)
				}
				if !primary {
					return s.Padding(10, 18, 40)
				}
				if name == "" {
					return s.Padding(4, 18, 104)
				}
				return s.Padding(10, 18, 104)
			}), s.Gap(gap)).Children(func() {
				if name == "edit" || name == "category" || name == "renew" || name == "cloud" || name == "stats" || name == "list" || name == "trash" || name == "groups" || name == "restore" {
					body()
				} else {
					ui.DynamicOn(func() [3]int {
						return [3]int{rev.Get(), boolNum(ctx.Theme().Dark), int(ctx.Size().Get().Width)}
					}, func(_ [3]int) { body() })
				}
			})
		})
		ui.Dynamic(func() {
			if narrow() && name == "edit" && saveItem != nil {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(width), s.Padding(5, 18, 14)).Children(func() {
					call("保存事项", saveItem)
				})
			}
		})
	})
}
func boolNum(b bool) int {
	if b {
		return 1
	}
	return 0
}
func primaryPage(name string) bool {
	return name == "" || name == "groups" || name == "stats" || name == "me"
}
func section(name string) string {
	switch name {
	case "stats", "groups":
		return "/" + name
	case "me", "appearance", "about", "cloud", "files", "restore", "trash":
		return "/me"
	}
	return "/"
}
func currentPage() string {
	return strings.SplitN(strings.TrimPrefix(router.Path(), "/"), "/", 2)[0]
}

// Keep the glass and selection alive while sibling routes change underneath.
func floatingNavigation() {
	ui.DynamicOn(func() [3]bool {
		name := currentPage()
		small := narrow()
		hidden := name != ""
		if small {
			hidden = !primaryPage(name)
		}
		return [3]bool{small, ctx.Theme().Dark, hidden}
	}, func(mode [3]bool) {
		if mode[2] {
			return
		}
		if !mode[0] {
			homeHeader()
			return
		}
		glassBar(420, 16).Style(s.Bottom(16), s.Padding(5), s.Radius(33),
			s.Enter(s.Y(78), s.Opacity(0)), s.Exit(s.Y(78), s.Opacity(0)),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.EaseOut},
				ExitDuration: 200 * time.Millisecond, ExitEase: ui.EaseIn,
			})).Children(nav)
	})
}

func glassBar(maxWidth, margin float32) ui.Element {
	inset := func() float32 { return max(margin, (ctx.Size().Get().Width-maxWidth)/2) }
	return ui.Row().Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr { return s.Left(inset()) }), s.Dynamic(func() s.Attr { return s.Right(inset()) }), s.Align(s.Center),
		s.Shadow(s.BoxShadow{Y: 5, Blur: 18, Color: s.RGBA(15, 23, 32, .14)})).
		Material(glass.Glass{Interactive: true})
}

func homeHeader() {
	small := narrow()
	compact := ctx.Size().Get().Width < 300
	gap := dim(22, 11)
	if compact {
		gap = 4
	}
	var bar ui.Element
	if small {
		bar = ui.Row().Style(s.Width(s.Fill), s.Padding(0, 16), s.MinHeight(67))
	} else {
		bar = glassBar(956, 18).Style(s.Top(16), s.Radius(32), s.MinHeight(62), s.Padding(0, 12))
	}
	bar.Style(s.Align(s.Center), s.Gap(gap)).Children(func() {
		tap(func() { open("/") }).Label("首页").Style(s.Padding(0), touchPad(4, 5)).Children(func() {
			size := dim(40, 34)
			ui.Image(func() ui.ImageSource { return iconBitmap(currentIcon.Get()) }).Style(s.Width(size), s.Height(size))
		})
		if !small {
			ui.Row().Style(s.Width(312)).Children(nav)
		}
		spacer()
		// Finish the current turn even when the server responds in a few frames.
		spin := ui.NewAnimated(0, ui.Animation{Duration: 700 * time.Millisecond, Ease: ui.Linear})
		ui.Watch(func() bool { return status.Get() == "同步中" && spin.Settled() }, func(ready, _ bool) {
			if ready {
				spin.Set(spin.Peek() + 360)
			}
		})
		ui.Dynamic(func() {
			value := status.Get()
			if !spin.Settled() && (value == "已同步" || value == "已暂停") {
				value = "同步中"
			}
			key, tint := "Cloud", green()
			switch value {
			case "仅本机":
				key = "HardDrive"
			case "同步中":
				key = "RefreshCw"
			case "已同步":
				key = "CloudCheck"
			case "已暂停":
				key = "CloudPause"
			case "待解锁":
				key = "KeyRound"
			case "需要处理", "同步失败":
				key, tint = "CloudAlert", red()
			}
			tap(func() { startSync(syncManual) }).Label("立即同步，"+value).Style(s.Padding(0), s.MinWidth(dim(24, 40)), touchPad(3, 4)).Children(func() {
				icon := symbol(key, dim(23, 21), tint)
				if value == "同步中" {
					icon.Style(ui.LivePose(ui.AnimatedPose{Rotate: spin}))
				}
			})
		})
		tap(func() { focusSearch = true; listing(core.Filter{}) }).Style(s.Padding(0), s.MinWidth(dim(19, 40)), touchPad(3, 4)).Label("搜索").Children(func() { icon(6, 19, ink()) })
		tap(func() { open("/edit") }).Style(s.Background(green()), s.MinHeight(dim(42, 34)), s.MinWidth(34), touchPad(7, 7), s.Padding(7, float32(dim(16, 7))), s.Gap(10)).Label("添加事项").Children(func() {
			icon(7, 19, bg())
			if !small {
				text("添加事项", 14, bg()).Style(s.FontWeight(550))
			}
		})
	})
}
func nav() {
	small := narrow()
	height := dim(42, 54)
	selected := func() string { return section(currentPage()) }
	var iconScale *ui.Animated
	if small {
		iconScale = ui.NewAnimated(1, ui.Snappy)
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(height)).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Height(height), s.Width(s.Percent(25)), s.Radius(height/2),
			s.Background(color("#E9E9EB", "#48484A")),
			s.Dynamic(func() s.Attr {
				for i, path := range routes {
					if path == selected() {
						return s.Left(s.Percent(float32(i * 25)))
					}
				}
				return s.Left(0)
			}), ui.Animate(&ui.Transition{Animation: ui.Snappy, Position: true}))
		for i, t := range titles {
			b := tap(func() {
				if router.Path() != routes[i] {
					previous := selected()
					open(routes[i])
					if small && selected() != previous {
						iconScale.Play([]ui.Keyframe{
							{Value: 1},
							{At: 95 * time.Millisecond, Value: 1.16, Ease: ui.EaseOut},
							{At: 250 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
						})
					}
				}
			}).Label(t).Style(s.Width(s.Percent(25)), s.Height(height), s.HitSlop(0), s.Padding(0), s.Gap(2))
			if small {
				b.Style(s.Direction(s.Vertical))
			} else {
				b.Style(s.Pressed(s.Scale(.94)), ui.Animate(&ui.Transition{Animation: ui.Snappy}))
			}
			b.Children(func() {
				ui.DynamicOn(func() bool { return selected() == routes[i] }, func(active bool) {
					c, weight := color("#48484A", "#CCCCCE"), 500
					if active {
						c, weight = green(), 700
					}
					if small {
						glyph := tabIcons[i].outline
						if active {
							glyph = tabIcons[i].filled
						}
						icon := ui.Icon(glyph).Style(s.Width(23), s.Height(23), s.TextColor(c))
						if active {
							icon.Style(ui.LivePose(ui.AnimatedPose{Scale: iconScale}))
						}
					}
					text(t, dim(15, 11), c).Style(s.FontWeight(weight))
				})
			})
		}
	})
}
