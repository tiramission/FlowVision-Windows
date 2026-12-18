package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolbarFace is the raised capsule of a chosen segment and of a toolbar button.
func toolbarFace(t *ui.Theme) (face, hover, pressed, shadow s.Color) {
	if t.Dark {
		return t.SurfaceHover, t.SurfaceHover.Mix(t.Text, 0.08), t.SurfacePressed, s.RGBA(0, 0, 0, 0.4)
	}
	return t.Surface, t.SurfaceHover, t.SurfacePressed, s.RGBA(0, 0, 0, 0.14)
}

// toolbarTrack returns the recessed track behind a segmented tab list: the
// foreground color at low opacity, so it recesses whatever surface it sits on.
func toolbarTrack(t *ui.Theme) s.Color {
	if t.Dark {
		return s.RGBA(0, 0, 0, 0.28)
	}
	return s.RGBA(0, 0, 0, 0.045)
}

// dimmed fades a control that is disabled. Disabled is a style attribute now,
// so the fade follows it without a query.
func dimmed(e ui.Element) ui.Element {
	e.Style(s.Disabled(s.Opacity(0.45)))
	return e
}
