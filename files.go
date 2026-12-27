//go:build js || android

package main

import (
	"due/core"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"runtime"
	"strings"
	"time"
)

func settings() {
	tabHeading("我的", nil)
	ui.Dynamic(func() {
		desc := "用 WebDAV 同步多台设备"
		if c := state.Cloud; c != nil {
			desc = localTime(c.Success) + " · WebDAV"
			if len(state.Pending) > 0 {
				desc = fmt.Sprintf("%d 项待上传 · WebDAV", len(state.Pending))
			}
		}
		landscape("同步状态", status.Get(), desc, true, func() { open("/cloud") })
	})
	card(func() {
		menuItem("CloudCheck", "数据与同步", "", func() { open("/cloud") })
		menuItem("ArchiveRestore", "备份与恢复", fmt.Sprintf("%d 份本地快照", len(state.Copies)), func() { open("/files") })
		menuItem("ArrowLeftRight", "导入导出", "", func() { open("/files") })
		menuItem("Trash2", "回收站", fmt.Sprintf("%d 件", len(state.Data.View(day, "", core.Filter{Trash: true}).List)), func() { open("/trash") })
	})
	card(func() {
		menuItem("Moon", "外观", state.Theme, func() { open("/appearance") })
		menuItem("Info", "关于与隐私", "", func() { open("/about") })
	})
}
func about() {
	heading("关于与隐私", true, nil)
	updatePanel()
	sub("到期清单 · Due " + appVersion + " · 数据保存在这台设备。未上传的修改可能随卸载或清除站点数据而丢失。没有提醒或自动扣费，只有配置同步后才向指定目录发送加密数据。")
	if runtime.GOOS == "js" {
		ui.Text(cache).Style(s.TextColor(muted()))
		link("重试准备离线资源", prepareCache)
	}
	menuItem("Info", "产品介绍", "", func() { open("/intro") })
	menuItem("Phone", "如何换机？", "", func() {
		ask("换机", "在旧设备导出加密包并单独保管密钥，在新设备选择导入。也可连接同一个 WebDAV 目录，输入恢复密钥并预览。", "打开备份", func() { open("/files") })
	})
}
func productIntro() {
	heading("产品介绍", true, nil)
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9), s.Padding(10, 0, 14)).Children(func() {
		ui.Image(iconBitmap(currentIcon.Get())).Style(s.Width(68), s.Height(68))
		text("到期清单 · Due", 22, ink()).Style(s.FontWeight(650))
		text("把分散的到期日，放在一张清单里。", 14, muted())
	})
	card(func() {
		for _, entry := range [][3]string{
			{"CalendarDays", "查看近期到期", "记下会员、证件或保修的到期日。首页会汇总未来 7 天的事项，点开月历还能查看某一天的清单。"},
			{"Tag", "分类和查找", "用分类和标签整理事项，按名称、备注或日期筛选。"},
			{"Wallet", "记录续期支出", "续期时填写新日期和实付金额，统计页会按月和币种汇总。"},
			{"CloudCheck", "离线使用，按需同步", "数据保存在本机。可以导出备份，也可以连接 WebDAV，在多台设备之间同步。"},
		} {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12), s.Padding(14, 0)).Children(func() {
				listArt(entry[0])
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(6)).Children(func() {
					text(entry[1], 16, ink()).Style(s.FontWeight(600))
					text(entry[2], 14, muted())
				})
			})
		}
	})
}
func download(name, raw string) {
	go func() {
		msg, e := bridge("export", "Due-"+strings.ReplaceAll(time.Now().Format("20060102-150405"), ":", "")+"-"+name, raw)
		ctx.Post(func() {
			if e != nil {
				notice.Set("文件未保存，请检查权限和空间")
			} else {
				showSuccess(msg)
			}
		})
	}()
}
func keyForm(fn func(string)) {
	k := core.Key()
	v := val("")
	msg := val("")
	openFormSheet(func() {
		title("单独保存恢复密钥")
		sub("标识 " + core.KeyID(k))
		sub("请复制到安全位置，再粘贴确认。密钥丢失将无法解密。")
		ui.TextArea(val(k)).ReadOnly(true).Style(s.Width(s.Fill), s.Height(92))
		link("复制密钥", func() { ctx.WriteClipboard(k) })
		sub("回填确认")
		keepVisible(ui.TextInput(v).Password(true).Style(inputLook(), s.Width(s.Fill)))
		ui.Text(msg).Style(s.TextColor(red()))
		sheetActions("我已保存", false, func() {
			if strings.TrimSpace(v.Peek()) != k {
				msg.Set("密钥不一致")
				return
			}
			closeSheet()
			ctx.Post(func() { fn(k) })
		})
	})
}
func encrypted(p core.Package) {
	export := func(k string) {
		v, e := core.Crypt(core.JSON(p), k, true)
		if e != nil {
			report(e)
			return
		}
		download("备份.due", v)
	}
	if cred.Key != "" {
		k := cred.Key
		ask("使用当前云库密钥？", "请确认已单独保存恢复密钥。密钥标识 "+core.KeyID(k)+"。", "确认导出", func() { export(k) })
	} else {
		keyForm(export)
	}
}
func importFile() {
	go func() {
		raw, e := bridge("pick")
		ctx.Post(func() {
			if e != nil {
				notice.Set("未能读取文件，请检查权限和大小")
				return
			}
			if raw == "" {
				return
			}
			load := func(v string) {
				p, e := core.Parse(v)
				if e != nil {
					report(e)
					return
				}
				preview(p)
			}
			if strings.HasPrefix(raw, "DUE.") {
				openFormSheet(func() {
					title("解锁备份")
					if parts := strings.SplitN(raw, ".", 5); len(parts) == 5 && len(parts[3]) == 16 {
						sub("密钥标识 " + parts[3])
					}
					k := val("")
					msg := val("")
					keepVisible(ui.TextInput(k).Password(true).Style(inputLook(), s.Width(s.Fill)))
					ui.Text(msg)
					sheetActions("解锁", false, func() {
						plain, e := core.Crypt(raw, strings.TrimSpace(k.Peek()), false)
						if e != nil {
							msg.Set(e.Error())
							return
						}
						closeSheet()
						ctx.Post(func() { load(plain) })
					})
				})
			} else {
				load(raw)
			}
		})
	}()
}
func filesPage() {
	heading("备份与恢复", true, nil)
	if len(core.JSON(state.Data)) > 24<<20 {
		sub("数据接近或超过 32 MiB 限制，请导出完整 JSON。超限文件需更大容量的客户端恢复。")
	}
	sub(fmt.Sprintf("导出全部本机记录，含回收站和备注。尚有 %d 项待传，未决的云端差异不在文件中。", len(state.Pending)))
	flow(func() {
		btn("导出加密包", func() { encrypted(pack(state)) })
		link("导入 .due / JSON", importFile)
	})
	flow(func() {
		for _, t := range []string{"明文 JSON", "事项 CSV", "续期 CSV"} {
			link(t, func() {
				ask("导出 "+t, "明文文件可能含隐私信息，请妥善保管。CSV 仅含未删除事项，不能恢复。", "确认导出", func() {
					if t == "明文 JSON" {
						download("完整.json", core.JSON(pack(state)))
					} else {
						download(t+".csv", state.Data.CSV(day, t == "续期 CSV"))
					}
				})
			})
		}
	})
	title("本机快照")
	sub("保留最近 7 份，无法应对设备丢失。")
	link("＋ 创建快照", func() { p := state; protect(&p); save(p, "", report) })
	for _, p := range state.Copies {
		row(func() {
			bar(func() { preview(p) }).Style(s.Width(0), s.Grow(1)).Children(func() { text(fmt.Sprintf("%s · %d 件", localTime(p.Export), len(p.Data.Items)), 14, ink()) })
			link("导出", func() { encrypted(p) })
		})
	}
	menuItem("History", "云端历史", "", cloudHistory)
	if state.Cloud != nil && state.Cloud.Backup != "" {
		sub("最近历史保护核验 " + state.Cloud.Backup)
	}

}
