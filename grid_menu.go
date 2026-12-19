package main

import (
	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gridMenuEntry is one row of the grid's context menu. Divider rows render
// the same hairline as the menu's separators.
type gridMenuEntry struct {
	label    string
	shortcut string
	disabled bool
	divider  bool
	// icon heads the row. A menu is scanned by column of marks first; the
	// icon gives each command a fixed shape to find before its text is read.
	icon *ui.SVG
	// checked draws the check mark a setting-style entry shows when it is on.
	checked bool
	// write marks an entry that changes files; a network tab hides those.
	write bool
	// localOnly marks an entry that hands a path to Windows. Nothing outside
	// the app can reach a remote file, so a network tab hides those too.
	localOnly bool
	// mediaOnly marks an entry that only applies to images and videos, which
	// the favourites folder collects. Showing it on a folder and then
	// refusing the click reads as a broken command.
	mediaOnly bool
	action    func()
}

// resolveGridContextAt selects the tile under a secondary click and records
// which items the menu acts on. A click in the empty area keeps the existing
// selection but opens the folder menu.
func (a *App) resolveGridContextAt(tab *Tab, layout gridLayout, x, y float32) {
	a.contextIDs = nil
	if idx, ok := layout.hit(x, y); ok {
		it := layout.Cells[idx].It
		if !tab.Selected[it.ID] {
			tab.Selected = map[string]bool{it.ID: true}
			tab.Anchor = it.ID
		}
		a.contextEmpty = false
	} else {
		a.contextEmpty = true
	}
	for id := range tab.Selected {
		a.contextIDs = append(a.contextIDs, id)
	}
}

// resolveGridContextSelection prepares the menu opened from the keyboard,
// where the current selection is the target.
func (a *App) resolveGridContextSelection(tab *Tab) {
	a.contextIDs = nil
	for id := range tab.Selected {
		a.contextIDs = append(a.contextIDs, id)
	}
	a.contextEmpty = len(tab.Selected) == 0
}

// gridMenuKeyboardAnchor places the keyboard menu beside the first selected
// tile, or at the top of the grid when nothing is selected.
func (a *App) gridMenuKeyboardAnchor(tab *Tab, layout gridLayout, bounds ui.Rect) (float32, float32) {
	for _, cell := range layout.Cells {
		if tab.Selected[cell.It.ID] {
			return bounds.X + cell.X + 8, bounds.Y + cell.Y + cell.height()/2
		}
	}
	return bounds.X + 16, bounds.Y + 20
}

func (a *App) openGridMenu(x, y float32, keyboard bool) {
	a.gridMenuOpen = true
	a.tasksOpen = false
	a.gridMenuX, a.gridMenuY = x, y
	a.gridMenuFocusFirst = keyboard
	a.gridMenuFocusPanel = !keyboard
	if tab := a.tab(); tab != nil {
		a.gridMenuTabID = tab.ID
	}
	// The menu is drawn by the next build, so ask for it.
	a.refresh()
}

// gridMenuOverlay draws the menu in the window-level overlay. Anchoring it
// to a 1×1 point at the click keeps the popover's collision handling close
// to the pointer and lets its glass material paint outside the scroll clip.
func (a *App) gridMenuOverlay() {
	c := ui.Current()
	if !a.gridMenuOpen {
		return
	}
	tab := a.tab()
	if tab == nil || tab.ID != a.gridMenuTabID {
		a.gridMenuOpen = false
		return
	}
	if a.showSettings || a.showHelp || a.showAbout || a.updateOpen || a.errorMsg != "" ||
		a.renameOpen || a.newFolderOpen || a.confirmDeleteOpen || a.viewer.Open {
		a.gridMenuOpen = false
		return
	}
	ui.Overlay(func() {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		sz := c.Size().Peek()
		windowW, windowH := sz.Width, sz.Height
		x := min(max(a.gridMenuX, 8), windowW-8)
		y := min(max(a.gridMenuY, titleBarHeight+toolbarHeight+8), windowH-bottomBarHeight-8)
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		anchor := ui.Box().Key("grid-menu-anchor").
			Style(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Width(1), s.Height(1)).PassThrough(true)
		components.Popover(anchor, &a.gridMenuOpen, func(panel ui.Element) {
			// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			panel.Style(s.MinWidth(180), s.MaxWidth(360), s.Padding(4), s.Gap(1)).Role(ui.RoleMenu).Focusable()
			a.buildGridMenu(panel)
		})
	})
}

func (a *App) buildGridMenu(panel ui.Element) {
	entries := a.gridMenuEntries()
	a.renderMenuRows(panel, entries, func() {
		a.gridMenuOpen = false
		a.gridMenuRefocus = true
		a.gridFocusHandle.Focus()
	})
	closeGrid := func() {
		a.gridMenuOpen = false
		a.gridMenuRefocus = true
		a.gridFocusHandle.Focus()
	}
	a.menuFocusKeyboard(panel, a.gridMenuFocusFirst, a.gridMenuFocusPanel, func(first, panelFocus bool) {
		a.gridMenuFocusFirst, a.gridMenuFocusPanel = first, panelFocus
	}, closeGrid)
}

// renderMenuRows paints one menu's rows. Both the grid's context menu and the
// toolbar's folded menu share it: the icon column (with a setting's check
// mark in the same slot), the label, the shortcut hint, hover and keyboard
// behaviour, and the hairline dividers.
func (a *App) renderMenuRows(panel ui.Element, entries []gridMenuEntry, closeMenu func()) {
	var rows []ui.Element
	var enabled []bool
	for _, entry := range entries {
		if entry.divider {
			// A divider with a label is a group heading: small and muted, with
			// a hairline above it separating it from the rows before. A bare
			// divider keeps the plain hairline. Neither leads the menu —
			// nothing has been separated yet.
			if entry.label != "" && len(rows) > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(4, 8, 2, 8), s.Background(s.Palette.
					Border), s.NoShrink(true))
				components.Text(entry.label).FontSize(11).FontWeight(500).
					TextColor(s.Palette.TextMuted).Padding(4, 8, 3, 8).
					SingleLine().Ellipsis("…")
				continue
			}
			if entry.label == "" && len(rows) > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(4, 8, 4, 8), s.Background(s.Palette.
					Border), s.NoShrink(true))
			}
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
			// The icon column keeps its width even when a row has no icon:
			// labels line up across the menu, and the check mark that a
			// setting row shows lives in the same slot.
			mark := ui.Box().Style(s.Width(14), s.Height(14), s.NoShrink(true)).Role(ui.RoleNone)
			switch {
			case entry.checked:
				mark.Children(func() {
					components.Icon(lucide.Check()).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
				})
			case entry.icon != nil:
				mark.Children(func() {
					// TODO(mygo 1.0): .TextColor(s.Palette.TextMuted.Alpha(.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					components.Icon(entry.icon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted.Alpha(.9)))
				})
			}
			components.Text(entry.label).Grow(1).MinWidth(0).
				SingleLine().Ellipsis("…").FontSize(13)
			if entry.shortcut != "" {
				components.Text(entry.shortcut).Shrink(0).FontSize(11.5).
					TextColor(s.Palette.TextMuted).MarginStart(16)
			}
		})
		row.OnClick(func() {
			closeMenu()
			if entry.action != nil {
				a.later(entry.action)
			}
		})
		rows = append(rows, row)
		enabled = append(enabled, !entry.disabled)
	}
	a.menuRows = rows
	a.menuEnabled = enabled
	a.menuPanel = panel
}

