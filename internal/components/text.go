package components

import (
	"github.com/egoist/mygo/ui"
)

// TextOptions selects editing behavior without adding input decoration.
type TextOptions struct {
	// Editable binds single-line editing to an application-owned pointer via a
	// signal bridge. Nil keeps display text.
	Editable *string
}

// Text creates text inheriting the frame theme and parent font, size and
// color. value is a string, or a function, signal or memo giving one, which
// the text then follows.
func Text[V ui.StringValue](value V, options ...TextOptions) Control {
	// Editing is not used by the application; ignore the option.
	return C(ui.Text(value))
}
