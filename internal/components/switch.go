package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SwitchOptions controls the visible label independently of the accessible name.
type SwitchOptions struct {
	// HideLabel hides the adjacent text while retaining the switch's accessible name.
	HideLabel bool
	// Compact draws a smaller switch for dense rows.
	Compact bool
}

// Switch creates a switch toggling *on, with a label. The label is also the
// accessible name. Edits are written back to the field and ask for a render.
func Switch(on *bool, label string, options ...SwitchOptions) Control {
	c := ui.Current()
	var o SwitchOptions
	if len(options) > 0 {
		o = options[0]
	}
	t := c.Theme()
	sig := BindBool(on)
	row := ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center))
	sw := ui.Switch(sig, "").Label(label)
	if o.Compact {
		sw.Style(s.AlignSelf(s.Center))
	}
	sw.OnChange(func() { CommitBool(on, sig) })
	row.Children(func() {
		_ = sw
		if !o.HideLabel && label != "" {
			ui.Text(label).Style(s.SingleLine(true), s.TextColor(s.Palette.Text))
		}
	})
	return C(row)
}