// menuFocusKeyboard binds the arrow-key walk and the escape close for the
// menu currently on screen. first focuses the first enabled row when the menu
// was opened from the keyboard; panelFocus puts the panel itself in the tab
// order when it was opened by pointer.
func (a *App) menuFocusKeyboard(panel ui.Element, first, panelFocus bool, remember func(first, panelFocus bool), closeMenu func()) {
	rows, enabled := a.menuRows, a.menuEnabled
	if first {
		remember(false, false)
		for i, row := range rows {
			if enabled[i] {
				row.Focus()
				break
			}
		}
	} else if panelFocus {
		remember(false, false)
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		panel.Focus()
	}

	panel.OnShortcut(0, ui.KeyDown, func() { moveGridMenuFocus(rows, enabled, 1) })
	panel.OnShortcut(0, ui.KeyUp, func() { moveGridMenuFocus(rows, enabled, -1) })
	panel.OnShortcut(0, ui.KeyHome, func() { moveGridMenuFocusTo(rows, enabled, 0, 1) })
	panel.OnShortcut(0, ui.KeyEnd, func() { moveGridMenuFocusTo(rows, enabled, len(rows)-1, -1) })
	panel.OnShortcut(0, ui.KeyEscape, closeMenu)
}

func moveGridMenuFocus(rows []ui.Element, enabled []bool, step int) {
	n := len(rows)
	if n == 0 {
		return
	}
	at := -1
	for i, row := range rows {
		if row.Focused() {
			at = i
			break
		}
	}
	if at < 0 {
		if step > 0 {
			moveGridMenuFocusTo(rows, enabled, 0, 1)
		} else {
			moveGridMenuFocusTo(rows, enabled, n-1, -1)
		}
		return
	}
	for k := 1; k <= n; k++ {
		i := ((at+step*k)%n + n) % n
		if enabled[i] {
			rows[i].Focus()
			return
		}
	}
}

func moveGridMenuFocusTo(rows []ui.Element, enabled []bool, start, step int) {
	for i := start; i >= 0 && i < len(rows); i += step {
		if enabled[i] {
			rows[i].Focus()
			return
		}
	}
}

