package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Layout and shape tokens shared by the gallery and viewer. Colors stay in the
	// two palettes below; these dimensions keep the same tile language everywhere.
)

const (
	tileRadius      float32 = 9
	thumbnailRadius float32 = 8
	pillRadius      float32 = 999

	compactSidebarThreshold float32 = 960
	compactSidebarMax       float32 = 220
	compactSidebarWorkbench float32 = 640

	viewerInfoPanelDefault      float32 = 300
	viewerInfoPanelMin          float32 = 248
	viewerInfoPanelCompactRatio         = 0.28
	viewerInfoPanelCompactFrom  float32 = 1000
)

// FlowVision's two viewing contexts share one neutral system language:
// a grey-white desktop surface for browsing and a neutral darkroom for the
// viewer. The palette spends the system blue only on selection, primary
// actions and live state; surfaces stay quiet so photographs lead.

func galleryPalette(dark bool) *ui.Theme {
	if dark {
		t := ui.DarkTheme()
		t.Dark = true
		accent := style.Hex("#4cc2ff")
		black := style.RGB(0, 0, 0)
		white := style.RGB(255, 255, 255)
		t.Background = style.Hex("#202020")
		t.Surface = style.Hex("#2b2b2b")
		t.SurfaceHover = style.Hex("#383838")
		t.SurfacePressed = style.Hex("#454545")
		t.Border = style.Hex("#3d3d3d")
		t.Text = style.Hex("#f2f2f2")
		t.TextMuted = style.Hex("#a6a6a6")
		t.Accent = accent
		t.AccentHover = accent.Mix(white, 0.16)
		t.AccentPressed = accent.Mix(black, 0.16)
		t.AccentText = style.Hex("#002a42")
		t.Danger = style.Hex("#ff99a4")
		t.Warning = style.Hex("#f0c674")
		t.Success = style.Hex("#6ccb5f")
		t.Selection = accent.Alpha(0.20)
		t.Focus = accent
		t.Scrollbar = t.Text.Alpha(.30)
		t.Radius = 8
		return t
	}

	t := ui.LightTheme()
	accent := style.Hex("#0067c0")
	black := style.RGB(0, 0, 0)
	white := style.RGB(255, 255, 255)
	t.Background = style.Hex("#f3f3f3")
	t.Surface = style.Hex("#ffffff")
	t.SurfaceHover = style.Hex("#f0f0f0")
	t.SurfacePressed = style.Hex("#e5e5e5")
	t.Border = style.Hex("#e0e0e0")
	t.Text = style.Hex("#1b1b1b")
	t.TextMuted = style.Hex("#606060")
	t.Accent = accent
	t.AccentHover = accent.Mix(black, 0.10)
	t.AccentPressed = accent.Mix(black, 0.22)
	t.AccentText = white
	t.Danger = style.Hex("#c42b1c")
	t.Warning = style.Hex("#9d5d00")
	t.Success = style.Hex("#0f7b0f")
	t.Selection = accent.Alpha(0.14)
	t.Focus = accent
	t.Scrollbar = t.Text.Alpha(.26)
	t.Radius = 8
	return t
}

// viewerPalette is always neutral dark, even when the gallery follows a light
// desktop. A neutral charcoal around photographs changes their apparent color;
// the viewer therefore removes color from its chrome instead of tinting it.
func viewerPalette() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	accent := style.Hex("#4cc2ff")
	white := style.RGB(255, 255, 255)
	black := style.RGB(0, 0, 0)
	t.Background = style.Hex("#131313")
	t.Surface = style.Hex("#1f1f1f")
	t.SurfaceHover = style.Hex("#2c2c2c")
	t.SurfacePressed = style.Hex("#383838")
	t.Border = style.Hex("#333333")
	t.Text = style.Hex("#f2f2f2")
	t.TextMuted = style.Hex("#a3a3a3")
	t.Accent = accent
	t.AccentHover = accent.Mix(white, 0.16)
	t.AccentPressed = accent.Mix(black, 0.16)
	t.AccentText = style.Hex("#002a42")
	t.Danger = style.Hex("#ff99a4")
	t.Warning = style.Hex("#f0c674")
	t.Success = style.Hex("#6ccb5f")
	t.Selection = accent.Alpha(0.20)
	t.Focus = accent
	t.Scrollbar = t.Text.Alpha(.28)
	t.Radius = 8
	return t
}

// applyThemePreferences keeps the app's existing accessibility behavior after
// a custom palette replaces Onevra's defaults.
func applyThemePreferences(t *ui.Theme) {
	// The interface font is an appearance preference like the palette, so it
	// applies to the gallery and the viewer chrome alike.
	c := ui.Current()
	if family := interfaceFont(); family != "" {
		t.Font = family
	}
	p := c.Preferences()
	if p.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Focus = t.Text
		t.Scrollbar = t.Scrollbar.Alpha(1.6)
	}
	if s := p.TextScale; s > 0 && s != 1 {
		t.FontSize *= s
	}
}

