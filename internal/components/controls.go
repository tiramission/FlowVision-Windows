package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dimmed fades a control that is disabled. Disabled is a style attribute now,
// so the fade follows it without a query.
func dimmed(e ui.Element) ui.Element {
	e.Style(s.Disabled(s.Opacity(0.45)))
	return e
}
