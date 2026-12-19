package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// viewerStripApp builds a viewer holding one picture, with a preload window of
// two neighbours on each side and none of them decoded yet.
func viewerStripApp(t *testing.T, want int, ready int) *App {
	t.Helper()
	a := newViewerGestureApp(t)
	a.viewer.Open = true
	// A declared original size keeps the fixture on the "大图" side: the tiny
	// bitmap below is a preview of it, not the whole picture.
	a.viewer.Item = &Item{ID: "cur", Name: "cur.jpg", Kind: "image", Path: `C:\Pictures\cur.jpg`, W: 6000, H: 4000}
	a.viewer.Bitmap = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 8, 8)))

	// The split counter walks the tab's list: two neighbours each side.
	prev1 := &Item{ID: "p1", Name: "p1.jpg", Kind: "image", Path: `C:\Pictures\p1.jpg`}
	prev2 := &Item{ID: "p2", Name: "p2.jpg", Kind: "image", Path: `C:\Pictures\p2.jpg`}
	next1 := &Item{ID: "n1", Name: "n1.jpg", Kind: "image", Path: `C:\Pictures
1.jpg`}
	next2 := &Item{ID: "n2", Name: "n2.jpg", Kind: "image", Path: `C:\Pictures
2.jpg`}
	a.tabs[0].Items = []*Item{prev2, prev1, a.viewer.Item, next1, next2}
	a.viewer.Index = 2
	a.settings.ViewerPreload = 2

	a.viewerPreloadMu.Lock()
	a.viewerPreload = map[string]*viewerPreloadEntry{}
	a.viewerPreloadDesired = map[string]bool{}
	a.viewerPreloadDesired[viewerPreloadKey(a.viewer.Item)] = true
	// want counts all four neighbours; ready marks the first `ready` of them.
	neighbours := []*Item{next1, next2, prev1, prev2}
	for i, it := range neighbours {
		a.viewerPreloadDesired[viewerPreloadKey(it)] = true
		if i < ready {
			a.viewerPreload[viewerPreloadKey(it)] = &viewerPreloadEntry{At: 1}
		}
	}
	a.viewerPreloadMu.Unlock()
	return a
}

// TestViewerPreloadProgressCountsNeighbours covers the counter: the picture on
// screen is not one of the neighbours being preloaded, and only decoded entries
// count as ready.
func TestViewerPreloadProgressCountsNeighbours(t *testing.T) {
	a := viewerStripApp(t, 4, 0)
	defer a.closeViewer()
	back, backReady, fwd, fwdReady := a.viewerPreloadProgress()
	if back != 2 || backReady != 0 || fwd != 2 || fwdReady != 0 {
		t.Fatalf("progress back=%d/%d fwd=%d/%d, want 2/2 each with none ready", back, backReady, fwd, fwdReady)
	}
	if text, _ := a.viewerPreloadLabel(); text != "预取 前0/2 后0/2" {
		t.Fatalf("label = %q", text)
	}

	// One ready on each side: the label shows both sides complete.
	a.viewerPreloadMu.Lock()
	a.viewerPreload[viewerPreloadKey(&Item{ID: "n1", Name: "n1.jpg", Kind: "image", Path: `C:\Pictures
1.jpg`})] = &viewerPreloadEntry{At: 1}
	a.viewerPreload[viewerPreloadKey(&Item{ID: "p1", Name: "p1.jpg", Kind: "image", Path: `C:\Pictures\p1.jpg`})] = &viewerPreloadEntry{At: 2}
	a.viewerPreloadMu.Unlock()

	if text, tip := a.viewerPreloadLabel(); text != "预取 前1/2 后1/2" {
		t.Fatalf("label = %q", text)
	} else if tip == "" {
		t.Fatal("a pending preload has no tooltip")
	}

	// With the preload window closed the readout disappears entirely: the
	// counter promises work only while a window exists.
	a.settings.ViewerPreload = 0
	if text, _ := a.viewerPreloadLabel(); text != "" {
		t.Fatalf("label = %q with the preload off, want nothing", text)
	}
}

