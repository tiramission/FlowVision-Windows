package components

import (
	"math"
	"strconv"
	"strings"

	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NumberInputControl keeps the element for chaining.
type NumberInputControl struct {
	Control
	input ui.Element
}

// NumberInputOptions configures NumberInput's appearance.
type NumberInputOptions struct {
	LeadingText string
	LeadingIcon *ui.SVG
	HideStepper bool
}

// NumberInput creates a compact numeric stepper editing *value between lo and
// hi, stepping by step. The minus button, the editable value and the plus
// button share one field outline, so the control reads as a single piece
// instead of three framed boxes.
func NumberInput(value *float64, lo, hi, step float64, options ...NumberInputOptions) *NumberInputControl {
	var o NumberInputOptions
	if len(options) > 0 {
		o = options[0]
	}
	c := ui.Current()
	t := c.Theme()
	sig := BindFloat(value)
	bottom, top, decimals := numberInputBounds(lo, hi, step)
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', decimals, 64) }
	fit := func(v float64) float64 {
		v = math.Round(math.Max(lo, math.Min(hi, v))*math.Pow10(decimals)) / math.Pow10(decimals)
		if v > hi {
			v = top
		} else if v < lo {
			v = bottom
		}
		return v
	}
	shown := sig.Peek()
	text := ui.NewSignal(format(shown))
	set := func(v float64) {
		v = fit(v)
		if v == sig.Peek() {
			return
		}
		shown = v
		sig.Set(v)
		CommitFloat(value, sig)
		text.Set(format(v))
	}
	stepBy := func(delta float64) {
		set(sig.Peek() + delta)
	}

	bg, hover, _, border := GlassControlColors()
	stepBg := s.Transparent
	stepHover := s.LightDark(s.Palette.Text.Alpha(.06), s.Palette.Text.Alpha(.10))
	stepPressed := s.LightDark(s.Palette.Text.Alpha(.10), s.Palette.Text.Alpha(.16))
	row := ui.Row().Style(
		s.Width(t.Space(36)), s.Height(t.Space(8)), s.MinWidth(0),
		s.Padding(t.Space(0.5)), s.Gap(0), s.Align(s.Center),
		s.Radius(t.Space(1.5)), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border),
		s.Hover(s.BorderColor(s.LightDark(s.Palette.Border.Alpha(.75), s.Palette.Text.Alpha(.22)))),
		s.FocusWithin(s.Background(hover), s.BorderColor(s.Palette.Accent)),
		s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 0, Color: GlassInsetHighlight(), Inset: true}),
	).Role(ui.RoleGroup)

	ctrl := &NumberInputControl{}
	row.Children(func() {
		if o.LeadingIcon != nil {
			ui.Icon(o.LeadingIcon).Style(
				s.Width(t.Space(3.5)), s.Height(t.Space(3.5)), s.NoShrink(true),
				s.TextColor(s.Palette.TextMuted),
			)
		}
		if o.LeadingText != "" {
			ui.Text(o.LeadingText).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		}
		button := func(icon *ui.SVG, label string, delta float64, atLimit func() bool) ui.Element {
			b := ui.ButtonBase().Label(label)
			b.Style(
				s.Width(t.Space(6.5)), s.Height(t.Space(6.5)), s.MinWidth(0), s.NoShrink(true), s.Padding(0),
				s.Radius(t.Space(1)), s.BorderWidth(0), s.Background(stepBg),
				s.TextColor(s.Palette.TextMuted),
				s.Hover(s.Background(stepHover), s.TextColor(s.Palette.Text)),
				s.Pressed(s.Background(stepPressed)),
			)
			b.Children(func() {
				Icon(icon).Style(s.Width(t.Space(3.5)), s.Height(t.Space(3.5)))
			})
			b.OnClick(func() { stepBy(delta) })
			b.Disabled(atLimit)
			return b
		}
		if !o.HideStepper {
			button(lucide.Minus(), "减少", -step, func() bool { return sig.Get() <= bottom })
		}
		in := ui.TextInput(text)
		in.Style(
			s.Grow(1), s.MinWidth(0), s.Height(t.Space(6.5)), s.MinHeight(0), s.Padding(0),
			s.Background(s.Transparent), s.BorderWidth(0), s.Radius(0),
			s.TextColor(s.Palette.Text), s.TextAlign(s.Center), s.FontSize(t.Rem(1)),
		)
		in.Step(step)
		ctrl.input = in.Element
		in.OnTextKey(func(k ui.TextKey) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeyUp:
				stepBy(step)
				return true
			case ui.KeyDown:
				stepBy(-step)
				return true
			}
			return false
		})
		in.OnFocus(func(focused bool) {
			if !focused {
				shown = sig.Peek()
				text.Set(format(shown))
			}
		})
		in.OnSubmit(func() {
			shown = sig.Peek()
			text.Set(format(shown))
		})
		ui.Watch(text.Get, func(raw, _ string) {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				return
			}
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
				return
			}
			v = fit(v)
			if v != sig.Peek() {
				shown = v
				sig.Set(v)
				CommitFloat(value, sig)
			}
		})
		ui.Watch(sig.Get, func(v, _ float64) {
			if v != shown {
				shown = v
				text.Set(format(v))
			}
		})
		if !o.HideStepper {
			button(lucide.Plus(), "增加", step, func() bool { return sig.Get() >= top })
		}
	})
	ctrl.Control = Control{Element: row}
	ctrl.Label("数值")
	return ctrl
}

// Label names the editable field inside the stepper.
func (n *NumberInputControl) Label(v string) *NumberInputControl {
	if n.input.Valid() {
		n.input.Label(v)
	}
	return n
}

// DisabledWhen disables the whole stepper while fn reports true, following
// whatever signals fn reads as they change without rebuilding the view.
func (n *NumberInputControl) DisabledWhen(fn func() bool) *NumberInputControl {
	n.Control.Element = n.Control.Element.Disabled(fn)
	return n
}

// numberInputBounds mirrors MyGo's number field: the bounds shown with the
// step's decimals and how many decimals the step carries.
func numberInputBounds(lo, hi, step float64) (bottom, top float64, decimals int) {
	if raw := strconv.FormatFloat(step, 'f', -1, 64); strings.Contains(raw, ".") {
		decimals = len(raw) - strings.IndexByte(raw, '.') - 1
	}
	p := math.Pow10(decimals)
	bottom, top = math.Round(lo*p)/p, math.Round(hi*p)/p
	if bottom < lo {
		bottom = math.Ceil(lo*p) / p
	}
	if top > hi {
		top = math.Floor(hi*p) / p
	}
	return bottom, top, decimals
}
