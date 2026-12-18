package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NumberInputControl keeps the element for chaining.
type NumberInputControl struct {
	Control
}

// NumberInputOptions configures NumberInput's appearance.
type NumberInputOptions struct {
	LeadingText string
	LeadingIcon *ui.SVG
	HideStepper bool
}

// NumberInput creates a numeric field editing *value between lo and hi,
// stepping by step. Edits are written back and ask for a render.
func NumberInput(value *float64, lo, hi, step float64, options ...NumberInputOptions) *NumberInputControl {
	c := ui.Current()
	t := c.Theme()
	sig := BindFloat(value)
	e := ui.NumberInput(sig, lo, hi, step).Style(
		s.Width(t.Space(32)), s.Padding(t.Space(1.5), t.Space(2.5)),
		s.Radius(t.Radius), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	return &NumberInputControl{Control: C(e)}
}
