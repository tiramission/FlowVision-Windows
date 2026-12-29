package components

import (
	s "github.com/egoist/mygo/style"
)

// GlassBorder returns the hairline edge shared by glass controls.
func GlassBorder() s.Color {
	return s.LightDark(s.Palette.Border.Alpha(.55), s.Palette.Text.Alpha(.14))
}

// GlassHairline returns the lighter internal separators used inside glass
// panes, cards and menus so a rule never reads as a heavier border than the
// surface around it.
func GlassHairline() s.Color {
	return s.LightDark(s.Palette.Border.Alpha(.50), s.Palette.Text.Alpha(.10))
}

// GlassInsetHighlight is the top inner highlight that makes a translucent
// face read as a polished pane rather than a flat tinted rectangle.
func GlassInsetHighlight() s.Color {
	return s.LightDark(s.RGBA(255, 255, 255, .55), s.RGBA(255, 255, 255, .055))
}

// GlassControlColors returns the translucent face, hover, pressed and border
// colors for a control sitting on glass: the toolbar's sort select, the
// settings dialog's fields and the numeric stepper share one recipe so they
// read as the same frosted material instead of opaque chips cut out of the
// pane underneath. Each color is a LightDark pair so the recipe follows a live
// theme switch instead of freezing the branch chosen when the view was built.
func GlassControlColors() (bg, hover, pressed, border s.Color) {
	return s.LightDark(s.Palette.Surface.Alpha(.58), s.Palette.Text.Alpha(.08)),
		s.LightDark(s.Palette.Surface.Alpha(.76), s.Palette.Text.Alpha(.13)),
		s.LightDark(s.Palette.Surface.Alpha(.88), s.Palette.Text.Alpha(.18)),
		GlassBorder()
}

// GlassAccentColors returns the tinted glass face for a primary action: still
// translucent over the pane beneath, never a flat opaque accent chip, while
// keeping the accent white/dark label contrast.
func GlassAccentColors() (bg, hover, pressed, border s.Color) {
	return s.LightDark(s.Palette.Accent.Alpha(.86), s.Palette.Accent.Alpha(.76)),
		s.LightDark(s.Palette.Accent.Alpha(.94), s.Palette.Accent.Alpha(.86)),
		s.LightDark(s.Palette.Accent.Alpha(.98), s.Palette.Accent.Alpha(.92)),
		s.LightDark(s.Palette.Accent.Alpha(.55), s.Palette.Accent.Alpha(.40))
}

// GlassDangerColors is the destructive counterpart to GlassAccentColors, used
// for permanent-delete actions that should stay a tinted glass pill rather
// than a flat red block.
func GlassDangerColors() (bg, hover, pressed, border s.Color) {
	return s.LightDark(s.Palette.Danger.Alpha(.86), s.Palette.Danger.Alpha(.78)),
		s.LightDark(s.Palette.Danger.Alpha(.94), s.Palette.Danger.Alpha(.86)),
		s.LightDark(s.Palette.Danger.Alpha(.98), s.Palette.Danger.Alpha(.92)),
		s.LightDark(s.Palette.Danger.Alpha(.55), s.Palette.Danger.Alpha(.42))
}

// GlassWellColors returns the recessed tint and rim for small wells inside a
// field or card: stepper readouts, icon chips, shortcut boxes and keycaps.
func GlassWellColors() (bg, border s.Color) {
	return s.LightDark(s.Palette.Text.Alpha(.045), s.Palette.Text.Alpha(.055)),
		s.LightDark(s.Palette.Border.Alpha(.50), s.Palette.Text.Alpha(.10))
}

// GlassCardColors returns the translucent surface and hairline for content
// cards inside a glass dialog (settings groups, help sections, update notes).
// Kept lighter than an opaque Surface so the dialog's material still reads
// through the gaps and softly under the cards, while staying opaque enough to
// keep body text comfortable.
func GlassCardColors() (bg, border s.Color) {
	return s.LightDark(s.Palette.Surface.Alpha(.44), s.Palette.Surface.Alpha(.42)),
		GlassHairline()
}

// SettingsChromeColors returns the sidebar and scrolling body tints used by
// Settings. Both are light washes over the dialog's glass so the backdrop
// still reads through while the two columns keep a subtle hierarchy.
func SettingsChromeColors() (sidebar, body s.Color) {
	return s.LightDark(s.Palette.Background.Alpha(.24), s.Palette.Background.Alpha(.32)),
		s.LightDark(s.Palette.Background.Alpha(.10), s.Palette.Background.Alpha(.16))
}
