package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// FloatingButtonGroupVariant selects the group's face.
type FloatingButtonGroupVariant int

const (
	// FloatingButtonGroupMuted sits on the window surface.
	FloatingButtonGroupMuted FloatingButtonGroupVariant = iota
	// FloatingButtonGroupRaised lifts the group on a shadowed face.
	FloatingButtonGroupRaised
	// FloatingButtonGroupGlass leaves the face transparent for a glass.Group
	// pane around it; the glass container paints the surface behind it.
	FloatingButtonGroupGlass
)

// FloatingButtonGroupItem is one button of a group. Separator draws a hairline
// instead, and ID names the button Clicked reports.
type FloatingButtonGroupItem struct {
	ID       string
	Label    string
	Icon     func() *ui.SVG
	IconOnly bool
	Disabled bool
	Shortcut string
	// ReserveLabels is unused; kept so callers compile.
	ReserveLabels []string
	Separator     bool
}

// FloatingButtonGroupControl reports the button chosen since the last frame.
type FloatingButtonGroupControl struct {
	Control
	// OnChoose runs with the ID of the button clicked, in the handler that
	// clicked it: a group whose actions are commands wants them run there, not
	// read back after a rebuild.
	OnChoose func(id string)
}

// FloatingButtonGroup creates a bar of icon buttons with an accessible label.
func FloatingButtonGroup(label string, variant FloatingButtonGroupVariant, orientation ui.Orientation, items []FloatingButtonGroupItem) *FloatingButtonGroupControl {
	c := ui.Current()
	t := c.Theme()
	g := &FloatingButtonGroupControl{}
	bg, _, _, border := GlassControlColors()
	radius := t.Space(2.5)
	var shadow s.Attr
	switch variant {
	case FloatingButtonGroupRaised:
		bg = s.LightDark(s.Palette.Surface.Alpha(.78), s.Palette.Text.Alpha(.11))
		shadow = s.Shadow(s.BoxShadow{X: 0, Y: t.Space(.5), Blur: t.Space(2), Spread: 0, Color: s.RGBA(0, 0, 0, .16)})
	case FloatingButtonGroupGlass:
		bg, border = s.Transparent, s.Transparent
		radius = t.Space(4.5)
	}
	bar := ui.Row().Style(
		s.Align(s.Center), s.Gap(t.Space(.5)),
		s.Padding(t.Space(.75)), s.Radius(radius),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border), shadow,
	).Role(ui.RoleGroup).Label(label)
	if orientation == ui.Vertical {
		bar.Style(s.Direction(s.Vertical))
	}
	bar.Children(func() {
		for _, it := range items {
			if it.Separator {
				ui.Box().Style(s.Width(1), s.Height(t.Space(4)), s.Margin(0, t.Space(.5)), s.Background(GlassHairline()))
				continue
			}
			it := it
			btn := ui.ButtonBase().Style(
				s.Width(t.Space(7)), s.Height(t.Space(7)), s.Radius(t.Space(1.5)),
				s.Align(s.Center), s.Justify(s.Center),
				s.TextColor(s.Palette.Text),
				s.Hover(s.Background(s.Palette.Text.Alpha(.06))),
				s.Pressed(s.Background(s.Palette.Text.Alpha(.12))),
			).Label(it.Label)
			if it.Disabled {
				btn.Disabled(true)
			}
			btn.Children(func() {
				if it.Icon != nil {
					ui.Icon(it.Icon()).Style(s.Width(t.Space(4)), s.Height(t.Space(4)))
				} else {
					ui.Text(it.Label).Style(s.FontSize(t.Rem(.85)))
				}
			})
			if it.Shortcut != "" {
				btn.Tooltip(it.Label + " (" + it.Shortcut + ")")
			} else {
				btn.Tooltip(it.Label)
			}
			btn.OnClick(func() {
				if g.OnChoose != nil {
					g.OnChoose(it.ID)
				}
				Touch()
			})
		}
	})
	g.Element = bar
	return g
}
