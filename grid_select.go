package main

import (
	"flowvision/internal/components"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The grid's context menu is where multi-select lives. A plain click selects
// one tile and nothing else, so the waterfall never grows a selection bar the
// user did not ask for; picking several photos is an explicit menu action.
// This popover is the submenu behind that action, with the same keyboard
// handling as the main menu: arrows move, Escape backs out one level.

func (a *App) openSelectMenu() {
	a.gridMenuOpen = false
	if a.gridMenuX <= 0 && a.gridMenuY <= 0 {
		// Opened without a click position (keyboard path): put it in the
		// content area instead of at the window's origin.
		a.gridMenuX, a.gridMenuY = 320, titleBarHeight+toolbarHeight+80
	}
	a.selectMenuOpen = true
	a.selectMenuFocusFirst = true
	if t := a.tab(); t != nil {
		a.selectMenuTabID = t.ID
	}
}

// selectMenuOverlay draws the selection popover above the grid menu's anchor,
// so opening it from the menu feels like the menu folded into a submenu rather
// than a second, unrelated panel.
func (a *App) selectMenuOverlay() {
	c := ui.Current()
	if !a.selectMenuOpen {
		return
	}
	tab := a.tab()
	if tab == nil || tab.ID != a.selectMenuTabID {
		a.selectMenuOpen = false
		return
	}
	if a.showSettings || a.showHelp || a.showAbout || a.updateOpen || a.errorMsg != "" ||
		a.renameOpen || a.newFolderOpen || a.confirmDeleteOpen || a.viewer.Open {
		a.selectMenuOpen = false
		return
	}
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		sz := c.Size().Peek()
		windowW, windowH := sz.Width, sz.Height
		// Anchor inside the content area, not at the raw click: the popover
		// clamps itself to the window, and a click near the sidebar edge used
		// to lay the menu over the sidebar instead of over the photos.
		left := a.sidebarLayoutWidth(windowW) + 24
		x := min(max(a.gridMenuX, left), windowW-8)
		y := min(max(a.gridMenuY, titleBarHeight+toolbarHeight+8), windowH-bottomBarHeight-8)
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		anchor := ui.Box().Key("select-menu-anchor").
			Style(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Width(1), s.Height(1)).PassThrough(true)
		components.Popover(anchor, &a.selectMenuOpen, func(panel ui.Element) {
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			panel.Style(s.MinWidth(200), s.MaxWidth(300), s.Padding(4), s.Gap(1)).Role(ui.RoleMenu).Focusable()
			a.buildSelectMenu(panel, tab)
		})
	})
}

// selectMenuEntries lists the selection actions. They are built from the tab
// rather than from the context menu's ids: the point of this menu is to change
// the selection, so it acts on the folder, not on what was clicked.
func (a *App) selectMenuEntries(tab *Tab) []gridMenuEntry {
	one := tab.selectedOne()
	if one == nil && tab.Anchor != "" {
		one = tab.byID(tab.Anchor)
	}
	hasAnchor := one != nil
	images, videos, folders := 0, 0, 0
	for _, it := range tab.Items {
		switch it.Kind {
		case "image":
			images++
		case "video":
			videos++
		case "folder":
			folders++
		}
	}
	label := func(name string, n int) string {
		if n == 0 {
			return name
		}
		return name + " (" + itoaCount(n) + ")"
	}
	enterLabel := "进入多选"
	if tab.MultiSelect {
		enterLabel = "退出多选（保留选中）"
	}
	return []gridMenuEntry{
		{label: enterLabel, shortcut: "Ctrl+M", action: func() {
			if tab.MultiSelect {
				a.setMultiSelect(false)
				return
			}
			a.setMultiSelect(true)
		}},
		{divider: true},
		{label: "全选", shortcut: "Ctrl+A", action: func() { a.selectAll() }},
		{label: label("选择全部图片", images), disabled: images == 0, action: func() {
			a.selectKind("image")
		}},
		{label: label("选择全部视频", videos), disabled: videos == 0, action: func() {
			a.selectKind("video")
		}},
		{label: label("选择全部文件夹", folders), disabled: folders == 0, action: func() {
			a.selectKind("folder")
		}},
		{label: "选择同类（与当前项相同）", disabled: !hasAnchor, action: func() { a.selectSameKind() }},
		{label: "反向选择", disabled: len(tab.Items) == 0, action: func() { a.invertSelection() }},
		{divider: true},
		{label: "取消选择", shortcut: "Esc", action: func() { a.exitMultiSelect() }},
	}
}

