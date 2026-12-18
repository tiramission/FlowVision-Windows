package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestGridHoverFollowsPointerMove covers the pattern the grid relies on: the
// pointer callback records the tile under it and asks for a frame, so the next
// build draws the hover mark. Reading the pointer while the view builds is no
// longer how 1.0 works; the callback is.
func TestGridHoverFollowsPointerMove(t *testing.T) {
	var hover int = -1
	var lastX float32
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).
			OnPointerMove(func(x, y float32) {
				hover = int(x) / 40
				lastX = x
			})
	}, 400, 300)
	tt.Frame()
	if hover != -1 {
		t.Fatal("the pointer starts off the box")
	}

	tt.MoveTo(ui.Point{X: 200, Y: 150})
	tt.Frame()
	if hover != 5 {
		t.Fatalf("hover tile = %d, want 5", hover)
	}

	tt.MoveTo(ui.Point{X: 120, Y: 150})
	tt.Frame()
	if hover != 3 || lastX != 120 {
		t.Fatalf("hover = %d at %v, want 3 at 120", hover, lastX)
	}
}