// drawInterfaceText paints one line of custom-drawn text in the interface
// font. Painter.Text lays text out with the platform's default family, which
// left the grid captions and the viewer HUD in the system font while every
// component already used the theme's family.
func drawInterfaceText(p *ui.Painter, x, y float32, s string, size float32, weight int, c style.Color) {
	p.RichText(x, y, 0, ui.Span{Text: s, Style: style.Of(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.TextColor(c))})
}

// inkRiseAt is how far above the baseline a label's ink centres, as a share of
// the em, per interface text size. It is read from the renderer, not derived:
// the font's ascent and descent describe the em box, whose band is much taller
// than the glyphs, and where the ink lands inside that band shifts with the
// pixel grid as the size changes — a single ratio was 2 px off at one size and
// right at another. Entries come from TestMeasureInkRise, which prints them for
// the shipped font and the platform's; sizes not listed interpolate.
var inkRiseAt = []struct{ size, rise float32 }{
	{9, 0.390},
	{10, 0.389},
	{10.5, 0.460},
	{11, 0.406},
	{12, 0.412},
	{13, 0.418},
}

// inkRise interpolates the measured ratio for a size.
func inkRise(size float32) float32 {
	table := inkRiseAt
	if size <= table[0].size {
		return table[0].rise
	}
	for i := 1; i < len(table); i++ {
		if size <= table[i].size {
			lo, hi := table[i-1], table[i]
			t := (size - lo.size) / (hi.size - lo.size)
			return lo.rise + t*(hi.rise-lo.rise)
		}
	}
	return table[len(table)-1].rise
}

// drawCenteredText paints one line of text centred on a box's vertical middle
// by its ink rather than its line box. The line box carries the font's full
// ascent and descent, while a short string fills only a band inside it, so
// placing the line box at the middle leaves the ink off centre — by a few
// pixels once the interface font is pinned to a CJK-first family, which is why
// labels in pills sat away from the middle.
func drawCenteredText(p *ui.Painter, box ui.Rect, x float32, s string, size float32, weight int, c style.Color) {
	p.RichText(x, box.Y+textCentreOffset(box.H, s, size, weight), 0,
		ui.Span{Text: s, Style: style.Of(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.TextColor(c))})
}

// textCentreOffset is how far below a box's top a line of text must start so
// that its ink sits on the box's middle. boxH is the height to centre in — the
// pill's, not the text's own line box, which is shorter and would centre the
// text on itself instead of on the pill.
func textCentreOffset(boxH float32, s string, size float32, weight int) float32 {
	if size <= 0 || s == "" {
		return boxH / 2
	}
	baseline, ok := firstLineOf(s, size, weight)
	if !ok {
		return boxH / 2
	}
	// The layout gives the baseline; the ink's middle sits a little above it.
	// RichText places a line by its top-left corner, so the offset from the
	// box's top is where the ink's middle lands below that corner.
	inkCentre := baseline - size*inkRise(size)
	return boxH/2 - inkCentre
}

// firstLineOf lays out s as the interface draws it and returns its baseline,
// which the ink is measured from.
func firstLineOf(s string, size float32, weight int) (float32, bool) {
	l := ui.ShapeText(s, style.Of(style.FontSize(size), style.FontWeight(style.Weight(weight))), 0)
	if l == nil || len(l.Lines) == 0 {
		return 0, false
	}
	return l.Lines[0].Baseline, true
}

// ellipsizeText shortens s with an ellipsis until it fits width at the given
// size, so a label can be drawn inside a box without running past its edge.
// It returns s unchanged when it already fits, and keeps at least one character
// when even that does not.
func ellipsizeText(p *ui.Painter, s string, size float32, weight int, width float32) string {
	if width <= 0 || s == "" {
		return ""
	}
	measure := func(t string) float32 {
		w := measureText(t, size, weight)
		return w
	}
	if measure(s) <= width {
		return s
	}
	const ellipsis = "…"
	runes := []rune(s)
	// Binary search the longest prefix that fits with the ellipsis appended.
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if measure(string(runes[:mid])+ellipsis) <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo <= 0 {
		return ellipsis
	}
	return string(runes[:lo]) + ellipsis
}

// measureText is the width of a run of interface text at a size and weight,
// for laying out what a Draw places by hand.
func measureText(s string, size float32, weight int) float32 {
	l := ui.ShapeText(s, style.Of(style.FontSize(size), style.FontWeight(style.Weight(weight))), 0)
	return l.Width
}
