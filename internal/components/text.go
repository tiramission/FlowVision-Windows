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

// Text creates text inheriting the frame theme and parent font, size and color.
func Text(value string, options ...TextOptions) Control {
	// Editing is not used by the application; ignore the option.
	return C(ui.Text(value))
}
