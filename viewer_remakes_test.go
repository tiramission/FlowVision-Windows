package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Toggling the info panel, zooming and stepping must not remake the viewer:
// the header's labels, the star and the panel are bound instead.
func TestViewerRemakesNothing(t *testing.T) {
	a := newViewerGestureApp(t)
	defer a.closeViewer()
	a.viewer.Index = 1
	a.viewer.Item = a.tab().Items[1]
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	tt.Frame()
	before := len(tt.Remakes())
	a.viewerSetInfo(true)
	refreshFrame(a, tt)
	a.viewer.Zoom = 2
	refreshFrame(a, tt)
	for _, r := range tt.Remakes()[before:] {
		if r.Remade() {
			t.Fatalf("a viewer change remade %d nodes: %s", r.Made, r.Cause)
		}
	}
	if !a.viewer.ShowInfo {
		t.Fatal("the info panel did not open")
	}
}
