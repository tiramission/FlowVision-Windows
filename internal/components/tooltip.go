package components

import (
	"github.com/egoist/mygo/ui"
)

// Tooltip attaches a non-interactive text hint to anchor. MyGo owns the look,
// the hover delay, keyboard-focus activation, dismissal and positioning.
//
// The text also becomes the anchor's accessible description. Empty text does
// nothing. Use Popover for interactive content.
//
// The element's own Tooltip is used rather than a styled tip built here: a
// tip is made when it shows, which is not while a view is being made, and
// elements made then have no parent to go into.
func Tooltip(anchor ui.Element, text string) {
	if text == "" || !anchor.Valid() {
		return
	}
	anchor.Tooltip(text)
}
