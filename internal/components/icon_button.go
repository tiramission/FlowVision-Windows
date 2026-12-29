package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// IconButtonStyle selects an icon button's face.
type IconButtonStyle int

const (
	// IconButtonPlain tints a transparent face on hover and press.
	IconButtonPlain IconButtonStyle = iota
	// IconButtonToolbar raises the face, shadowed, as the chosen segment of a
	// segmented tab list is raised.
	IconButtonToolbar
	// IconButtonCompact is IconButtonPlain at a smaller square, for dense
	// rows such as a section heading.
	IconButtonCompact
)

// IconButton creates an icon-only button with an accessible label and a
// tooltip. It uses one theme-scaled square size. Applications own the label and
// handle the click with OnClick; MyGo owns its pointer, keyboard and focus
// behavior.
//
// IconButtonPlain keeps a transparent face and tints it on hover and press.
// IconButtonToolbar keeps the raised, shadowed face of ButtonToolbar, matching
// TabsSegmented's chosen segment. IconButtonCompact shrinks the plain face.
func IconButton(icon *ui.SVG, label string, style IconButtonStyle) ui.Element {
	c := ui.Current()
	t := c.Theme()
	size, glyph := max(32, t.Rem(2)), t.Rem(1.25)
	if style == IconButtonCompact {
		size, glyph = max(20, t.Rem(1.25)), t.Rem(.875)
	}
	var b ui.Element
	switch style {
	case IconButtonToolbar:
		b = Button("", ButtonToolbar).Label(label).Style(s.Width(size), s.Height(size), s.Padding(0))
		b.Children(func() {
			Icon(icon).Style(s.Width(t.Rem(1.125)), s.Height(t.Rem(1.125)))
		})
	default:
		b = ui.ButtonBase().Style(
			s.Width(size), s.Height(size), s.Radius(t.Radius),
			s.TextColor(s.Palette.TextMuted),
			// Interactive looks are style attributes now: the engine swaps them
			// in without running a binding or a paint callback.
			s.Hover(s.Background(s.Palette.Text.Alpha(0.08)), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(s.Palette.Text.Alpha(0.14)), s.TextColor(s.Palette.Text)),
		).Label(label)
		b.Children(func() {
			Icon(icon).Style(s.Width(glyph), s.Height(glyph))
		})
	}
	Tooltip(b, label)
	return b
}
