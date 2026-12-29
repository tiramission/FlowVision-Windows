package main

import (
	"flowvision/internal/components"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// popupMenuState backs the custom glass context menu shared by the sidebar
// rows and the breadcrumb overflow button. The native MyGo menu is always
// drawn by the system and cannot wear the window's glass material, so these
// spots anchor a PopoverSignal at the row or pointer and reuse the same row
// renderer and keyboard walk as the gallery and toolbar menus.
type popupMenuState struct {
	open       bool
	x, y       float32
	entries    []gridMenuEntry
	focusFirst bool
	focusPanel bool
}

func (a *App) openPopupMenu(x, y float32, entries []gridMenuEntry, keyboard bool) {
	// One menu at a time: opening this one folds away any other floating menu.
	a.gridMenuOpen = false
	a.selectMenuOpen = false
	a.viewMenu.open = false
	a.tasksOpen = false
	a.popupMenu.open = true
	a.popupMenu.x, a.popupMenu.y = x, y
	a.popupMenu.entries = entries
	a.popupMenu.focusFirst = keyboard
	a.popupMenu.focusPanel = !keyboard
	a.refresh()
}

func (a *App) closePopupMenu() {
	a.popupMenu.open = false
	a.popupMenu.entries = nil
	a.refresh()
}

// attachSideContextMenu gives a sidebar row a secondary-click menu drawn in
// the glass popover. The empty ContextMenu claims the pointer and keyboard
// menu gestures for the row (MyGo dispatches them to elements carrying a
// context menu); the custom popover replaces the system one in OnMenuPress.
func (a *App) attachSideContextMenu(row components.Control, entries func() []gridMenuEntry) {
	el := row.Element
	el.ContextMenu(func(*ui.Menu) {})
	open := func(x, y float32, keyboard bool) {
		a.openPopupMenu(x, y, entries(), keyboard)
	}
	el.OnMenuPress(func(at ui.Point) {
		open(at.X, at.Y, false)
	})
	openKeyboard := func() {
		b := el.Bounds()
		open(b.X+8, b.Y+b.H, true)
	}
	el.OnShortcut(0, ui.KeyContextMenu, openKeyboard)
	el.OnShortcut(ui.Shift, ui.KeyF10, openKeyboard)
}

func (a *App) popupMenuOverlay() {
	c := ui.Current()
	sig := a.openSignal(&a.popupMenu.open)
	allowed := a.memo(func() bool {
		if !a.popupMenu.open {
			return false
		}
		return !(a.showSettings || a.showHelp || a.showAbout || a.updateOpen || a.errorMsg != "" ||
			a.renameOpen || a.newFolderOpen || a.confirmDeleteOpen || a.viewer.Open ||
			a.tasksOpen || a.gridMenuOpen || a.viewMenu.open || a.selectMenuOpen)
	})
	ui.Effect(func() {
		if a.popupMenu.open && !allowed.Get() {
			a.popupMenu.open = false
			a.refresh()
		}
	})
	ui.Show(allowed, func() {
		ui.Overlay(func() {
			sz := c.Size().Peek()
			windowW, windowH := sz.Width, sz.Height
			x := min(max(a.popupMenu.x, shellInset), windowW-shellInset)
			y := min(max(a.popupMenu.y, shellInset), windowH-shellInset)
			anchor := ui.Box().Key("popup-menu-anchor").
				Style(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Width(1), s.Height(1)).PassThrough(true)
			components.PopoverSignal(anchor, sig, func(panel ui.Element) {
				panel.Style(s.MinWidth(180), s.MaxWidth(360), s.Padding(4), s.Gap(1)).Role(ui.RoleMenu).Focusable()
				entries := a.popupMenu.entries
				closeMenu := func() {
					a.popupMenu.open = false
					a.popupMenu.entries = nil
					a.refresh()
				}
				a.renderMenuRows(panel, entries, closeMenu)
				a.menuFocusKeyboard(panel, a.popupMenu.focusFirst, a.popupMenu.focusPanel, func(first, panelFocus bool) {
					a.popupMenu.focusFirst, a.popupMenu.focusPanel = first, panelFocus
				}, closeMenu)
			})
		})
	})
}
