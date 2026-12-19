package main

import (
	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 折叠菜单（工具栏的「更多操作」）。它与网格右键菜单共用一套自绘行渲染——
// Onevra 的 components.Menu 不支持行内图标，而菜单正是靠图标列先扫一遍再读
// 文字的——所以这里走同一个 overlay 机制，条目里带各自的图标。

type viewMenu struct {
	open    bool
	x, y    float32
	fromTab int
}

// buildViewMenuButton places the「更多操作」button and arms the menu it opens.
func (a *App) buildViewMenuButton() {
	more := components.IconButton(lucide.Ellipsis(), "更多操作", components.IconButtonPlain)
	more.Role(ui.RoleMenuButton)
	more.OnClick(func() {
		// Anchor at the pointer, falling back to just below the button: the
		// popover flips at its anchor to stay on screen either way.
		b := more.Bounds()
		a.openViewMenu(b.X+b.W/2, b.Y+b.H)
	})
}

// openViewMenu anchors the menu under the button the pointer came from.
func (a *App) openViewMenu(x, y float32) {
	a.viewMenu.open = true
	a.viewMenu.x, a.viewMenu.y = x, y
	if tab := a.tab(); tab != nil {
		a.viewMenu.fromTab = tab.ID
	}
	// The menu is drawn by the next build, so ask for it.
	a.refresh()
}

// viewMenuOverlay draws the menu in the window-level overlay, the same
// placement machinery the grid menu uses: a 1×1 anchor at the button and a
// popover that may overhang the scroll clip.
func (a *App) viewMenuOverlay() {
	c := ui.Current()
	if !a.viewMenu.open {
		return
	}
	tab := a.tab()
	if tab == nil || tab.ID != a.viewMenu.fromTab {
		a.viewMenu.open = false
		return
	}
	if a.showSettings || a.showHelp || a.showAbout || a.updateOpen || a.errorMsg != "" ||
		a.renameOpen || a.newFolderOpen || a.confirmDeleteOpen || a.viewer.Open {
		a.viewMenu.open = false
		return
	}
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		sz := c.Size().Peek()
		windowW, windowH := sz.Width, sz.Height
		x := min(max(a.viewMenu.x, 8), windowW-8)
		y := min(max(a.viewMenu.y, titleBarHeight+toolbarHeight+4), windowH-bottomBarHeight-8)
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		anchor := ui.Box().Key("view-menu-anchor").
			Style(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Width(1), s.Height(1)).PassThrough(true)
		components.Popover(anchor, &a.viewMenu.open, func(panel ui.Element) {
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			panel.Style(s.MinWidth(220), s.MaxWidth(360), s.Padding(4), s.Gap(1)).Role(ui.RoleMenu).Focusable()
			a.buildViewMenu(panel)
		})
	})
}

// viewMenuEntries builds the folded menu's rows: navigation first, then the
// display options. Each row carries its own icon.
func (a *App) viewMenuEntries() []gridMenuEntry {
	t := a.tab()
	if t == nil {
		return nil
	}
	inArchive := isArchivePath(t.Path)
	entries := []gridMenuEntry{{label: "当前文件夹", divider: true}}
	prevKind, prevIcon := "上一文件夹", lucide.ArrowLeftToLine()
	nextKind, nextIcon := "下一文件夹", lucide.ArrowRightToLine()
	if inArchive {
		prevKind, prevIcon = "上一压缩包", lucide.FileArchive()
		nextKind, nextIcon = "下一压缩包", lucide.FileArchive()
	}
	entries = append(entries,
		gridMenuEntry{label: prevKind, icon: prevIcon, action: func() { a.sibling(-1) }},
		gridMenuEntry{label: nextKind, icon: nextIcon, action: func() { a.sibling(1) }},
		gridMenuEntry{label: "选择其他文件夹…", icon: lucide.FolderOpen(), action: a.pickFolder},
		gridMenuEntry{label: "显示选项", divider: true},
	)
	recTitle, recIcon := "递归扫描子文件夹", lucide.FolderTree()
	if inArchive {
		recTitle, recIcon = "递归展开压缩包（仅此标签页）", lucide.FileArchive()
	}
	entries = append(entries,
		gridMenuEntry{label: recTitle, icon: recIcon, checked: t.recursive(a.settings.Recursive), action: func() { a.toggleRecursive() }},
		gridMenuEntry{label: "显示卡片文件名", icon: lucide.Tag(), checked: a.settings.ShowCardNames, action: func() {
			a.settings.ShowCardNames = !a.settings.ShowCardNames
			_ = saveSettings(a.settings)
			a.refresh()
		}},
		gridMenuEntry{label: "显示隐藏文件", icon: lucide.EyeOff(), checked: a.settings.ShowHidden, action: func() {
			a.toggleHidden()
		}},
	)
	return entries
}

// buildViewMenu renders the folded menu's rows through the shared painter.
func (a *App) buildViewMenu(panel ui.Element) {
	a.renderMenuRows(panel, a.viewMenuEntries(), func() {
		a.viewMenu.open = false
	})
	// The folded menu opens from a pointer click, so the panel takes focus
	// and the arrow keys walk from there.
	a.menuFocusKeyboard(panel, false, true, func(_, _ bool) {}, func() { a.viewMenu.open = false })
}