func (a *App) gridMenuEntries() []gridMenuEntry {
	if a.contextEmpty || len(a.contextIDs) == 0 {
		t := a.tab()
		return withoutWriteEntries(a.tabReadOnly(), []gridMenuEntry{
			{label: "新建文件夹…", write: true, action: func() { a.later(a.beginNewFolder) }},
			{label: "刷新", shortcut: "F5", action: func() {
				if t != nil {
					a.later(func() { a.loadTab(t, false) })
				}
			}},
			{divider: true},
			{label: "全选", shortcut: "Ctrl+A", action: func() {
				if t != nil {
					a.later(func() {
						a.active = tabIndex(a.tabs, t)
						a.selectAll()
					})
				}
			}},
			{label: "取消选择", action: func() { a.later(a.clearSelection) }},
		})
	}

	one := a.contextOne()
	ids := append([]string(nil), a.contextIDs...)
	t := a.tab()
	entries := []gridMenuEntry{
		{label: "打开", disabled: one == nil, action: func() {
			if one != nil {
				a.later(func() { a.activateItem(one) })
			}
		}},
		{label: "在资源管理器中显示", localOnly: true, action: func() {
			a.later(func() {
				if len(ids) == 1 {
					if it, ok := items.Get(ids[0]); ok {
						_ = (AppSvc{}).Reveal(it.Path)
					}
				} else if t != nil {
					_ = (AppSvc{}).OpenFolder(t.Path)
				}
			})
		}},
		{label: "用默认应用打开", disabled: one == nil, action: func() {
			if one != nil {
				path := one.Path
				a.later(func() {
					if err := (AppSvc{}).OpenExternal(path); err != nil {
						a.showError(err.Error())
					}
				})
			}
		}},
		{label: "复制路径", disabled: one == nil, action: func() {
			if one != nil {
				path := one.Path
				a.later(func() { _ = (AppSvc{}).CopyText(path) })
			}
		}},
		{label: favoriteMenuLabel(a, ids), mediaOnly: true, action: func() {
			a.later(a.toggleItemFavorites)
		}},
		{divider: true},
		{label: "选择…", action: func() {
			a.later(func() { a.openSelectMenu() })
		}},
		{label: "重命名…", shortcut: "F2", disabled: one == nil, write: true, action: func() {
			if one != nil {
				a.later(a.beginRename)
			}
		}},
		{label: "移到回收站", shortcut: "Delete", write: true, action: func() {
			a.later(func() { a.askDelete(false) })
		}},
		{label: "永久删除", write: true, action: func() {
			a.later(func() { a.askDelete(true) })
		}},
		{divider: true},
		{label: "显示信息", disabled: one == nil || !isMediaKind(one.Kind), action: func() {
			if one != nil && isMediaKind(one.Kind) {
				a.later(func() {
					a.activateItem(one)
					a.viewerSetInfo(true)
				})
			}
		}},
	}
	return withoutInapplicableEntries(a.tabReadOnly(), !anyMedia(ids), entries)
}

// anyMedia reports whether the menu's target includes an image or a video.
func anyMedia(ids []string) bool {
	for _, id := range ids {
		if it, ok := items.Get(id); ok && isMediaKind(it.Kind) {
			return true
		}
	}
	return false
}

// favoriteMenuLabel reads "收藏" or "取消收藏" depending on what the menu is
// about to do, so the same row never needs a second click to explain itself.
func favoriteMenuLabel(a *App, ids []string) string {
	saved, media := 0, 0
	for _, id := range ids {
		it, ok := items.Get(id)
		if !ok || !isMediaKind(it.Kind) {
			continue
		}
		media++
		if a.isFavorite(it.Path) {
			saved++
		}
	}
	switch {
	case media == 0:
		return "收藏到收藏夹"
	case saved == media:
		return "移出收藏夹"
	}
	return "收藏到收藏夹"
}

// withoutWriteEntries hides the entries that change files on a read-only
// location, and the ones that would hand the path to Windows, then collapses
// the dividers they leave behind.
func withoutWriteEntries(readOnly bool, entries []gridMenuEntry) []gridMenuEntry {
	return filterGridEntries(readOnly, false, entries)
}

// withoutInapplicableEntries drops the entries a read-only location forbids and
// the ones that only apply to media when the target holds none.
func withoutInapplicableEntries(readOnly, noMedia bool, entries []gridMenuEntry) []gridMenuEntry {
	return filterGridEntries(readOnly, noMedia, entries)
}

func filterGridEntries(readOnly, noMedia bool, entries []gridMenuEntry) []gridMenuEntry {
	if !readOnly && !noMedia {
		return entries
	}
	out := entries[:0]
	for _, e := range entries {
		if readOnly && (e.write || e.localOnly) {
			continue
		}
		if noMedia && e.mediaOnly {
			continue
		}
		if e.divider && (len(out) == 0 || out[len(out)-1].divider) {
			continue
		}
		out = append(out, e)
	}
	for len(out) > 0 && out[len(out)-1].divider {
		out = out[:len(out)-1]
	}
	return out
}
