package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ButtonVariant selects a button's visual weight.
type ButtonVariant int

const (
	// ButtonPrimary is the accent-filled main action.
	ButtonPrimary ButtonVariant = iota
	// ButtonSecondary is a bordered action with a subtle text-tinted fill.
	ButtonSecondary
	// ButtonOutline is the bordered quiet action.
	ButtonOutline
	// ButtonGhost is the borderless quiet action.
	ButtonGhost
	// ButtonLink is inline text with an underline on hover.
	ButtonLink
	// ButtonToolbar is a raised toolbar control whose capsule and shadow match
	// the chosen segment of a segmented tab list, with a hairline edge that
	// keeps it readable outside a track.
	ButtonToolbar
)

// Button creates a labeled button in the shared style with a single standard
// size. Give it children with Children and an empty label. The label is also
// the accessible name. ButtonLink uses text height without padding or a
// background and supports RichText composition; its children must be text.
func Button(label string, variant ButtonVariant) ui.Element {
	if variant == ButtonLink {
		return dimmed(ui.Link(label, ""))
	}
	return styleButton(ui.ButtonBase(), variant, label)
}

// styleButton gives a button base, such as one a MyGo part provides, the face
// of a non-link variant. Interactive looks are style attributes now, so the
// hover and press faces swap in without a per-frame callback.
func styleButton(b ui.Element, variant ButtonVariant, label string) ui.Element {
	c := ui.Current()
	t := c.Theme()
	b.Style(
		s.Padding(t.Space(1.25), t.Space(3)),
		s.TextColor(s.Palette.Text),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
	if label != "" {
		b.Label(label)
		b.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
	} else {
		b.Style(s.MinWidth(t.Space(7)))
	}
	var bg, hover, pressed, fg, border s.Color
	bg, hover, pressed, fg, border = s.Palette.Surface, s.Palette.SurfaceHover, s.Palette.SurfacePressed, s.Palette.Text, s.Palette.Border
	// Slightly rounder than the original 6 DIP control corner so buttons match
	// the 16 DIP glass bars and the floating pills inside them.
	radius := t.Space(2)
	var shadow s.Color
	switch variant {
	case ButtonPrimary:
		bg, hover, pressed, fg = s.Palette.Accent, s.Palette.AccentHover, s.Palette.AccentPressed, s.Palette.AccentText
		border = bg
	case ButtonSecondary:
		// Secondary buttons appear on solid settings cards and on glass
		// dialogs/popovers alike. A translucent face plus text-tint hover reads
		// as a frosted pill on glass and collapses to the old grey face on a
		// solid card.
		if t.Dark {
			bg, hover, pressed = s.Palette.Text.Alpha(.065), s.Palette.Text.Alpha(.11), s.Palette.Text.Alpha(.16)
			border = s.Palette.Text.Alpha(.14)
		} else {
			bg, hover, pressed = s.Palette.Surface.Alpha(.74), s.Palette.Text.Alpha(.06), s.Palette.Text.Alpha(.11)
			border = s.Palette.Border
		}
		fg = s.Palette.Text
	case ButtonOutline:
		bg, border = s.Color{}, s.Palette.Border
		hover, pressed = s.Palette.Text.Alpha(.06), s.Palette.Text.Alpha(.10)
	case ButtonGhost:
		bg, border = s.Color{}, s.Color{}
		hover, pressed = s.Palette.Text.Alpha(.06), s.Palette.Text.Alpha(.10)
	case ButtonToolbar:
		bg, hover, pressed, shadow = toolbarFace(t)
		fg, border, radius = s.Palette.Text, s.Palette.Border.Alpha(0.8), t.Space(20)
	}
	b.Style(
		s.Radius(radius),
		s.Background(bg),
		s.TextColor(fg),
		s.BorderWidth(1),
		s.BorderColor(border),
		s.Hover(s.Background(hover)),
		s.Pressed(s.Background(pressed)),
	)
	if variant == ButtonToolbar {
		b.Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: shadow.Alpha(0.5)}))
	}
	return b
}
