package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

func longGridApp() *App {
	a := newViewTestApp()
	a.sidebar = false
	a.settings.Sidebar = false
	tb := a.tab()
	tb.Items, tb.All = nil, nil
	for i := 0; i < 40; i++ {
		it := &Item{ID: fmt.Sprintf("%d", i+1), Name: fmt.Sprintf("p%02d.png", i), Kind: "image", W: 800, H: 600}
		tb.Items = append(tb.Items, it)
		tb.All = append(tb.All, it)
	}
	return a
}

// TestGridScrollbarDragsWithinChromeBand guards the scrollbar inset: the
// waterfall content still scrolls under the floating title/toolbar and status
// capsules, but its scrollbar track must stay in the clear band between them
// and remain draggable there.
func TestGridScrollbarDragsWithinChromeBand(t *testing.T) {
	const winW, winH = 1280, 800
	// Default theme scrollbar: 6 DIP thumb in a 12 DIP track, so its center
	// sits 6 DIPs in from the track edge. The bar is inset 4 DIPs from the
	// workbench's right edge and starts gridTopInset below its top.
	x := float32(winW) - shellInset - 4 - 6
	top := float32(shellInset + gridTopInset + 2)

	t.Run("between chrome", func(t *testing.T) {
		a := longGridApp()
		tt := ui.NewTester(a.view, winW, winH)
		tt.Frame()
		tt.MoveTo(ui.Point{X: 600, Y: 400})
		tt.Frame()
		tt.Drag(ui.Point{X: x, Y: top + 60}, ui.Point{X: x, Y: top + 360})
		if a.tab().Scroll.Y() <= 0 {
			t.Fatalf("dragging the scrollbar inside the chrome-free band did not scroll: y=%.1f", a.tab().Scroll.Y())
		}
	})

	t.Run("old full-height track is gone", func(t *testing.T) {
		a := longGridApp()
		tt := ui.NewTester(a.view, winW, winH)
		tt.Frame()
		oldTop := float32(shellInset + titleBarHeight + toolbarGap + toolbarHeight + 2)
		tt.MoveTo(ui.Point{X: 600, Y: 400})
		tt.Frame()
		tt.Drag(ui.Point{X: x, Y: oldTop}, ui.Point{X: x, Y: oldTop + 260})
		if a.tab().Scroll.Y() != 0 {
			t.Fatalf("scrollbar track still reaches into the toolbar band: scrolled to %.1f", a.tab().Scroll.Y())
		}
	})
}
