package components

import (
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The select's generic value is compared by == and written back to the app's
// field, so each field needs its own signal, made once per address.
var (
	selectMu      sync.Mutex
	selectSignals = map[any]any{}
)

func selectSignal[T comparable](p *T) *ui.Signal[T] {
	if p == nil {
		var zero T
		return ui.NewSignal(zero)
	}
	selectMu.Lock()
	if sig, ok := selectSignals[p].(*ui.Signal[T]); ok {
		selectMu.Unlock()
		return sig
	}
	sig := ui.NewSignal(*p)
	selectSignals[p] = sig
	selectMu.Unlock()
	return sig
}

// SelectParts composes MyGo's select with the application's pointer binding.
type SelectParts[T comparable] struct {
	// Trigger is the button showing the choice.
	Trigger Control
	sel     *ui.SelectParts[T]
	field   *T
	sig     *ui.Signal[T]
}

// Popup shows the options while the select is open.
func (p *SelectParts[T]) Popup(build func(panel ui.Element)) {
	c := ui.Current()
	t := c.Theme()
	p.sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(t.Space(1)),
			s.Radius(t.Radius*1.5),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{X: 0, Y: t.Space(1), Blur: t.Space(4), Spread: 0, Color: s.RGBA(0, 0, 0, 0.14)}),
		)
		build(panel)
	})
}

// Item creates one option.
func (p *SelectParts[T]) Item(value T) Control {
	c := ui.Current()
	t := c.Theme()
	item := p.sel.Item(value)
	item.Style(
		s.Padding(t.Space(1.5), t.Space(2.5)),
		s.Radius(t.Radius),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Text.Alpha(.04))),
	)
	if p.field != nil && *p.field == value {
		item.Style(s.Background(s.Palette.Text.Alpha(.1)))
	}
	item.OnClick(func() {
		if p.field != nil {
			*p.field = value
		}
		p.sig.Set(value)
		Touch()
	})
	return C(item)
}

// Select creates a drop-down choosing *selected.
func Select[T comparable](selected *T) *SelectParts[T] {
	c := ui.Current()
	t := c.Theme()
	sig := selectSignal(selected)
	base := ui.SelectBase(sig)
	parts := &SelectParts[T]{Trigger: C(base.Trigger), sel: base, field: selected, sig: sig}
	parts.Trigger = parts.Trigger.Style(
		s.Padding(t.Space(1.5), t.Space(2.5)), s.Radius(t.Radius),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	return parts
}
