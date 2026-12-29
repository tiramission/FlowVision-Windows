package main

import (
	"image"
	"math"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var shippedFontOnce sync.Once

// useShippedFont registers the font the app ships (resources/fonts) and returns
// its family, so the tests measure what the app draws rather than only the
// platform's font.
func useShippedFont(t *testing.T) string {
	t.Helper()
	shippedFontOnce.Do(func() {
		if len(loadInterfaceFonts([]string{filepath.Join("resources", "fonts")})) == 0 {
			t.Error("no shipped font registered from resources/fonts")
		}
	})
	family := interfaceFont()
	if family == "" {
		t.Fatal("shipped font has no family name")
	}
	return family
}

func TestInterfaceTextUsesThemeFontForMeasurement(t *testing.T) {
	family := useShippedFont(t)
	const label = "文件夹 Documents WWWW 123"
	const size, weight = float32(11), 500
	var measured, painted float32
	tt := ui.NewTester(func() {
		theme := ui.LightTheme()
		theme.Font = family
		ui.Current().SetTheme(theme)
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			measured = shapeInterfaceText(p, label, size, weight, 0).Width
			painted, _ = p.RichText(0, 0, 0,
				ui.Span{Text: label, Style: style.Of(style.FontSize(size), style.FontWeight(weight))})
		})
	}, 360, 40)
	defer tt.Close()
	tt.Frame()
	if painted <= 0 || math.Abs(float64(measured-painted)) > 0.1 {
		t.Fatalf("%s label measures %.2f DIP but paints at %.2f DIP", family, measured, painted)
	}
}

// TestMeasureInkRise prints, for each interface text size, where the middle of
// a label's ink lands relative to its baseline. The numbers fill inkRiseAt:
// deriving them from the font's metrics does not work, because where the ink
// falls inside the em band shifts with the pixel grid as the size changes.
func TestMeasureInkRise(t *testing.T) {
	family := useShippedFont(t)
	for _, size := range []float32{9, 10, 10.5, 11, 12, 13} {
		var sum float32
		var n int
		for _, s := range []string{"正在载入原图", "327%", "视频", "Screenshots", "收藏夹"} {
			inkCentre, layout := measureInkDrop(t, family, s, size)
			sum += (layout.Lines[0].Baseline - inkCentre) / size
			n++
		}
		t.Logf("family=%-16q size=%5.1f rise=%.4f", family, size, sum/float32(n))
	}
}

// TestInkSitsOnThePillCentre renders a label the way the pills do and checks
// that its ink, not its line box, lands on the pill's middle.
func TestInkSitsOnThePillCentre(t *testing.T) {
	family := useShippedFont(t)
	for _, s := range []string{"正在载入原图", "327%", "视频", "Screenshots", "收藏夹"} {
		for _, size := range []float32{9, 10, 10.5, 11, 12, 13} {
			const pillH = float32(28)
			inkDrop, layout := measureInkDrop(t, family, s, size)
			off := textCentreOffset(pillH, layout, size)
			if delta := off + inkDrop - pillH/2; delta < -1.5 || delta > 1.5 {
				t.Fatalf("family=%q text=%q size=%.1f: ink at %.1f, want %.1f, off by %+.1f",
					family, s, size, off+inkDrop, pillH/2, delta)
			}
		}
	}
}

// measureInkDrop paints s at a known y and returns how far below that y the
// middle of its ink falls.
func measureInkDrop(t *testing.T, family, s string, size float32) (float32, *ui.TextLayout) {
	t.Helper()
	const at = float32(40)
	img, layout := renderLabel(family, s, size, at)
	top, bot, ok := inkBand(img)
	if !ok || layout == nil || len(layout.Lines) == 0 {
		t.Fatalf("family=%q %q size=%.1f: no ink", family, s, size)
	}
	return (top+bot)/2 - at, layout
}

// renderLabel paints s at y=at on a white surface, in black ink: the window
// always paints a background, so ink is found by darkness.
func renderLabel(family, s string, size, at float32) (*image.RGBA, *ui.TextLayout) {
	var layout *ui.TextLayout
	tt := ui.NewTester(func() {
		theme := ui.LightTheme()
		theme.Font = family
		ui.Current().SetTheme(theme)
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(255, 255, 255, 255))).
			Draw(func(p *ui.Painter, r ui.Rect) {
				layout = shapeInterfaceText(p, s, size, 500, 0)
				p.Text(layout, 10, at, style.RGB(0, 0, 0))
			})
	}, 400, 200)
	defer tt.Close()
	return tt.Image(), layout
}

// inkBand returns the vertical extent of the dark pixels.
func inkBand(img *image.RGBA) (top, bot float32, ok bool) {
	top, bot = -1, -1
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r>>8 < 160 && g>>8 < 160 && bl>>8 < 160 {
				if top < 0 {
					top = float32(y)
				}
				bot = float32(y)
				break
			}
		}
	}
	return top, bot, top >= 0
}
