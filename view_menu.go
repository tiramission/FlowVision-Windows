package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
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
func (a *App) buildViewMenuButton(c *ui.Context) {
	more := components.IconButton(c, lucide.Ellipsis(), "更多操作", components.IconButtonPlain)
	more.Role(ui.RoleMenuButton)
	more.OnClick(func() {
		// Anchor at the pointer, falling back to just below the button: the
		// popover flips at its anchor to stay on screen either way.
		x, y, ok := more.PointerPosition()
		if !ok {
			x, y = 0, 8
		}
		b := more.Bounds()
		a.openViewMenu(b.X+x, b.Y+y)
	})
}

// openViewMenu anchors the menu under the button the pointer came from.
func (a *App) openViewMenu(x, y float32) {
	a.viewMenu.open = true
	a.viewMenu.x, a.viewMenu.y = x, y
	if tab := a.tab(); tab != nil {
		a.viewMenu.fromTab = tab.ID
	}
}

// viewMenuOverlay draws the menu in the window-level overlay, the same
// placement machinery the grid menu uses: a 1×1 anchor at the button and a
// popover that may overhang the scroll clip.
func (a *App) viewMenuOverlay(c *ui.Context) {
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
	ui.Overlay(c, func() {
		windowW, windowH := c.Size()
		x := min(max(a.viewMenu.x, 8), windowW-8)
		y := min(max(a.viewMenu.y, titleBarHeight+toolbarHeight+4), windowH-bottomBarHeight-8)
		anchor := ui.Box(c).Key("view-menu-anchor").
			Absolute().Left(x).Top(y).Size(1, 1).PassThrough()
		open := &a.viewMenu.open
		components.Popover(c, anchor, open, func(panel ui.Element) {
			panel.Role(ui.RoleMenu).Focusable().MinWidth(220).MaxWidth(360).Padding(4).Gap(1)
			a.buildViewMenu(c, panel)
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
func (a *App) buildViewMenu(c *ui.Context, panel ui.Element) {
	a.renderMenuRows(c, panel, a.viewMenuEntries(), func() {
		a.viewMenu.open = false
	})
	// The folded menu opens from a pointer click, so the panel takes focus
	// and the arrow keys walk from there.
	a.menuFocusKeyboard(c, panel, false, true, func(_, _ bool) {}, func() { a.viewMenu.open = false })
}
