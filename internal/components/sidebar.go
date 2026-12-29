package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Sidebar creates a transparent column of sections.
func Sidebar() Control {
	c := ui.Current()
	t := c.Theme()
	return C(ui.Column().Style(
		s.Width(s.Fill), s.MinWidth(0),
		s.Padding(0, t.Space(3), t.Space(3), t.Space(3)),
		s.Gap(t.Space(3)),
	))
}

// SidebarSection builds a muted heading followed by application-owned items.
func SidebarSection(label string, fn func()) Control {
	return SidebarSectionWithActions(label, nil, fn)
}

// SidebarSectionWithActions is a SidebarSection whose heading ends in
// application-built controls, such as an add button.
func SidebarSectionWithActions(label string, actions func(), fn func()) Control {
	c := ui.Current()
	t := c.Theme()
	section := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(t.Space(1)))
	section.Children(func() {
		heading := func() Control {
			return Text(label).
				FontSize(t.Rem(.8)).Bold().TextColor(s.Palette.TextMuted).
				Padding(t.Space(1), t.Space(2), t.Space(1), t.Space(2))
		}
		if actions == nil {
			heading()
		} else {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(t.Space(1))).Children(func() {
				heading().Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
				actions()
			})
		}
		if fn != nil {
			fn()
		}
	})
	return C(section)
}

// SidebarItemWithLeading creates a navigation row with an application-built
// leading slot. The caller owns selection, the click and the hover face.
func SidebarItemWithLeading(label string, selected bool, leading func(size float32)) Control {
	c := ui.Current()
	t := c.Theme()
	// Width(Fill) with NoShrink: ButtonBase's own row is NoShrink, which inside
	// a For group collapsed the row to zero width — the label had nowhere to
	// draw and the row could not be clicked.
	row := ui.ButtonBase().Style(
		s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(t.Space(7)),
		s.Padding(0, t.Space(2)), s.Radius(t.Space(1.5)),
		s.Align(s.Center), s.Justify(s.Start), s.Gap(t.Space(2)),
		s.Background(s.Transparent), s.TextColor(s.Palette.Text),
		// The sidebar is a glass pane in the experimental shell, so hover and
		// press faces are translucent text tints rather than opaque surfaces:
		// the backdrop and the tinted glass stay visible underneath.
		s.Hover(s.Background(s.Palette.Text.Alpha(.055))),
		s.Pressed(s.Background(s.Palette.Text.Alpha(.10))),
	)
	if selected {
		row.Style(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent))
	}
	row.Label(label)
	row.Children(func() {
		if leading != nil {
			leading(t.Rem(1))
		}
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(t.Rem(.9)))
	})
	return C(row)
}

// SidebarItem creates a navigation button with an optional accent icon.
func SidebarItem(label string, icon *ui.SVG, selected bool) Control {
	return SidebarItemWithLeading(label, selected, func(size float32) {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(s.Palette.Accent))
		}
	})
}

// SidebarImageItem is a SidebarItem led by an image.
func SidebarImageItem(label string, image ui.ImageSource, selected bool) Control {
	return SidebarItemWithLeading(label, selected, func(size float32) {
		ui.ImageSize(image)
	})
}

// SidebarItemWithSlots adds a trailing slot.
func SidebarItemWithSlots(label string, selected bool, leading, trailing func(size float32)) Control {
	row := SidebarItemWithLeading(label, selected, leading)
	if trailing != nil {
		row.Element.Children(func() { trailing(ui.Current().Theme().Rem(1)) })
	}
	return row
}
