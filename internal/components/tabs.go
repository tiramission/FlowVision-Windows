package components

import (
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pendingTabsChoice carries a tab click from the handler that ran after a
// build to the build that acts on it.
var pendingTabsChoice = func() *atomic.Int64 { v := &atomic.Int64{}; v.Store(-1); return v }()

// TabsVariant selects the look of a tab list.
type TabsVariant int

const (
	// TabsUnderline marks the chosen tab with an accent underline.
	TabsUnderline TabsVariant = iota
	// TabsSegmented draws the tabs as the segments of a rounded track.
	TabsSegmented
	// TabsHighlight sets the chosen tab on a softly filled block.
	TabsHighlight
)

// TabsParts keeps the list element so callers can style the track.
type TabsParts struct {
	// List is the row holding the tabs.
	List ui.Element
	// Chosen is the tab a click picked since the last build, or -1 when none
	// was: a click runs after the build that made the tabs, so the next build
	// reads it and acts on it.
	Chosen int
}

// Tabs creates a row of tabs showing labels, of which *selected is the index of
// the one chosen. A click writes the new index back to the field.
func Tabs(selected *int, variant TabsVariant, labels ...string) TabsParts {
	sig := bindIntSignal(selected)
	parts := &TabsParts{Chosen: -1}
	if v := pendingTabsChoice.Swap(-1); v >= 0 {
		parts.Chosen = int(v)
	}
	tabs := ui.Tabs(sig, labels...)
	list := tabs.Element
	c := ui.Current()
	t := c.Theme()
	list.Style(
		s.Padding(t.Space(.5)), s.Radius(t.Space(2)),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	for i := range labels {
		i := i
		choice := tabs.Choice(i)
		choice.Style(
			s.Padding(t.Space(.75), t.Space(2.25)), s.Radius(t.Space(1.5)),
			s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.85)),
		)
		if selected != nil && *selected == i {
			choice.Style(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold))
		}
		choice.OnClick(func() {
			if selected != nil && *selected != i {
				*selected = i
			}
			sig.Set(i)
			pendingTabsChoice.Store(int64(i))
			Touch()
		})
	}
	// The tabs widget writes the index to its signal; the app's field follows.
	ui.Watch(sig.Get, func(v, _ int) {
		if selected != nil && *selected != v {
			*selected = v
			Touch()
		}
	})
	parts.List = list
	return *parts
}
