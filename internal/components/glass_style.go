package components

import (
	s "github.com/egoist/mygo/style"
)

// GlassControlColors returns the translucent face, hover, pressed and border
// colors for a control sitting on glass: the toolbar's sort select, the
// settings dialog's fields and the numeric stepper share one recipe so they
// read as the same frosted material instead of opaque chips cut out of the
// pane underneath. Each color is a LightDark pair so the recipe follows a live
// theme switch instead of freezing the branch chosen when the view was built.
func GlassControlColors() (bg, hover, pressed, border s.Color) {
	return s.LightDark(s.Palette.Surface.Alpha(.62), s.Palette.Text.Alpha(.08)),
		s.LightDark(s.Palette.Surface.Alpha(.82), s.Palette.Text.Alpha(.13)),
		s.LightDark(s.Palette.Surface.Alpha(.92), s.Palette.Text.Alpha(.18)),
		s.LightDark(s.Palette.Border.Alpha(.55), s.Palette.Text.Alpha(.14))
}

// GlassCardColors returns the translucent surface and hairline for content
// cards inside a glass dialog (settings groups, help sections, update notes).
// Kept lighter than an opaque Surface so the dialog's material still reads
// through the gaps and softly under the cards, while staying opaque enough to
// keep body text comfortable.
func GlassCardColors() (bg, border s.Color) {
	return s.LightDark(s.Palette.Surface.Alpha(.44), s.Palette.Surface.Alpha(.42)),
		s.LightDark(s.Palette.Border.Alpha(.55), s.Palette.Text.Alpha(.12))
}

// SettingsChromeColors returns the sidebar and scrolling body tints used by
// Settings. Both are light washes over the dialog's glass so the backdrop
// still reads through while the two columns keep a subtle hierarchy.
func SettingsChromeColors() (sidebar, body s.Color) {
	return s.LightDark(s.Palette.Background.Alpha(.24), s.Palette.Background.Alpha(.32)),
		s.LightDark(s.Palette.Background.Alpha(.10), s.Palette.Background.Alpha(.16))
}
