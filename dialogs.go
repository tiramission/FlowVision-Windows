package main

import (
	"fmt"

	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func dialogHeader[V ui.StringValue](icon *ui.SVG, title string, subtitle V) {
	bg := s.LightDark(s.Palette.Accent.Alpha(.10), s.Palette.Accent.Alpha(.17))
	border := s.LightDark(s.Palette.Accent.Alpha(.20), s.Palette.Accent.Alpha(.28))
	ui.Row().Style(s.Gap(11)).Children(func() {
		ui.Box().Style(s.Width(34), s.Height(34), s.Radius(10), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			components.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			components.Text(title).FontSize(18).Bold().SingleLine()
			if sub, ok := any(subtitle).(string); !ok || sub != "" {
				components.Text(subtitle).FontSize(10.5).TextColor(s.Palette.Text.Alpha(.55)).SingleLine().Ellipsis("…")
			}
		})
	})
}

func themeName(v string) string {
	switch v {
	case "light":
		return "浅色"
	case "dark":
		return "深色"
	}
	return "跟随系统"
}

func (a *App) renameModal() {
	sig := a.openSignal(&a.renameOpen)
	components.DialogSignal(sig, nil, func(panel ui.Element) {
		ui.Column().Style(s.Width(430), s.Gap(11)).Children(func() {
			dialogHeader(lucide.Pencil(), "重命名", "只修改名称，扩展名保持不变")
			if a.renameTarget != nil {
				components.Text(a.renameTarget.Name).FontSize(11).TextColor(s.Palette.TextMuted).SingleLine()
			}
			field := components.TextBox(&a.renameDraft, components.TextBoxOptions{})
			field.AutoFocus()
			field.Label("新名称")
			field.OnSubmit(func() {
				a.later(a.commitRename)
			})
			ui.Show(a.memo(func() bool { return a.renameErr != "" }), func() {
				components.Text(a.memo(func() string { return a.renameErr })).FontSize(11).TextColor(s.Palette.Danger)
			})
			components.Text("扩展名不能修改。").FontSize(11).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				components.Button("取消", components.ButtonSecondary).OnClick(func() {
					a.renameOpen = false
					a.refresh()
				})
				components.Button("重命名", components.ButtonPrimary).OnClick(func() {
					a.later(a.commitRename)
				})
			})
		})
	})
}

func (a *App) newFolderModal() {
	sig := a.openSignal(&a.newFolderOpen)
	components.DialogSignal(sig, nil, func(panel ui.Element) {
		ui.Column().Style(s.Width(410), s.Gap(11)).Children(func() {
			dialogHeader(lucide.FolderPlus(), "新建文件夹", "在当前文件夹中创建")
			field := components.TextBox(&a.newFolderDraft, components.TextBoxOptions{})
			field.AutoFocus()
			field.Label("文件夹名称")
			field.OnSubmit(func() {
				a.later(a.commitNewFolder)
			})
			ui.Show(a.memo(func() bool { return a.newFolderErr != "" }), func() {
				components.Text(a.memo(func() string { return a.newFolderErr })).FontSize(11).TextColor(s.Palette.Danger)
			})
			components.Text("将在当前文件夹中创建。").FontSize(11).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				components.Button("取消", components.ButtonSecondary).OnClick(func() {
					a.newFolderOpen = false
					a.refresh()
				})
				components.Button("创建", components.ButtonPrimary).OnClick(func() {
					a.later(a.commitNewFolder)
				})
			})
		})
	})
}

