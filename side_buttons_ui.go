package main

import (
	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// beginBindingCapture puts one shortcut field into listening mode. Unlike the
// old side-button calibration dialog, this records the next key press directly
// in the settings row, including mouse side buttons and modifier chords.
func (a *App) beginBindingCapture(target string) {
	a.bindingCapture = target
	a.bindingCaptureGen++
	a.bindingCaptureNote = ""
	a.refresh()
}

func (a *App) cancelBindingCapture() {
	a.bindingCapture = ""
	a.bindingCaptureNote = ""
	a.refresh()
}

func (a *App) applyBindingCapture(target string, b SideBinding) {
	if !a.showSettings {
		a.cancelBindingCapture()
		return
	}
	if b.Key == ui.KeyUnknown || !viewerSideBindingAllowed(b) {
		a.bindingCaptureNote = "该按键已被查看器占用，请换一个键或先清除对应快捷键。"
		a.refresh()
		return
	}
	assignViewerBinding(&a.draft.SidePrev, &a.draft.SideNext, &a.draft.SidePrevHold, &a.draft.SideNextHold, target, b)
	a.bindingCapture = ""
	a.bindingCaptureNote = ""
	a.refresh()
}

func (a *App) clearBinding(target string) {
	switch target {
	case "prevHold":
		a.draft.SidePrevHold = SideBinding{}
	case "nextHold":
		a.draft.SideNextHold = SideBinding{}
	}
	a.bindingCapture = ""
	a.bindingCaptureNote = ""
	a.refresh()
}

func (a *App) sideButtonSetting() {
	c := ui.Current()
	th := c.Theme()
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		a.sideDirectionRow("上一张", lucide.ArrowLeft(), "prev", th)
		a.sideDirectionRow("下一张", lucide.ArrowRight(), "next", th)
		ui.Show(a.memo(func() bool { return a.bindingCaptureNote != "" }), func() {
			components.Text(a.memo(func() string { return a.bindingCaptureNote })).FontSize(10).TextColor(s.Palette.Danger)
		})
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			components.Button("交换方向", components.ButtonOutline).OnClick(func() {
				a.swapSideBindings()
			})
			components.Text("侧键只在查看器内生效；点击方框后按下按键即可录制，单击和长按可分别指向上一张或下一张。").
				FontSize(10.5).TextColor(s.Palette.TextMuted).Grow(1)
		})
	})
}

func (a *App) sideDirectionRow(title string, icon *ui.SVG, prefix string, th *ui.Theme) {
	// TODO(mygo 1.0): .Background(th.Background.Alpha(.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(th.Border.Alpha(.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(10), s.Gap(7), s.Background(th.Background.Alpha(.55)), s.BorderWidth(1), s.BorderColor(th.Border.Alpha(.55))).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .Background(th.Accent.Alpha(.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(26), s.Height(26), s.Radius(7), s.Background(th.Accent.Alpha(.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(th.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				components.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(th.Accent))
			})
			components.Text(title).FontSize(11.5).FontWeight(600).SingleLine()
			ui.Spacer()
			components.Text("查看器").FontSize(10).TextColor(th.TextMuted)
		})
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			components.Text("单击").FontSize(10).TextColor(th.TextMuted).Width(30)
			a.sideBindingField(title, "单击", prefix+"Click", a.draftBinding(prefix+"Click"), th)
			components.Text("长按").FontSize(10).TextColor(th.TextMuted).Width(30)
			a.sideBindingField(title, "长按", prefix+"Hold", a.draftBinding(prefix+"Hold"), th)
			if hold := a.draftBinding(prefix + "Hold"); hold.Key != ui.KeyUnknown {
				components.IconButton(lucide.X(), "清除"+title+"长按", components.IconButtonPlain).OnClick(func() {
					a.clearBinding(prefix + "Hold")
				})
			}
		})
	})
}

func (a *App) draftBinding(target string) SideBinding {
	switch target {
	case "prevClick":
		return a.draft.SidePrev
	case "nextClick":
		return a.draft.SideNext
	case "prevHold":
		return a.draft.SidePrevHold
	case "nextHold":
		return a.draft.SideNextHold
	}
	return SideBinding{}
}

func (a *App) sideBindingField(title, role, target string, binding SideBinding, th *ui.Theme) {
	capturing := a.bindingCapture == target
	// TODO(mygo 1.0): .Background(th.SurfaceHover.Alpha(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(th.Border.Alpha(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Key("side-binding-"+target).Style(s.Width(176), s.Height(30), s.Padding(4, 9), s.Radius(7), s.Background(th.SurfaceHover.Alpha(.7)), s.BorderWidth(1), s.BorderColor(th.Border.Alpha(.7))).
		Focusable().TabStop(false)
	if capturing {
		box.Style(s.BorderColor(th.Accent.Alpha(.7)), s.Background(th.Accent.Alpha(.08)))
		box.AutoFocus()
	}
	box.OnClick(func() {
		if !capturing {
			a.beginBindingCapture(target)
		}
	})
	box.Label(title + role + "快捷键")
	box.Children(func() {
		label := sideBindingLabel(binding)
		if capturing {
			label = "按下快捷键…"
		}
		components.Text(label).FontSize(10.5).FontWeight(600).SingleLine().Ellipsis("…")
	})
	box.OnKey(func(ev ui.KeyEvent) bool {
		if a.bindingCapture != target {
			return false
		}
		if ev.Repeat {
			return true
		}
		if ev.Key == ui.KeyEscape {
			a.cancelBindingCapture()
			return true
		}
		if ev.Key == ui.KeyTab {
			return false
		}
		if ev.Key == ui.KeyUnknown {
			a.bindingCaptureNote = "只识别具名按键；按下鼠标侧键或键盘按键。"
			a.refresh()
			return true
		}
		a.applyBindingCapture(target, SideBinding{Key: ev.Key, Mods: ev.Mods})
		return true
	})
}

func (a *App) swapSideBindings() {
	a.draft.SidePrev, a.draft.SideNext = a.draft.SideNext, a.draft.SidePrev
	a.draft.SidePrevHold, a.draft.SideNextHold = a.draft.SideNextHold, a.draft.SidePrevHold
	a.bindingCapture = ""
	a.bindingCaptureNote = ""
	a.refresh()
}

func settingsIcon(icon *ui.SVG) func() {
	return func() {
		components.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
	}
}
