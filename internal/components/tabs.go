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
	// Sig is the chosen index as a signal: a click writes it, and a caller
	// that syncs it from the app's field follows both ways.
	Sig *ui.Signal[int]
}

// Tabs creates a row of tabs showing labels, of which *selected is the index of
// the one chosen. A click writes the new index back to the field.
//
// The three variants share the system look: TabsUnderline marks the chosen tab
// with an accent underline, TabsSegmented draws a rounded track with a raised
// thumb, and TabsHighlight sets the chosen tab on a softly filled block. The
// chosen state is a style state, so it follows the signal without remaking the
// tabs.
func Tabs(selected *int, variant TabsVariant, labels ...string) TabsParts {
	sig := bindIntSignal(selected)
	parts := &TabsParts{Chosen: -1}
	if v := pendingTabsChoice.Swap(-1); v >= 0 {
		parts.Chosen = int(v)
	}
	c := ui.Current()
	t := c.Theme()
	var ch *ui.ChoiceElement
	if variant == TabsSegmented {
		ch = ui.Segmented(sig, labels...)
	} else {
		ch = ui.Tabs(sig, labels...)
	}
	list := ch.Element
	switch variant {
	case TabsSegmented:
		// A quiet translucent track: it sits inside the glass toolbar, so an
		// opaque theme background would cut a square hole in the capsule.
		list.Style(
			s.Padding(t.Space(.5)), s.Gap(t.Space(.5)), s.Radius(t.Space(2)),
			s.Background(s.Palette.Text.Alpha(.05)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(.08)),
		)
	case TabsHighlight:
		list.Style(s.Gap(t.Space(.5)), s.Padding(t.Space(.5)), s.Radius(t.Space(1.5)))
	}
	for i := range labels {
		i := i
		choice := ch.Choice(i)
		radius := t.Space(1)
		if variant == TabsSegmented {
			radius = t.Space(1.25)
		}
		choice.Style(
			s.Padding(t.Space(.75), t.Space(2.25)), s.Radius(radius),
			s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.85)),
			s.Hover(s.TextColor(s.Palette.Text)),
		)
		switch variant {
		case TabsSegmented:
			// The chosen segment is a small frosted thumb. On light glass a
			// white fill separates it from the tinted track; on dark glass a
			// light text-alpha fill does the same without turning the thumb
			// into an opaque dark slab over bright thumbnails.
			thumb := s.Background(s.Palette.Surface.Alpha(.86))
			if t.Dark {
				thumb = s.Background(s.Palette.Text.Alpha(.13))
			}
			choice.Style(s.Checked(
				thumb, s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold),
				s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: s.RGBA(0, 0, 0, .10)}),
			))
		case TabsHighlight:
			choice.Style(s.Checked(
				s.Background(s.Palette.Selection), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold),
			))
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
	parts.Sig = sig
	return *parts
}
