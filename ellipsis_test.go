package main

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The same one-line layout bounds both a filename and its ellipsis, even
// when CJK text and multi-code-point characters share a caption.
func TestEllipsizeTextFitsTheWidth(t *testing.T) {
	registerShippedFont(t)
	const label = "假期照片_👩‍💻_café_2024_12_07_20_56_48.jpeg"
	const size, weight = float32(11), 400
	widths := []float32{40, 80, 100}
	var full, roomy *ui.TextLayout
	var shortened []*ui.TextLayout
	tt := ui.NewTester(func() {
		theme := ui.LightTheme()
		theme.Font = "MeasureMiSans"
		ui.Current().SetTheme(theme)
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
			full = shapeInterfaceText(p, label, size, weight, 0)
			roomy = shapeInterfaceText(p, label, size, weight, full.Width+10)
			shortened = shortened[:0]
			for _, width := range widths {
				shortened = append(shortened, shapeInterfaceText(p, label, size, weight, width))
			}
		})
	}, 300, 40)
	defer tt.Close()
	tt.Frame()
	if full == nil || roomy == nil || roomy.Truncated || roomy.Width != full.Width {
		t.Fatal("a caption with enough room should show the full name")
	}
	for i, layout := range shortened {
		if !layout.Truncated || len(layout.Lines) != 1 || layout.Width > widths[i]+0.5 {
			t.Fatalf("width %.1f: truncated=%v, lines=%d, got width %.1f", widths[i], layout.Truncated, len(layout.Lines), layout.Width)
		}
	}
}

// TestHoverPillFitsTheGallery covers the hovered tile's name pill: it may grow
// past the tile so the whole name shows, but it must stay inside the gallery,
// and only a name too long even for the gallery is shortened.
func TestHoverPillFitsTheGallery(t *testing.T) {
	const size, weight, padX = float32(11), 500, float32(10)
	gallery := ui.Rect{X: 0, Y: 0, W: 900, H: 600}
	// A tile in the middle, narrow enough that the name cannot fit inside it.
	tile := ui.Rect{X: 400, Y: 100, W: 120, H: 120}
	long := "2024_12_07_20_56_48_3028461.jpeg"

	var pillW, pillX float32
	var shortened bool
	ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			maxW := max(0, gallery.W-16)
			layout := shapeInterfaceText(p, long, size, weight, maxW-padX*2)
			shortened = layout.Truncated
			pillW = min(layout.Width+padX*2, maxW)
			pillX = tile.X + (tile.W-pillW)/2
			if pillX < gallery.X+8 {
				pillX = gallery.X + 8
			}
			if right := gallery.X + gallery.W - 8; pillX+pillW > right {
				pillX = right - pillW
			}
		})
	}, 900, 600).Frame()

	// The name is shown whole: the pill grew past the 120-wide tile.
	if shortened {
		t.Fatal("name was shortened although the gallery has room")
	}
	if pillW <= tile.W {
		t.Fatalf("pill %.1f did not grow past the tile %.1f", pillW, tile.W)
	}
	// And it stays inside the gallery.
	if pillX < gallery.X+8 || pillX+pillW > gallery.X+gallery.W-8 {
		t.Fatalf("pill spans %.1f..%.1f, outside the gallery", pillX, pillX+pillW)
	}
}
