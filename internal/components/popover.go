package components

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Popover builds a non-modal panel anchored below anchor, flipping above it
// when needed. open is an application-owned flag: the panel writes false back
// when it dismisses itself, so the app keeps its plain-field habit.
func Popover(anchor ui.Element, open *bool, build func(panel ui.Element)) {
	if open == nil {
		return
	}
	sig := BindBool(open)
	ui.PopoverBase(anchor, sig, func(panel ui.Element) {
		panel.Style(
			s.Padding(ui.Current().Theme().Space(4)),
			s.Gap(ui.Current().Theme().Space(3)),
			s.Margin(ui.Current().Theme().Space(1), 0, 0, 0),
			s.Radius(ui.Current().Theme().Radius*1.5),
			s.TextColor(s.Palette.Text),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{X: 0, Y: ui.Current().Theme().Space(1), Blur: ui.Current().Theme().Space(4), Spread: 0, Color: s.RGBA(0, 0, 0, .14)}),
		).Material(glass.Glass{Tint: s.Palette.Background.Alpha(.92)})
		if build != nil {
			build(panel)
		}
	})
}

// Dialog shows a modal panel over the dimmed window while *open is true.
// The panel dismisses itself by writing false back to the flag.
func Dialog(open *bool, build func(panel ui.Element)) {
	DialogOnClose(open, nil, build)
}

// DialogOnClose is Dialog that calls closed when the dialog closes itself, as
// Escape or a press outside does, before the app's flag is written.
func DialogOnClose(open *bool, closed func(), build func(panel ui.Element)) {
	if open == nil {
		return
	}
	sig := BindBool(open)
	ui.Dialog(sig, func(panel ui.Element) {
		if build != nil {
			build(panel)
		}
	})
	// The dialog sets the signal false when Escape or a press outside closes
	// it; the app's flag follows, so its own check for "closed" sees it. A
	// Watch rather than a read: the close happens in a handler, after this
	// build.
	// The app's flag is the truth until the dialog closes itself: only then is
	// the signal ahead of it. A rebuild makes a new Watch whose first value is
	// the signal's current one, which must not overwrite a flag the app set
	// afterwards, so the write is one-way from the close.
	ui.Watch(sig.Get, func(v, prev bool) {
		if v == prev || v {
			return
		}
		*open = false
		if closed != nil {
			closed()
		}
		Touch()
	})
}
