package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A refresh must not remake the view: the whole point of the signal-driven
// shell is that a field change wakes only the bindings that read it, so
// scrolling, a thumbnail arriving or a selection changing costs no rebuild.
func TestRefreshRemakesNothing(t *testing.T) {
	a := newViewTestApp()
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()

	// The first frame after the view is made settles the layout.
	tt.Frame()
	before := len(tt.Remakes())

	// A burst of refreshes, as a scroll or a thumbnail delivery makes.
	for i := 0; i < 5; i++ {
		a.refresh()
		tt.Frame()
	}
	for _, r := range tt.Remakes()[before:] {
		if r.Remade() {
			t.Fatalf("refresh remade %d nodes: %s", r.Made, r.Cause)
		}
	}
}

// Selecting a tile changes the grid's canvas, not the tree around it.
func TestSelectionRemakesNoChrome(t *testing.T) {
	a := newViewTestApp()
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	tt.Frame()
	before := len(tt.Remakes())
	a.selectOnly("2")
	refreshFrame(a, tt)
	for _, r := range tt.Remakes()[before:] {
		if r.Remade() && r.Made > 12 {
			t.Fatalf("selection remade %d nodes: %s", r.Made, r.Cause)
		}
	}
	if !a.tab().Selected["2"] {
		t.Fatal("selection did not take")
	}
}
