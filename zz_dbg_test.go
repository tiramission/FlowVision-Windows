package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestViewerRenderOnly(t *testing.T) {
	a := favoritesApp()
	it := a.tab().Items[0]
	a.viewer = Viewer{Open: true, Item: it, Zoom: 1}
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	t.Logf("frame ok, texts=%d", len(tt.Texts()))
}
