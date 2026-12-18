package main

import (
	"fmt"

	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) overlays() {
	a.settingsModal()
	a.settingsDiscardModal()
	a.renameModal()
	a.newFolderModal()
	a.deleteModal()
	a.errorModal()
	a.helpModal()
	a.aboutModal()
	a.updateModal()
	a.remoteDialog()
	a.viewerOverlay()
}

func dialogHeader(icon *ui.SVG, title, subtitle string) {
	ui.Row().Style(s.Gap(11)).Children(func() {
		// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(.13)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(34), s.Height(34), s.Radius(10), s.Background(s.Palette.Accent.Alpha(.13)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			components.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			components.Text(title).FontSize(18).Bold().SingleLine()
			if subtitle != "" {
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
	if !a.renameOpen {
		return
	}

	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep a.renameOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	components.Dialog(&a.renameOpen, func(panel ui.Element) {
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
			if a.renameErr != "" {
				components.Text(a.renameErr).FontSize(11).TextColor(s.Palette.Danger)
			}
			components.Text("扩展名不能修改。").FontSize(11).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.renameOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				components.Button("取消", components.ButtonSecondary).OnClick(func() {
					a.renameOpen = false
				})
				components.Button("重命名", components.ButtonPrimary).OnClick(func() {
					a.later(a.commitRename)
				})
			})
		})
	})
}

func (a *App) newFolderModal() {
	if !a.newFolderOpen {
		return
	}

	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep a.newFolderOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	components.Dialog(&a.newFolderOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(410), s.Gap(11)).Children(func() {
			dialogHeader(lucide.FolderPlus(), "新建文件夹", "在当前文件夹中创建")
			field := components.TextBox(&a.newFolderDraft, components.TextBoxOptions{})
			field.AutoFocus()
			field.Label("文件夹名称")
			field.OnSubmit(func() {
				a.later(a.commitNewFolder)
			})
			if a.newFolderErr != "" {
				components.Text(a.newFolderErr).FontSize(11).TextColor(s.Palette.Danger)
			}
			components.Text("将在当前文件夹中创建。").FontSize(11).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.newFolderOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				components.Button("取消", components.ButtonSecondary).OnClick(func() {
					a.newFolderOpen = false
				})
				components.Button("创建", components.ButtonPrimary).OnClick(func() {
					a.later(a.commitNewFolder)
				})
			})
		})
	})
}

func (a *App) deleteModal() {
	if !a.confirmDeleteOpen {
		return
	}

	n := 0
	if t := a.tab(); t != nil {
		n = len(t.Selected)
	}
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep a.confirmDeleteOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	components.Dialog(&a.confirmDeleteOpen, func(panel ui.Element) {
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
				// TODO(mygo 1.0): this handler changes a.confirmDeleteOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				components.Button("取消", components.ButtonSecondary).OnClick(func() {
					a.confirmDeleteOpen = false
				})
				label := "移到回收站"
				if a.confirmPermanent {
					label = "永久删除"
				}
				del := components.Button(label, components.ButtonPrimary)
				if a.confirmPermanent {
					del.Style(s.Background(s.Palette.Danger), s.TextColor(s.Palette.AccentText))
				}
				del.OnClick(func() {
					a.later(a.doDelete)
				})
			})
		})
	})
}

func (a *App) errorModal() {
	if a.errorMsg == "" {
		return
	}

	open := true
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	components.Dialog(&open, func(panel ui.Element) {
		ui.Column().Style(s.Width(470), s.Gap(11)).Children(func() {
			dialogHeader(lucide.CircleAlert(), "操作未完成", "")
			components.Text(a.errorMsg).FontSize(12).TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.errorMsg, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				components.Button("好", components.ButtonPrimary).OnClick(func() {
					a.errorMsg = ""
				})
			})
		})
	})
	if !open {
		a.errorMsg = ""
	}
}

func (a *App) aboutModal() {
	if !a.showAbout {
		return
	}

	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep a.showAbout in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	components.Dialog(&a.showAbout, func(panel ui.Element) {
		ui.Column().Style(s.Width(450), s.Gap(11)).Children(func() {
			ui.Row().Style(s.Gap(12)).Children(func() {
				// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(.13)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(42), s.Height(42), s.Radius(12), s.Background(s.Palette.Accent.Alpha(.13)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					components.Icon(lucide.Aperture()).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Grow(1)).Children(func() {
					components.Text("FlowVision").FontSize(21).Bold()
					components.Text("Windows 版 · 纯 Go / MyGo 原生界面").FontSize(10.5).TextColor(s.Palette.TextMuted)
				})
				components.Badge("v"+appVersion(), components.BadgeOptions{Tone: components.BadgeAccent})
			})
			ui.Divider()
			components.Text("原项目：netdcy/FlowVision（macOS，Swift/AppKit）").FontSize(10.5).TextColor(s.Palette.TextMuted)
			components.Text("Windows 重写：Go 后端与 MyGo 原生 ui 包；不使用 WebView2、HTML 或 JavaScript。").
				FontSize(10.5).TextColor(s.Palette.TextMuted)
			components.Text("许可证：GPL-3.0").FontSize(10.5)
			if family := interfaceFont(); family != "" {
				components.Text("界面字体：" + family + "（小米科技有限责任公司）").FontSize(10.5).TextColor(s.Palette.TextMuted)
			}
			ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
				components.Button("检查更新", components.ButtonSecondary).OnClick(func() {
					a.checkForUpdates()
				})
				// TODO(mygo 1.0): this handler changes a.showAbout, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				components.Button("关闭", components.ButtonPrimary).OnClick(func() {
					a.showAbout = false
				})
			})
		})
	})
}