func (a *App) deleteModal() {
	sig := a.openSignal(&a.confirmDeleteOpen)
	components.DialogSignal(sig, nil, func(panel ui.Element) {
		n := 0
		if t := a.tab(); t != nil {
			n = len(t.Selected)
		}
		ui.Column().Style(s.Width(450), s.Gap(11)).Children(func() {
			title := "移到回收站？"
			detail := "可从 Windows 回收站恢复。"
			icon := lucide.Trash()
			if a.confirmPermanent {
				title = "永久删除？"
				detail = "此操作不可撤销。"
			}
			dialogHeader(icon, title, detail)
			components.Text(fmt.Sprintf("将处理 %d 项。", n)).FontSize(12).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				components.Button("取消", components.ButtonSecondary).OnClick(func() {
					a.confirmDeleteOpen = false
					a.refresh()
				})
				label := "移到回收站"
				if a.confirmPermanent {
					label = "永久删除"
				}
				del := components.Button(label, components.ButtonPrimary)
				if a.confirmPermanent {
					bg, hover, pressed, border := components.GlassDangerColors()
					del.Style(
						s.Background(bg), s.TextColor(s.Palette.AccentText), s.BorderColor(border),
						s.Hover(s.Background(hover)), s.Pressed(s.Background(pressed)),
					)
				}
				del.OnClick(func() {
					a.later(a.doDelete)
				})
			})
		})
	})
}

func (a *App) errorModal() {
	// The dialog has no flag of its own: a message opens it and dismissing
	// clears the message.
	if a.errorSig == nil {
		a.errorSig = ui.NewSignal(false)
	}
	sig := a.errorSig
	ui.Watch(a.memo(func() bool { return a.errorMsg != "" }).Get, func(v, _ bool) {
		if sig.Peek() != v {
			sig.Set(v)
		}
	})
	ui.Watch(sig.Get, func(v, prev bool) {
		if v == prev || v {
			return
		}
		if a.errorMsg != "" {
			a.errorMsg = ""
			a.refresh()
		}
	})
	components.DialogSignal(sig, nil, func(panel ui.Element) {
		ui.Column().Style(s.Width(470), s.Gap(11)).Children(func() {
			dialogHeader(lucide.CircleAlert(), "操作未完成", "")
			components.Text(a.memo(func() string { return a.errorMsg })).FontSize(12).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				components.Button("好", components.ButtonPrimary).OnClick(func() {
					a.errorMsg = ""
					a.refresh()
				})
			})
		})
	})
}

func (a *App) aboutModal() {
	sig := a.openSignal(&a.showAbout)
	components.DialogSignal(sig, nil, func(panel ui.Element) {
		ui.Column().Style(s.Width(450), s.Gap(11)).Children(func() {
			ui.Row().Style(s.Gap(12)).Children(func() {
				bg := s.LightDark(s.Palette.Accent.Alpha(.10), s.Palette.Accent.Alpha(.17))
				border := s.LightDark(s.Palette.Accent.Alpha(.20), s.Palette.Accent.Alpha(.28))
				ui.Box().Style(s.Width(42), s.Height(42), s.Radius(12), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					components.Icon(lucide.Aperture()).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Grow(1)).Children(func() {
					components.Text("FlowVision").FontSize(21).Bold()
					components.Text("Windows 版 · 纯 Go / MyGo 原生界面").FontSize(10.5).TextColor(s.Palette.TextMuted)
				})
				components.Badge("v"+appVersion(), components.BadgeOptions{Tone: components.BadgeAccent})
			})
			components.Divider()
			components.Text("原项目：netdcy/FlowVision（macOS，Swift/AppKit）").FontSize(10.5).TextColor(s.Palette.TextMuted)
			components.Text("Windows 重写：Go 后端与 MyGo 原生 ui 包；不使用 WebView2、HTML 或 JavaScript。").
				FontSize(10.5).TextColor(s.Palette.TextMuted)
			components.Text("许可证：GPL-3.0").FontSize(10.5)
			components.Text("界面字体：" + interfaceFontSummary()).FontSize(10.5).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
				components.Button("检查更新", components.ButtonSecondary).OnClick(func() {
					a.checkForUpdates()
				})
				components.Button("关闭", components.ButtonPrimary).OnClick(func() {
					a.showAbout = false
					a.refresh()
				})
			})
		})
	})
}
