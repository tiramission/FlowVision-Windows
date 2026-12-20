package components

import (
	"github.com/egoist/mygo/ui"
)

// Menu is a menu being filled: a thin alias over MyGo's own menu, so callers
// keep the Item(...) shape they had.
//
// A menu's build runs when the menu opens, so an item's action belongs on the
// item itself (OnClick): a flag set as the item is chosen would never be read
// by the build that would act on it.
type Menu struct {
	ui *ui.Menu
}

// MenuItem is one row of a Menu.
type MenuItem struct {
	it *ui.MenuItem
}

// OnClick runs fn when the item is chosen, after the menu closed.
func (m *MenuItem) OnClick(fn func()) *MenuItem {
	if m.it != nil && fn != nil {
		m.it.OnClick(fn)
	}
	return m
}

// Disabled grays the item out.
func (m *MenuItem) Disabled(v bool) *MenuItem {
	if m.it != nil {
		m.it.Disabled(v)
	}
	return m
}

// Checked marks the item with a check mark.
func (m *MenuItem) Checked(v bool) *MenuItem {
	if m.it != nil {
		m.it.Checked(v)
	}
	return m
}

// Danger draws the item in the danger color, for what cannot be undone.
func (m *MenuItem) Danger() *MenuItem {
	if m.it != nil {
		m.it.Danger()
	}
	return m
}

// Item adds a labeled item.
func (m *Menu) Item(label string) *MenuItem {
	if m.ui == nil {
		return &MenuItem{}
	}
	return &MenuItem{it: m.ui.Item(label)}
}

// Separator draws a hairline between groups.
func (m *Menu) Separator() {
	if m.ui != nil {
		m.ui.Separator()
	}
}

// Group adds a labeled submenu built by fn.
func (m *Menu) Group(label string, fn func(m *Menu)) {
	if m.ui == nil {
		return
	}
	m.ui.Submenu(label, func(sub *ui.Menu) { fn(&Menu{ui: sub}) })
}

// ContextMenu gives target a right-click menu built by fn.
func ContextMenu(target ui.Element, fn func(m *Menu)) {
	target.ContextMenu(func(m *ui.Menu) { fn(&Menu{ui: m}) })
}

// MenuButton opens a menu below button when it is clicked.
func MenuButton(button ui.Element, fn func(m *Menu)) {
	ui.MenuButton("", func(m *ui.Menu) { fn(&Menu{ui: m}) })
}
