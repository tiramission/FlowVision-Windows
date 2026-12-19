package components

import (
	"github.com/egoist/mygo/ui"
)

// Menu is a menu being filled: a thin alias over MyGo's own menu, so callers
// keep the Item(...).Chosen() shape they had.
type Menu struct {
	ui *ui.Menu
}

// MenuItem is one row of a Menu.
type MenuItem struct {
	it      *ui.MenuItem
	chosen  *bool
	onClick func()
}

// Chosen reports whether the item was clicked, once.
func (m *MenuItem) Chosen() bool {
	v := m.chosen != nil && *m.chosen
	if m.chosen != nil {
		*m.chosen = false
	}
	return v
}

// Disabled grays the item out.
func (m *MenuItem) Disabled(v bool) *MenuItem {
	if m.it != nil {
		m.it.Disabled(v)
	}
	return m
}

// Item adds a labeled item.
func (m *Menu) Item(label string) *MenuItem {
	mi := &MenuItem{chosen: new(bool)}
	mi.it = m.ui.Item(label)
	mi.it.OnClick(func() {
		*mi.chosen = true
		if mi.onClick != nil {
			mi.onClick()
		}
	})
	return mi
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
