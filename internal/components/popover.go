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
	if open == nil {
		return
	}
	sig := BindBool(open)
	ui.Dialog(sig, func(panel ui.Element) {
		if build != nil {
			build(panel)
		}
	})
}