// TestViewerFooterKeepsStatusWhenChromeHides is the point of the change: in the
// immersive layout the controls fade with the pointer, but the picture's state
// and the preload counter stay on screen.
func TestViewerFooterKeepsStatusWhenChromeHides(t *testing.T) {
	a := viewerStripApp(t, 2, 1)
	defer a.closeViewer()
	a.viewer.Immersive = true

	a.viewer.FullResReady = false
	a.viewer.ChromeVisible = true
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if !tt.HasText("大图") {
		t.Fatalf("the control bar lost the quality readout: %q", tt.Texts())
	}
	if !tt.HasText("预取 前1/2 后0/2") {
		t.Fatalf("the control bar lost the preload readout: %q", tt.Texts())
	}
	// The controls themselves are there while the pointer is active.
	if !tt.HasText("适合窗口 (0)") {
		t.Fatalf("the control bar is missing its buttons: %q", tt.Texts())
	}

	a.viewer.ChromeVisible = false
	refreshFrame(a, tt)
	if !tt.HasText("大图") || !tt.HasText("预取 前1/2 后0/2") {
		t.Fatalf("the readouts vanished with the controls: %q", tt.Texts())
	}
	if tt.HasText("适合窗口 (0)") {
		t.Fatal("the controls stayed on screen after the chrome hid")
	}
}

// TestViewerFooterIsQuietForVideos covers the empty case: a video has no
// quality readout, and a video with nothing preloading leaves no strip behind.
func TestViewerFooterIsQuietForVideos(t *testing.T) {
	a := newViewerGestureApp(t)
	defer a.closeViewer()
	a.viewer.Open = true
	a.viewer.Immersive = true
	a.viewer.ChromeVisible = false
	a.viewer.Item = &Item{ID: "v", Name: "v.mp4", Kind: "video", Path: `C:\Pictures\v.mp4`}
	a.settings.ViewerPreload = 0

	// TODO(mygo 1.0): viewerStatusItems reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if len(a.viewerStatusItems()) != 0 {
		// TODO(mygo 1.0): viewerStatusItems reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
		t.Fatalf("a video reported %d readouts", len(a.viewerStatusItems()))
	}
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if tt.HasText("大图") || tt.HasText("原图") || tt.HasText("预取") {
		t.Fatalf("a video drew a picture readout: %q", tt.Texts())
	}
}

// TestZoomReadoutStaysWithTheOthers covers the percentage: it answers the same
// question as the quality and preload readouts, so it lives with them and
// stays when the controls fade.
func TestZoomReadoutStaysWithTheOthers(t *testing.T) {
	a := viewerStripApp(t, 2, 2)
	defer a.closeViewer()
	a.viewer.Immersive = true
	a.viewer.Zoom = 1

	// TODO(mygo 1.0): viewerStatusItems reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	items := a.viewerStatusItems()
	if len(items) != 3 {
		t.Fatalf("readouts = %d, want quality, preload and zoom", len(items))
	}
	last := items[2]
	if last.MinWidth <= 0 {
		t.Fatal("the percentage has no minimum width, so the buttons will shift as it grows")
	}
	if last.Tip == "" {
		t.Fatal("the percentage has no tooltip explaining what it measures")
	}

	a.viewer.ChromeVisible = false
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if !tt.HasText(last.Text) {
		t.Fatalf("the percentage vanished with the controls: %q", tt.Texts())
	}
}

// TestViewerStatusFadesAndComesBack covers the two halves of the rule: the
// readouts leave the screen after a quiet moment, and any change among them
// brings them straight back.
func TestViewerStatusFadesAndComesBack(t *testing.T) {
	a := viewerStripApp(t, 2, 2)
	defer a.closeViewer()
	a.viewer.Immersive = true
	a.viewer.ChromeVisible = false
	a.viewer.Zoom = 1

	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if !tt.HasText("大图") {
		t.Fatalf("the readouts did not appear: %q", tt.Texts())
	}

	// Quiet for longer than the linger: the picture gets the screen back.
	a.viewerStatusUntil = time.Now().Add(-time.Second)
	refreshFrame(a, tt)
	if tt.HasText("大图") || tt.HasText("预取") {
		t.Fatalf("the readouts stayed after the linger: %q", tt.Texts())
	}

	// A change among them is enough to bring them back.
	a.viewer.Zoom = 2
	refreshFrame(a, tt)
	if !tt.HasText("大图") {
		t.Fatalf("a change did not reveal the readouts: %q", tt.Texts())
	}

	// A finished preload does the same.
	a.viewerStatusUntil = time.Now().Add(-time.Second)
	refreshFrame(a, tt)
	if tt.HasText("预取") {
		t.Fatal("the readouts did not fade a second time")
	}
	a.viewerPreloadMu.Lock()
	for key, entry := range a.viewerPreload {
		a.releaseViewerPreloadEntryLocked(entry)
		delete(a.viewerPreload, key)
	}
	a.viewerPreloadMu.Unlock()
	refreshFrame(a, tt)
	if !tt.HasText("预取 前0/2 后0/2") {
		t.Fatalf("a preload change did not reveal the readouts: %q", tt.Texts())
	}
}
