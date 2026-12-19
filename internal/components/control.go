package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Touch is called after a control edits application state through a pointer,
// so the host can re-render. The app sets it to its refresh.
var Touch = func() {}

// Press is told when a control begins or ends a press, so the host can hold
// the tree it was made in until the pointer lifts: a slider remade mid-drag
// loses the pointer it captured.
var Press func(down bool)

// touch asks the host for a frame, if a host is set: a control built by a test
// without one simply changes the value.
func touch() {
	if Touch != nil {
		Touch()
	}
}

// Control is a ui.Element with the chainable setters the app uses.
type Control struct {
	ui.Element
}

// C wraps e.
func C(e ui.Element) Control { return Control{Element: e} }

func (c Control) Style(attrs ...s.Attr) Control {
	c.Element = c.Element.Style(attrs...)
	return c
}

func (c Control) FontSize(v float32) Control  { return c.Style(s.FontSize(v)) }
func (c Control) FontWeight(v int) Control    { return c.Style(s.FontWeight(s.Weight(v))) }
func (c Control) Bold() Control               { return c.Style(s.FontWeight(s.Bold)) }
func (c Control) TextColor(v s.Color) Control { return c.Style(s.TextColor(v)) }
func (c Control) SingleLine() Control         { return c.Style(s.SingleLine(true)) }
func (c Control) Ellipsis(v string) Control   { return c.Style(s.Ellipsis(v)) }
func (c Control) Grow(v float32) Control      { return c.Style(s.Grow(v)) }
func (c Control) Shrink(v float32) Control    { return c.Style(s.Shrink(v)) }
func (c Control) MinWidth(v float32) Control  { return c.Style(s.MinWidth(v)) }
func (c Control) MaxWidth(v float32) Control  { return c.Style(s.MaxWidth(v)) }
func (c Control) Width(v float32) Control     { return c.Style(s.Width(v)) }
func (c Control) Height(v float32) Control    { return c.Style(s.Height(v)) }
func (c Control) Padding(v ...float32) Control {
	switch len(v) {
	case 1:
		return c.Style(s.Padding(v[0]))
	case 2:
		return c.Style(s.Padding(v[0], v[1]))
	case 3:
		return c.Style(s.Padding(v[0], v[1], v[2]))
	case 4:
		return c.Style(s.Padding(v[0], v[1], v[2], v[3]))
	}
	return c
}
func (c Control) Wrap() Control                 { return c.Style(s.Wrap(true)) }
func (c Control) Radius(v float32) Control      { return c.Style(s.Radius(v)) }
func (c Control) MarginStart(v float32) Control { return c.Style(s.MarginStart(v)) }
func (c Control) FillWidth() Control            { return c.Style(s.Width(s.Fill)) }
func (c Control) FlexGrow(v float32) Control    { return c.Style(s.Grow(v)) }
func (c Control) Background2(v s.Color) Control { return c.Style(s.Background(v)) }
func (c Control) Hover(v s.Color) Control       { return c.Style(s.Hover(s.Background(v))) }
func (c Control) Role2(r ui.AccessRole) Control { c.Element = c.Element.Role(r); return c }
func (c Control) Focusable() Control            { c.Element = c.Element.Focusable(); return c }
func (c Control) Scrollbars(v bool) Control     { c.Element = c.Element.Scrollbars(v); return c }
func (c Control) TrackScroll(st *ui.ScrollState) Control {
	c.Element = c.Element.TrackScroll(st)
	return c
}
func (c Control) Margin(v ...float32) Control {
	switch len(v) {
	case 1:
		return c.Style(s.Margin(v[0]))
	case 2:
		return c.Style(s.Margin(v[0], v[1]))
	case 4:
		return c.Style(s.Margin(v[0], v[1], v[2], v[3]))
	}
	return c
}
func (c Control) Center() Control                 { return c.Style(s.Align(s.Center), s.Justify(s.Center)) }
func (c Control) AlignSelf(v s.Alignment) Control { return c.Style(s.AlignSelf(v)) }
func (c Control) PassThrough(v bool) Control      { c.Element = c.Element.PassThrough(v); return c }
func (c Control) Background(v s.Color) Control    { return c.Style(s.Background(v)) }
func (c Control) Tooltip(v string) Control        { c.Element = c.Element.Tooltip(v); return c }
func (c Control) Label(v string) Control          { c.Element = c.Element.Label(v); return c }
func (c Control) Key(v any) Control               { c.Element = c.Element.Key(v); return c }
func (c Control) OnClick(fn func()) Control       { c.Element = c.Element.OnClick(fn); return c }
func (c Control) Children(fn func()) Control      { c.Element = c.Element.Children(fn); return c }
func (c Control) AutoFocus() Control              { c.Element = c.Element.AutoFocus(); return c }

func (c Control) Placeholder(v string) Control { c.Element = c.Element.Placeholder(v); return c }
func (c Control) Disabled(v bool) Control      { c.Element = c.Element.Disabled(v); return c }
func (c Control) Focus()                       { c.Element.Focus() }
func (c Control) Ref(p *ui.Element) Control    { c.Element = c.Element.Ref(p); return c }
func (c Control) Role(r ui.AccessRole) Control { c.Element = c.Element.Role(r); return c }
func (c Control) Draw(fn func(p *ui.Painter, r ui.Rect)) Control {
	c.Element = c.Element.Draw(fn)
	return c
}
