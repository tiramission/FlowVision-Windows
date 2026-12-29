package components

import (
	"sync"

	"flowvision/internal/lucide"
	"github.com/egoist/mygo/plugins/glass"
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

// theme is the theme the select was made with. Reading ui.Current here again
// would need the view to be making the popup at that moment, which a closing
// popup is not.
func (p *SelectParts[T]) theme() *ui.Theme {
	if p.th != nil {
		return p.th
	}
	return ui.LightTheme()
}

// SelectParts composes MyGo's select with the application's pointer binding.
type SelectParts[T comparable] struct {
	// Trigger is the button showing the choice.
	Trigger Control
	sel     *ui.SelectParts[T]
	field   *T
	sig     *ui.Signal[T]
	th      *ui.Theme
}

// Popup shows the options while the select is open. The panel is real glass
// like the other popovers, so a menu opened from the toolbar or a settings
// dialog samples whatever is behind it instead of cutting out a solid slab.
func (p *SelectParts[T]) Popup(build func(panel ui.Element)) {
	t := p.theme()
	p.sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(t.Space(1)),
			s.Radius(t.Space(3)),
			s.TextColor(s.Palette.Text),
		).Material(glass.Glass{Tint: s.Palette.Surface.Alpha(.78)})
		build(panel)
	})
}

// Item creates one option.
func (p *SelectParts[T]) Item(value T) Control {
	t := p.theme()
	item := p.sel.Item(value)
	item.Style(
		s.Padding(t.Space(1.5), t.Space(2.5)),
		s.Radius(t.Space(1.25)),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Text.Alpha(.06))),
		s.Focused(s.Background(s.Palette.Text.Alpha(.06))),
		s.Checked(s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent)),
	)
	// The select chooses the value and closes its popup on its own; this only
	// copies the choice into the app's field and asks for a frame. It runs
	// alongside the select's own handler, not instead of it.
	item.OnClick(func() {
		if p.field != nil {
			*p.field = value
		}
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
	parts := &SelectParts[T]{Trigger: C(base.Trigger), sel: base, field: selected, sig: sig, th: t}
	parts.Trigger = parts.Trigger.Style(
		s.MinHeight(t.Space(7)), s.Padding(t.Space(1), t.Space(2.5)),
		s.Radius(t.Space(1.5)), s.Align(s.Center),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)
	return parts
}

// Glass gives the trigger a translucent face for use on a glass bar. Selects
// on solid settings cards keep the default opaque field face.
func (p *SelectParts[T]) Glass() *SelectParts[T] {
	t := p.theme()
	radius := t.Space(2)
	if t.Dark {
		p.Trigger = p.Trigger.Style(
			s.Radius(radius),
			s.Background(s.Palette.Text.Alpha(.08)),
			s.BorderColor(s.Palette.Text.Alpha(.14)),
			s.Hover(s.Background(s.Palette.Text.Alpha(.13))),
			s.Pressed(s.Background(s.Palette.Text.Alpha(.18))),
		)
		return p
	}
	p.Trigger = p.Trigger.Style(
		s.Radius(radius),
		s.Background(s.Palette.Surface.Alpha(.62)),
		s.BorderColor(s.Palette.Border.Alpha(.55)),
		s.Hover(s.Background(s.Palette.Surface.Alpha(.82))),
		s.Pressed(s.Background(s.Palette.Surface.Alpha(.92))),
	)
	return p
}

// Arrow appends the chevron after the trigger's content. Call it after the
// Children that fill the trigger, so it sits at the end.
func (p *SelectParts[T]) Arrow() {
	t := p.theme()
	p.Trigger.Children(func() {
		Icon(lucide.ChevronDown()).Style(
			s.Width(t.Space(3.5)), s.Height(t.Space(3.5)), s.NoShrink(true),
			s.TextColor(s.Palette.TextMuted),
		)
	})
}

// Sig exposes the select's signal, for tests and for a host that needs it.
func (p *SelectParts[T]) Sig() *ui.Signal[T] { return p.sig }
