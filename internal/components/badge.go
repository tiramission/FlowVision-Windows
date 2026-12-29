package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BadgeTone selects a badge's status color.
type BadgeTone int

const (
	// BadgeNeutral is the bordered surface face.
	BadgeNeutral BadgeTone = iota
	// BadgeAccent tints the badge with the theme accent.
	BadgeAccent
	// BadgeSuccess tints the badge with the theme success color.
	BadgeSuccess
	// BadgeWarning tints the badge with the theme warning color.
	BadgeWarning
	// BadgeDanger tints the badge with the theme danger color.
	BadgeDanger
)

// BadgeOptions selects a badge's tone and optional leading icon.
type BadgeOptions struct {
	Tone BadgeTone
	// Icon is decorative; the text must state the status on its own.
	Icon *ui.SVG
}

// Badge creates a compact, non-interactive status label. text is a string, or
// a function, signal or memo giving one, which the label then follows.
func Badge[V ui.StringValue](text V, options ...BadgeOptions) Control {
	c := ui.Current()
	if len(options) > 1 {
		panic("components.Badge: at most one options value")
	}
	var o BadgeOptions
	if len(options) == 1 {
		o = options[0]
	}
	t := c.Theme()
	size := t.Rem(.85)
	bg, fg, border := badgeColors(t, o.Tone)
	b := ui.Row().Style(
		s.Align(s.Center),
		s.Gap(t.Space(1)),
		s.AlignSelf(s.Start),
		s.NoShrink(true),
		s.Overflow(s.Clip),
		s.FontSize(size),
		s.FontWeight(500),
		s.Padding(t.Space(.5), t.Space(2)),
		s.Radius(t.Space(3)),
		s.Background(bg),
		s.TextColor(fg),
		s.BorderWidth(1),
		s.BorderColor(border),
	)
	b.Children(func() {
		if o.Icon != nil {
			ui.Icon(o.Icon).Style(s.Width(size), s.Height(size), s.NoShrink(true))
		}
		ui.Text(text).Style(s.SingleLine(true)).Unselectable()
	})
	return C(b)
}

// badgeColors returns the background, text and border colors of a tone. The
// fills are translucent tints so a badge sits naturally on a glass status bar
// as well as on a solid settings card: the pane underneath supplies the base
// color instead of the badge painting an opaque chip.
func badgeColors(t *ui.Theme, tone BadgeTone) (bg, fg, border s.Color) {
	var tint s.Color
	switch tone {
	case BadgeAccent:
		tint = t.Accent
	case BadgeSuccess:
		tint = t.Success
	case BadgeWarning:
		tint = t.Warning
	case BadgeDanger:
		tint = t.Danger
	default:
		return t.Text.Alpha(.045), t.Text, t.Text.Alpha(.12)
	}
	return tint.Alpha(.13), tint.Mix(t.Text, .3), tint.Alpha(.28)
}