// selectKind selects every visible item of one kind.
func (a *App) selectKind(kind string) {
	t := a.tab()
	if t == nil {
		return
	}
	t.Selected = map[string]bool{}
	for _, it := range t.Items {
		if it.Kind == kind {
			t.Selected[it.ID] = true
		}
	}
	t.MultiSelect = true
	if len(t.Items) > 0 {
		t.Anchor = t.Items[0].ID
	}
	a.refresh()
}

func (a *App) buildSelectMenu(panel ui.Element, tab *Tab) {
	entries := a.selectMenuEntries(tab)
	var rows []ui.Element
	var enabled []bool
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, entry := range entries {
		if entry.divider {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(4, 8, 4, 8), s.Background(s.Palette.
				Border), s.NoShrink(true))
			continue
		}
		row := ui.ButtonBase().Label(entry.label).Disabled(entry.disabled).
			Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(6, 8), s.Radius(6), s.Justify(s.Start), s.Align(s.Center), s.Gap(8), s.Background(s.Transparent), s.TextColor(s.Palette.
				Text))
		row.Role(ui.RoleMenuItem)
		row.Style(
			s.Hover(s.Background(s.Palette.Text.Alpha(.05))),
			s.Focused(s.Background(s.Palette.Text.Alpha(.05))),
		)
		if entry.disabled {
			row.Style(s.TextColor(s.Palette.TextMuted))
		}
		row.Children(func() {
			components.Text(entry.label).Grow(1).MinWidth(0).
				SingleLine().Ellipsis("…").FontSize(13)
			if entry.shortcut != "" {
				components.Text(entry.shortcut).Shrink(0).FontSize(11.5).
					TextColor(s.Palette.TextMuted).MarginStart(16)
			}
		})
		// TODO(mygo 1.0): this handler changes a.selectMenuOpen, a.gridMenuRefocus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			a.selectMenuOpen = false
			a.gridMenuRefocus = true
			a.gridFocusHandle.Focus()
			if entry.action != nil {
				a.later(entry.action)
			}
		})
		rows = append(rows, row)
		enabled = append(enabled, !entry.disabled)
	}

	if a.selectMenuFocusFirst {
		a.selectMenuFocusFirst = false
		for i, row := range rows {
			if enabled[i] {
				row.Focus()
				break
			}
		}
	}

	panel.OnShortcut(0, ui.KeyDown, func() { moveGridMenuFocus(rows, enabled, 1) })
	panel.OnShortcut(0, ui.KeyUp, func() { moveGridMenuFocus(rows, enabled, -1) })
	panel.OnShortcut(0, ui.KeyHome, func() { moveGridMenuFocusTo(rows, enabled, 0, 1) })
	panel.OnShortcut(0, ui.KeyEnd, func() { moveGridMenuFocusTo(rows, enabled, len(rows)-1, -1) })
	// Escape backs out to the grid menu it came from, which is one level up
	// rather than a jump to the grid.
	panel.OnShortcut(0, ui.KeyEscape, func() {
		a.selectMenuOpen = false
		a.reopenGridMenu()
	})
}

// reopenGridMenu restores the folder menu at the same anchor.
func (a *App) reopenGridMenu() {
	a.gridMenuOpen = true
	a.gridMenuFocusFirst = true
	a.gridMenuFocusPanel = false
}

// itoaCount formats a count without pulling strconv into the UI layer.
func itoaCount(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	digits := make([]byte, 0, 6)
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
