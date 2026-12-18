package components

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Tooltip attaches a non-interactive text hint to anchor, built in the same
// pass as the anchor. MyGo owns hover delay, keyboard-focus activation,
// dismissal and positioning above the anchor (or below when space is limited).
//
// The text also becomes the anchor's accessible description. Empty text does
// nothing. Use Popover for interactive content.
func Tooltip(anchor ui.Element, text string) {
	if text == "" || !anchor.Valid() {
		return
	}
	c := ui.Current()
	t := c.Theme()
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		tip.Style(
			s.MaxWidth(t.Space(80)),
			s.Padding(t.Space(1.5), t.Space(2)),
			s.Radius(t.Radius),
			s.TextColor(s.Palette.Background),
			s.FontSize(t.FontSize-1),
			s.Shadow(s.BoxShadow{X: 0, Y: t.Space(.5), Blur: t.Space(2), Spread: 0, Color: s.RGBA(0, 0, 0, .14)}),
		).Material(glass.Glass{Style: glass.Clear, Tint: s.Palette.Text})
		tip.Children(func() { Text(text) })
	})
}
