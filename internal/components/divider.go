package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Hairline returns the shared separator inside glass panes and cards.
func Hairline() Control {
	return C(ui.Box().Style(
		s.Width(s.Fill), s.Height(1), s.NoShrink(true),
		s.Background(GlassHairline()),
	))
}

// Divider is the glass replacement for MyGo's opaque theme divider.
func Divider() Control { return Hairline() }
