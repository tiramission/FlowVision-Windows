package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TextBoxOptions configures TextBox editing behavior and appearance.
type TextBoxOptions struct {
	// Multiline accepts line breaks; the default is a single-line input.
	Multiline bool
	// ReadOnly allows focus, selection and copying, but not editing.
	ReadOnly bool
	// LeadingIcon is an optional decorative SVG, for example lucide.Search().
	LeadingIcon *ui.SVG
	// LeadingText is a non-editable prefix inside the field.
	LeadingText string
}

// TextBox creates a text input editing *value. Edits are written back to the
// field and ask for a render.
func TextBox(value *string, options TextBoxOptions) *TextBoxControl {
	c := ui.Current()
	t := c.Theme()
	sig := BindString(value)
	box := &TextBoxControl{field: value, sig: sig}
	// Inputs sit on glass dialogs, glass popovers and glass cards alike. The
	// same frosted face, hover wash and accent focus rim as the other glass
	// controls keeps every field in one material instead of opaque boxes cut
	// out of the pane underneath.
	bg, hover, _, border := GlassControlColors()
	box.Element = ui.Row().Style(
		s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(t.Space(1.5)),
		s.Padding(t.Space(1), t.Space(2.5)), s.Radius(t.Space(1.5)),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Hover(s.Background(hover), s.BorderColor(s.LightDark(s.Palette.Border.Alpha(.75), s.Palette.Text.Alpha(.22)))),
		s.FocusWithin(s.Background(hover), s.BorderColor(s.Palette.Accent)),
		s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 0, Color: GlassInsetHighlight(), Inset: true}),
	)
	box.Element.Children(func() {
		if options.LeadingIcon != nil {
			ui.Icon(options.LeadingIcon).Style(s.Width(t.Space(3.5)), s.Height(t.Space(3.5)), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
		}
		if options.LeadingText != "" {
			ui.Text(options.LeadingText).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		}
		if options.Multiline {
			area := ui.TextArea(sig)
			if options.ReadOnly {
				area.ReadOnly(true)
			}
			area.OnChange(func() { CommitString(value, sig) })
			box.area = area
			// Style the widget itself, not a copy of its embedded Element: the
			// copy would be a second handle to the same node and the Ref below
			// would not reach the editor.
			area.Style(s.Grow(1), s.MinWidth(0), inputBare(t))
			box.input = area.Element
			return
		}
		in := ui.TextInput(sig)
		if options.ReadOnly {
			in.ReadOnly(true)
		}
		in.OnChange(func() { CommitString(value, sig) })
		in.OnSubmit(func() {
			CommitString(value, sig)
			if box.submit != nil {
				box.submit()
			}
		})
		box.in = in
		in.Style(s.Grow(1), s.MinWidth(0), inputBare(t))
		box.input = in.Element
	})
	return box
}

// inputBare strips the widget's own field face: the row around it draws the
// border, so the editor inside carries no box of its own.
func inputBare(t *ui.Theme) s.Attr {
	return s.Of(
		s.Padding(0), s.MinHeight(t.Space(4)), s.Background(s.Transparent),
		s.BorderWidth(0), s.Radius(0),
	)
}

// TextBoxControl keeps the input so callers can chain input-only setters.
type TextBoxControl struct {
	Control
	field  *string
	sig    *ui.Signal[string]
	input  ui.Element
	in     *ui.TextInputElement
	area   *ui.TextAreaElement
	submit func()
}

// Style styles the row around the field, keeping the TextBoxControl type so
// the later Ref and Focus reach the input.
func (b *TextBoxControl) Style(attrs ...s.Attr) *TextBoxControl {
	b.Control = b.Control.Style(attrs...)
	return b
}

// Label names the field for assistive technology.
func (b *TextBoxControl) Label(v string) *TextBoxControl {
	if b.input.Valid() {
		b.input.Label(v)
	}
	return b
}

// AutoFocus puts the keyboard in the field as the view first shows it.
func (b *TextBoxControl) AutoFocus() *TextBoxControl {
	if b.input.Valid() {
		b.input.AutoFocus()
	}
	return b
}

// Ref keeps the editable element, not the row around it, so Focus and the
// text selection calls reach the input itself.
func (b *TextBoxControl) Ref(p *ui.Element) *TextBoxControl {
	if b.input.Valid() {
		b.input.Ref(p)
	}
	return b
}

// Focus puts the keyboard in the field.
func (b *TextBoxControl) Focus() {
	if b.input.Valid() {
		b.input.Focus()
	}
}

// OnSubmit runs fn on Enter in a single-line field.
func (b *TextBoxControl) OnSubmit(fn func()) *TextBoxControl {
	b.submit = fn
	return b
}

// Placeholder sets the hint shown while the field is empty.
func (b *TextBoxControl) Placeholder(v string) *TextBoxControl {
	if b.input.Valid() {
		b.input.Placeholder(v)
	}
	return b
}

// SetPlaceholder sets the hint shown while the field is empty, from a string,
// function, signal or memo giving one.
func SetPlaceholder[V ui.StringValue](b *TextBoxControl, v V) *TextBoxControl {
	if e, ok := b.inputWidget(); ok {
		e.Placeholder(v)
	} else if e, ok := b.areaWidget(); ok {
		e.Placeholder(v)
	}
	return b
}

// Password masks a single-line field.
func (b *TextBoxControl) Password(on bool) *TextBoxControl {
	if e, ok := b.inputWidget(); ok {
		e.Password(on)
	}
	return b
}

// Lines bounds a multiline field's visible rows.
func (b *TextBoxControl) Lines(min, max int) *TextBoxControl {
	if e, ok := b.areaWidget(); ok {
		e.Lines(min, max)
	}
	return b
}

// FillWidth stretches the field across its parent.
func (b *TextBoxControl) FillWidth() *TextBoxControl {
	b.Control = b.Control.Style(s.Width(s.Fill))
	return b
}

// ReadOnly blocks editing.
func (b *TextBoxControl) ReadOnly(on bool) *TextBoxControl {
	return b
}

func (b *TextBoxControl) inputWidget() (*ui.TextInputElement, bool) {
	if b.in == nil {
		return nil, false
	}
	return b.in, true
}

func (b *TextBoxControl) areaWidget() (*ui.TextAreaElement, bool) {
	if b.area == nil {
		return nil, false
	}
	return b.area, true
}

// TextBoxBuffer is TextBox for an application-owned buffer.
func TextBoxBuffer(value *ui.TextBuffer, options TextBoxOptions) Control {
	box := ui.Row().Style(s.Width(s.Fill))
	box.Children(func() {
		var input ui.Element
		if options.Multiline {
			input = ui.TextAreaBuffer(value).Element
		} else {
			input = ui.TextInputBuffer(value).Element
		}
		input.Style(s.Grow(1), s.MinWidth(0))
	})
	return C(box)
}
