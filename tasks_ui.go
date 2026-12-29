package main

import (
	"fmt"
	"slices"
	"time"

	"flowvision/internal/components"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fillChip is the resident status bar entry for the folder's thumbnail fill.
// Unlike a task row it never leaves: the grid cannot answer "is this folder
// still being cached, and how much is left", and that answer is worth a
// permanent place, while a task that comes and goes mostly flickers. Every
// label starts with 补载 so the chip means the same thing in every state.
type fillChip struct {
	Label      string
	Tone       fillChipTone
	Tip        string
	Actionable bool
}

// fillChipTone is the weight of the readout: quiet for the states that only
// describe the folder, plain for running work, danger for a failure.
type fillChipTone int

const (
	fillToneQuiet fillChipTone = iota
	fillToneBusy
	fillToneDanger
)

// color maps a tone onto the theme, so the state machine above needs no theme
// and can be checked without building a view.
func (t fillChipTone) color(th *ui.Theme) s.Color {
	switch t {
	case fillToneBusy:
		return th.Text
	case fillToneDanger:
		return th.Danger
	}
	return th.TextMuted
}

// taskChip draws the fill chip. Only a running fill or a failure opens the task
// panel: in a quiet state there is nothing to cancel and nothing to read.
func (a *App) taskChip() {
	c := ui.Current()
	chip := a.memo(a.fillChip)
	label := a.memo(func() string { return chip.Get().Label })
	tone := func() s.Color { return chip.Get().Tone.color(c.Theme()) }
	ui.Show(a.memo(func() bool { return !chip.Get().Actionable }), func() {
		box := ui.Box().Style(s.Padding(3, 9), s.Radius(999), s.Align(s.Center), s.AlignSelf(s.Center),
			s.Background(func() s.Color { return c.Theme().Text.Alpha(.045) }),
			s.BorderWidth(1), s.BorderColor(func() s.Color { return c.Theme().Text.Alpha(.12) }))
		box.Children(func() {
			components.Text(label).FontSize(11).Style(s.TextColor(tone))
		})
		box.Tooltip(a.memo(func() string { return chip.Get().Tip }))
	})
	ui.Show(a.memo(func() bool { return chip.Get().Actionable }), func() {
		// State attributes only accept constant colors, so resolve the current
		// theme's text tint here; a theme switch rebinds this view.
		text := c.Theme().Text
		btn := ui.ButtonBase().Label(label).Focusable().Role(ui.RoleButton).
			Style(s.Padding(3, 9), s.Radius(999), s.Align(s.Center), s.AlignSelf(s.Center),
				s.Background(text.Alpha(.06)),
				s.BorderWidth(1), s.BorderColor(text.Alpha(.16)),
				s.Hover(s.Background(text.Alpha(.10))),
				s.Pressed(s.Background(text.Alpha(.15))),
			)
		btn.Children(func() {
			components.Text(label).FontSize(11).Style(s.TextColor(tone))
		})
		btn.Tooltip(a.memo(func() string { return chip.Get().Tip }))
		btn.OnClick(func() {
			a.tasksOpen = !a.tasksOpen
			a.refresh()
		})
	})
}

// fillChip describes the fill right now. A running fill reports progress, and
// every other state says why the folder is not being filled, because "nothing
// is happening" has four different reasons and the user is owed the right one.
func (a *App) fillChip() fillChip {
	// A failure outranks everything: it is the only state that waits to be read.
	for _, t := range a.tasks {
		if t.Kind != taskKindFill || t.State != taskFailed {
			continue
		}
		tip := "整目录缩略图补载失败"
		if t.Err != "" {
			tip += "：" + t.Err
		}
		return fillChip{Label: "补载 失败", Tone: fillToneDanger, Tip: tip, Actionable: true}
	}
	for _, t := range a.tasks {
		if t.Kind != taskKindFill || t.State != taskRunning {
			continue
		}
		if t.Total > 0 {
			return fillChip{
				Label: fmt.Sprintf("补载 %d%%", t.Done*100/t.Total),
				Tone:  fillToneBusy,
				Tip: fmt.Sprintf("正在把本文件夹剩余的缩略图写进缓存：%s / %s 张，点开可查看并取消",
					formatCount(t.Done), formatCount(t.Total)),
				Actionable: true,
			}
		}
		return fillChip{Label: "补载中", Tone: fillToneBusy, Tip: "正在把本文件夹剩余的缩略图写进缓存", Actionable: true}
	}
	tab := a.tab()
	if tab == nil || len(tab.All) == 0 {
		return fillChip{Label: "补载 —", Tone: fillToneQuiet, Tip: "当前文件夹没有可补载的内容"}
	}
	switch {
	case !a.settings.ThumbPrefetch:
		return fillChip{Label: "补载 关闭", Tone: fillToneQuiet, Tip: "整目录补载已关闭（设置 → 缓存与更新）"}
	case isRemotePath(tab.Path):
		return fillChip{Label: "补载 按需", Tone: fillToneQuiet, Tip: "网络文件夹不整目录补载，滚动到哪就生成到哪"}
	case a.settings.ThumbPrefetchMax > 0 && len(tab.All) > a.settings.ThumbPrefetchMax:
		return fillChip{
			Label: "补载 按需", Tone: fillToneQuiet,
			Tip: fmt.Sprintf("这里的 %d 张超过设置的上限 %d 张，不整目录补载，滚动到哪就生成到哪",
				len(tab.All), a.settings.ThumbPrefetchMax),
		}
	case a.fillStoppedTab == tab && a.fillStoppedGen == tab.Gen:
		return fillChip{Label: "补载 已停止", Tone: fillToneQuiet, Tip: "本文件夹的补载已停止；重新打开文件夹可继续"}
	case a.prefetchNext >= len(tab.All) && a.prefetchActive == 0:
		return fillChip{Label: "补载 就绪", Tone: fillToneQuiet, Tip: "本文件夹的缩略图都已写进缓存"}
	}
	return fillChip{Label: "补载 等待", Tone: fillToneQuiet, Tip: "可见卡片加载完成后开始补载本文件夹"}
}

// tasksOverlay draws the task list in the window-level overlay, anchored to the
// status bar so the popover keeps its material and flips above the bar.
func (a *App) tasksOverlay() {
	c := ui.Current()
	sig := a.openSignal(&a.tasksOpen)
	allowed := a.memo(func() bool {
		if !a.tasksOpen {
			return false
		}
		// The list belongs to the browser page: every modal surface and the
		// viewer own the screen when they are open.
		if a.showSettings || a.showHelp || a.showAbout || a.updateOpen || a.errorMsg != "" ||
			a.renameOpen || a.newFolderOpen || a.confirmDeleteOpen || a.viewer.Open || a.gridMenuOpen {
			return false
		}
		return len(a.visibleTasks(time.Now())) > 0
	})
	ui.Effect(func() {
		if a.tasksOpen && !allowed.Get() {
			a.tasksOpen = false
			a.refresh()
		}
	})
	ui.Show(allowed, func() {
		ui.Overlay(func() {
			anchor := ui.Box().Key("tasks-anchor").
				Style(s.Position(s.Absolute),
					s.Left(func() float32 { return c.Size().Get().Width - 48 }),
					s.Top(func() float32 { return c.Size().Get().Height - bottomBarHeight - 6 }),
					s.Width(1), s.Height(1)).PassThrough(true)
			components.PopoverSignal(anchor, sig, func(panel ui.Element) {
				panel.Style(s.MinWidth(292), s.MaxWidth(360), s.Padding(10), s.Gap(8))
				a.buildTasksPanel(panel)
			})
		})
	})
}

// taskRow is one task as the panel shows it: the row is keyed by the task's ID
// and made anew when its state, title or progress text changes.
type taskRow struct {
	ID     string
	Title  string
	Detail string
	State  int
	Done   int
	Total  int
	Status string
}

func (a *App) taskRows() []taskRow {
	visible := a.visibleTasks(time.Now())
	out := make([]taskRow, 0, len(visible))
	for _, t := range visible {
		title := t.Title
		if t.Detail != "" {
			title += " · " + t.Detail
		}
		out = append(out, taskRow{
			ID: t.ID, Title: title, State: int(t.State),
			Done: t.Done, Total: t.Total, Status: taskStatusLine(t),
		})
	}
	return out
}

func (a *App) buildTasksPanel(panel ui.Element) {
	components.Text("后台任务").FontSize(11).TextColor(s.Palette.TextMuted)
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(0, 2, 6, 2), s.Background(s.Palette.
		Border.Alpha(.55)), s.NoShrink(true))
	ui.For(a.memoS(a.taskRows, slices.Equal), func(r taskRow) string { return r.ID }, func(r taskRow) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				components.Text(r.Title).FontSize(12.5).Grow(1).MinWidth(0).
					SingleLine().Ellipsis("…")
				if r.State == int(taskRunning) {
					id := r.ID
					components.Button("取消", components.ButtonGhost).OnClick(func() {
						a.stopTask(id)
						a.refresh()
					})
				} else if r.State == int(taskFailed) {
					id := r.ID
					components.Button("关闭", components.ButtonGhost).OnClick(func() {
						a.dropTask(id)
						a.refresh()
					})
				}
			})
			if r.State == int(taskRunning) && r.Total > 0 {
				ratio := float64(r.Done) / float64(r.Total)
				components.Progress(ratio).Label(r.Status).Style(s.Height(3))
			}
			color := s.Palette.TextMuted
			if r.State == int(taskFailed) {
				color = s.Palette.Danger
			}
			components.Text(r.Status).FontSize(10.5).
				TextColor(color).SingleLine().Ellipsis("…")
		})
	})
	panel.OverlayShortcut(0, ui.KeyEscape, func() {
		a.tasksOpen = false
		a.refresh()
	})
}

// taskStatusLine is the compact state under a task row; the viewer HUD uses the
// longer taskProgressText sentence instead.
func taskStatusLine(t *backgroundTask) string {
	if t == nil {
		return ""
	}
	switch t.State {
	case taskDone:
		return "已完成"
	case taskStopped:
		return "已停止"
	case taskFailed:
		if t.Err != "" {
			return "失败：" + t.Err
		}
		return "失败"
	}
	if t.Total > 0 {
		return fmt.Sprintf("%s / %s · %d%%", formatCount(t.Done), formatCount(t.Total), t.Done*100/t.Total)
	}
	return "进行中"
}
