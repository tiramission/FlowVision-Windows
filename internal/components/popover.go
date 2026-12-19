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
	PopoverSignal(anchor, sig, build)
	// A dismissal writes the signal false; the app's flag follows.
	ui.Watch(sig.Get, func(v, prev bool) {
		if v == prev || v {
			return
		}
		if *open {
			*open = false
			Touch()
		}
	})
}

// PopoverSignal is Popover with the open state as a signal the caller owns.
func PopoverSignal(anchor ui.Element, sig *ui.Signal[bool], build func(panel ui.Element)) {
	if sig == nil {
		return
	}
	ui.PopoverBase(anchor, sig, func(panel ui.Element) {
		t := ui.Current().Theme()
		panel.Style(
			s.Padding(t.Space(3)),
			s.Gap(t.Space(2)),
			s.Margin(t.Space(1), 0, 0, 0),
			s.Radius(t.Space(2)),
			s.TextColor(s.Palette.Text),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{X: 0, Y: t.Space(1), Blur: t.Space(4), Spread: 0, Color: s.RGBA(0, 0, 0, .16)}),
		).Material(glass.Glass{Tint: s.Palette.Surface.Alpha(.96)})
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
	DialogSignal(sig, func() {
		*open = false
		if closed != nil {
			closed()
		}
		// A close the app refused by opening the dialog again (a dirty draft
		// asking first) keeps the layer as it was, rather than closing and
		// pushing it anew over whatever opened in the meantime.
		if *open && !sig.Peek() {
			sig.Set(true)
		}
		Touch()
	}, build)
}

// DialogSignal is Dialog with the open state as a signal the caller owns: the
// panel is built whenever the dialog opens, and a dismissal (Escape or a press
// outside) writes the signal false, then runs closed.
func DialogSignal(sig *ui.Signal[bool], closed func(), build func(panel ui.Element)) {
	if sig == nil {
		return
	}
	// DialogBase rather than Dialog: the theme's dialog caps its panel at a
	// fixed width, which clipped wide panels such as the settings surface.
	ui.DialogBase(sig, func(backdrop, panel ui.Element) {
		t := ui.Current().Theme()
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, .32)))
		panel.Style(
			s.Padding(t.Space(5)),
			s.Gap(t.Space(3)),
			s.Radius(t.Space(3)),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{X: 0, Y: t.Space(2), Blur: t.Space(7), Spread: 0, Color: s.RGBA(0, 0, 0, .22)}),
		)
		if build != nil {
			build(panel)
		}
	})
	// The dialog sets the signal false when Escape or a press outside closes
	// it; closed runs there, after the close, and whatever it does (clearing
	// the flag) is the caller's.
	if closed != nil {
		ui.Watch(sig.Get, func(v, prev bool) {
			if v == prev || v {
				return
			}
			closed()
		})
	}
}
