package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flowvision/internal/components"
	"flowvision/internal/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	viewerHoldDelay     = 400 * time.Millisecond
	viewerHoldSlop      = float32(8)
	viewerPanMinVisible = float32(48)
)

func viewerRotatedBounds(bw, bh int, angle float32) (float32, float32) {
	if bw <= 0 || bh <= 0 {
		return 0, 0
	}
	rad := float64(angle) * math.Pi / 180
	boundsW := float32(math.Abs(float64(bw)*math.Cos(rad)) + math.Abs(float64(bh)*math.Sin(rad)))
	boundsH := float32(math.Abs(float64(bw)*math.Sin(rad)) + math.Abs(float64(bh)*math.Cos(rad)))
	return boundsW, boundsH
}

// nextViewerIndex walks past folders and other files so the arrow buttons
// only land on something the viewer can actually decode.
func nextViewerIndex(items []*Item, from, delta int) int {
	if delta == 0 {
		return -1
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	for i := from + step; i >= 0 && i < len(items); i += step {
		if isMediaKind(items[i].Kind) {
			return i
		}
	}
	return -1
}

func viewerMediaPosition(items []*Item, target *Item) (position, total int) {
	for _, it := range items {
		if !isMediaKind(it.Kind) {
			continue
		}
		total++
		if target != nil && it.ID == target.ID {
			position = total
		}
	}
	return position, total
}

// viewerFitScale is the scale that makes the rotated image fit its viewport.
// Rotating a wide image used to keep the unrotated fit, which let the rotated
// image overflow the bottom or side of the canvas.
func viewerFitScale(bw, bh int, angle, availW, availH float32) float32 {
	if bw <= 0 || bh <= 0 || availW <= 0 || availH <= 0 {
		return 0
	}
	boundsW, boundsH := viewerRotatedBounds(bw, bh, angle)
	if boundsW <= 0 || boundsH <= 0 {
		return 0
	}
	return float32(math.Min(float64(availW)/float64(boundsW), float64(availH)/float64(boundsH)))
}

// viewerDeviceScale is how many device pixels the renderer draws per DIP. A
// percentage is a statement about pixels on the glass, so every scale below is
// multiplied by it: on a 150% display one DIP is 1.5 device pixels, and calling
// that 100% would show the picture 1.5x larger and softer than it really is.
func (a *App) viewerDeviceScale() float32 {
	if a.win == nil {
		return 1
	}
	return windowDeviceScale(a.win.NativeHandle())
}

// viewerBitmapPercentValue reports the scale of the bitmap currently on
// screen, relative to that bitmap's own pixels, in device pixels. It is used to
// decide when the 2560 preview itself has been enlarged enough to need the
// original.
func viewerBitmapPercentValue(bw, bh int, angle, zoom, availW, availH, deviceScale float32) int {
	fitted := viewerFitScale(bw, bh, angle, availW, availH)
	if fitted <= 0 {
		return int(math.Round(float64(zoom * 100)))
	}
	return int(math.Round(float64(fitted*zoom*deviceScale) * 100))
}

// viewerPercentValue reports the display scale against the original image,
// not against whichever preview bitmap happens to be loaded. A 2560 preview
// and the full-resolution bitmap therefore show the same percentage when they
// occupy the same area on screen.
func viewerPercentValue(bw, bh, refW, refH int, angle, zoom, availW, availH, deviceScale float32) int {
	fitted := viewerFitScale(bw, bh, angle, availW, availH)
	if fitted <= 0 {
		return int(math.Round(float64(zoom * 100)))
	}
	scale := fitted * zoom * deviceScale
	switch {
	case refW > 0 && bw > 0:
		scale *= float32(bw) / float32(refW)
	case refH > 0 && bh > 0:
		scale *= float32(bh) / float32(refH)
	}
	return int(math.Round(float64(scale) * 100))
}

// viewerActualZoom converts a fit scale into the relative zoom that displays
// the image at 100%: one bitmap pixel per device pixel, which is what every
// other image viewer means by actual size. Without the device scale a 150%
// display showed the picture at 150% and called it 1:1.
func viewerActualZoom(fit, deviceScale float32) float32 {
	if fit <= 0 || math.IsNaN(float64(fit)) || math.IsInf(float64(fit), 0) {
		return 1
	}
	if deviceScale <= 0 || math.IsNaN(float64(deviceScale)) || math.IsInf(float64(deviceScale), 0) {
		deviceScale = 1
	}
	return 1 / (fit * deviceScale)
}

// viewerZoomMaxRelative is the ceiling for the relative zoom on ordinary
// images. A 3000 px photo in a 1200 px canvas fits at 0.4, so 12× means a 480%
// view before the wheel stops.
const viewerZoomMaxRelative = 12

// viewerZoomMax is the ceiling that keeps 100% reachable. Zoom is relative to
// the fit scale, and a 20000 px image in a 1200 px canvas needs 16.7× fit for
// 1:1: a fixed ceiling of 12 made actual size unreachable for exactly the
// images that need it. Large images therefore get 100% plus a little headroom,
// while ordinary images keep the old limit.
func viewerZoomMax(fit, deviceScale float32) float32 {
	limit := float32(viewerZoomMaxRelative)
	if actual := viewerActualZoom(fit, deviceScale); actual > limit {
		limit = actual * 1.5
	}
	return limit
}

func clampViewerZoom(z, fit, deviceScale float32) float32 {
	if math.IsNaN(float64(z)) || math.IsInf(float64(z), 0) {
		return 1
	}
	return max(0.15, min(viewerZoomMax(fit, deviceScale), z))
}

// viewerAnchorPan keeps a canvas point fixed while the image scale changes.
// Pan is relative to the canvas center, so the pointer must be measured from
// that center too; using the raw canvas coordinate shifts the 100% image by
// half a canvas width/height.
func viewerAnchorPan(px, py, w, h, panX, panY, ratio float32) (float32, float32) {
	ax := px - w/2
	ay := py - h/2
	return ax - (ax-panX)*ratio, ay - (ay-panY)*ratio
}

// viewerZoomAtPoint scales the image while keeping the bitmap point under the
// pointer at the same canvas position. Pan is relative to the canvas center,
// so both the pointer and the current pan are measured from that center.
func viewerZoomAtPoint(zoom, panX, panY, delta, x, y, w, h, fit, deviceScale float32) (newZoom, newPanX, newPanY float32) {
	if zoom <= 0 || w <= 0 || h <= 0 || delta <= 0 {
		return zoom, panX, panY
	}
	newZoom = clampViewerZoom(zoom*delta, fit, deviceScale)
	if newZoom == zoom {
		return zoom, panX, panY
	}
	ratio := newZoom / zoom
	panX, panY = viewerAnchorPan(x, y, w, h, panX, panY, ratio)
	return newZoom, panX, panY
}

// viewerPointInBitmap reports whether a canvas point is over the visible
// bitmap rather than the letterbox around it. The bitmap is centered at
// (w/2+panX, h/2+panY), scaled by fit*zoom, and rotated by angle.
func viewerPointInBitmap(x, y, w, h float32, bw, bh int, angle, zoom, panX, panY float32) bool {
	if bw <= 0 || bh <= 0 || w <= 0 || h <= 0 {
		return false
	}
	fit := viewerFitScale(bw, bh, angle, w, h)
	if fit <= 0 {
		return false
	}
	scale := fit * zoom
	if scale <= 0 {
		return false
	}
	rad := float64(angle) * math.Pi / 180
	cos := float32(math.Cos(rad))
	sin := float32(math.Sin(rad))
	dx := x - (w/2 + panX)
	dy := y - (h/2 + panY)
	lx := dx*cos + dy*sin
	ly := -dx*sin + dy*cos
	halfW := float32(bw) * scale / 2
	halfH := float32(bh) * scale / 2
	return float32(math.Abs(float64(lx))) <= halfW &&
		float32(math.Abs(float64(ly))) <= halfH
}

func (a *App) viewerPointInImage(x, y, w, h float32) bool {
	if a.viewer.Bitmap == nil || a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return false
	}
	bw, bh := a.viewer.Bitmap.Size()
	return viewerPointInBitmap(x, y, w, h, bw, bh, a.viewer.Angle,
		a.viewer.Zoom, a.viewer.PanX, a.viewer.PanY)
}

// clampViewerPan keeps at least a small strip of the image inside the canvas.
// Without it a drag can move the bitmap completely off-screen, leaving an
// empty canvas with no way back except the fit/center buttons.
func (a *App) clampViewerPan(w, h float32) {
	if a.viewer.Bitmap == nil || w <= 0 || h <= 0 {
		return
	}
	bw, bh := a.viewer.Bitmap.Size()
	fit := viewerFitScale(bw, bh, a.viewer.Angle, w, h)
	if fit <= 0 {
		return
	}
	boundsW, boundsH := viewerRotatedBounds(bw, bh, a.viewer.Angle)
	dispW := boundsW * fit * a.viewer.Zoom
	dispH := boundsH * fit * a.viewer.Zoom
	if dispW <= 0 || dispH <= 0 {
		return
	}
	minX := min(viewerPanMinVisible, dispW, w/2)
	minY := min(viewerPanMinVisible, dispH, h/2)
	cx := w/2 + a.viewer.PanX
	cy := h/2 + a.viewer.PanY
	cx = max(minX-dispW/2, min(cx, w-minX+dispW/2))
	cy = max(minY-dispH/2, min(cy, h-minY+dispH/2))
	a.viewer.PanX = cx - w/2
	a.viewer.PanY = cy - h/2
}

// viewerImmersive reports whether the viewer is filling the host window. It
// deliberately does not consult Win32 fullscreen: the viewer never owns that
// window mode.
func (a *App) viewerImmersive() bool {
	return a.viewer.Open && a.viewer.Immersive
}

// viewerInfoPanelWidth keeps the information card from taking a third of a
// compact window. The stored 300 DIP card remains at normal widths; below
// 1000 DIP it contracts to 28% of the window, with a 248 DIP floor.
func viewerInfoPanelWidth(windowW float32) float32 {
	if windowW > 0 && windowW < viewerInfoPanelCompactFrom {
		return max(viewerInfoPanelMin, windowW*viewerInfoPanelCompactRatio)
	}
	return viewerInfoPanelDefault
}

func viewerCanvasMetrics(w, h float32, immersive, info bool) (float32, float32) {
	if info && !immersive {
		w -= viewerInfoPanelWidth(w)
	}
	if !immersive {
		h -= 50 + 52
	}
	return w, h
}

// viewContext returns the window's context, or nil outside a view or a frame:
// a test that drives a gesture directly has none.
func viewContext() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}

// viewSize reports the current window's size when a view is being made.
func viewSize() (ui.Size, bool) {
	var sz ui.Size
	ok := true
	func() {
		defer func() {
			if recover() != nil {
				ok = false
			}
		}()
		sz = ui.Current().Size().Peek()
	}()
	return sz, ok
}

func (a *App) viewerCanvasSize() (float32, float32) {
	w, h := float32(1280), float32(800)
	if a.win != nil {
		cw, ch := a.win.ContentSize()
		w, h = float32(cw), float32(ch)
	} else if sz, ok := viewSize(); ok {
		// Only a running view knows the window's size; a goroutine decoding an
		// image keeps the default instead of asking for a context it has none of.
		w, h = sz.Width, sz.Height
	}
	return viewerCanvasMetrics(w, h, a.viewerImmersive(), a.viewer.ShowInfo)
}

// viewerPercent reports the real display scale against the original image
// dimensions, not the relative fit multiplier or the currently loaded preview.
// 100% therefore always means one original pixel per logical display pixel.
func (a *App) viewerPercent() int {
	if a.viewer.Bitmap == nil || a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return int(math.Round(float64(a.viewer.Zoom * 100)))
	}
	bw, bh := a.viewer.Bitmap.Size()
	refW, refH := a.viewerReferenceSize()
	w, h := a.viewerCanvasSize()
	if w <= 0 || h <= 0 {
		return 100
	}
	return viewerPercentValue(bw, bh, refW, refH, a.viewer.Angle, a.viewer.Zoom, w, h, a.viewerDeviceScale())
}

// viewerReferenceSize is the fixed pixel size of the original image. The
// bitmap on screen can be a 2560 preview or the original, but percentages must
// not change just because that bitmap was swapped.
func (a *App) viewerReferenceSize() (int, int) {
	it := a.viewer.Item
	if it != nil {
		if it.W > 0 && it.H > 0 {
			return it.W, it.H
		}
		if a.viewer.Info.Width > 0 && a.viewer.Info.Height > 0 {
			return a.viewer.Info.Width, a.viewer.Info.Height
		}
		if d := imageDims(it.Path, it.Mtime); d.W > 0 && d.H > 0 {
			return d.W, d.H
		}
	}
	if a.viewer.Info.Width > 0 && a.viewer.Info.Height > 0 {
		return a.viewer.Info.Width, a.viewer.Info.Height
	}
	if a.viewer.Bitmap != nil {
		return a.viewer.Bitmap.Size()
	}
	return 0, 0
}

func (a *App) viewerOverlay() {
	c := ui.Current()
	if !a.viewer.Open {
		if a.viewer.Player != nil || a.viewer.Item != nil {
			a.closeViewer()
		}
		return
	}
	// An empty viewer is a stale one, except while a cross-folder step is
	// opening the neighbour: the transition has no picture by design, and
	// closing it here would cancel the step about to fill it.
	if a.viewer.Item == nil && !a.viewer.StepBusy {
		a.closeViewer()
		return
	}
	// The viewer is a darkroom: neutral black chrome avoids tinting the
	// photograph, regardless of the gallery's light or dark appearance.
	th := c.Theme()
	ui.DialogBase(components.BindBool(&a.viewer.Open), func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.82)))
		panel.Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Overflow(s.Clip))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			a.viewerChrome(th)
		})
	})
}

// viewerChromeKey covers what decides the viewer's shape: which picture, which
// mode, and whether the bars show. Values inside the bars (zoom, position,
// quality readouts) are bound where they show instead, so stepping a picture
// or zooming never remakes the whole viewer.
type viewerChromeKey struct {
	ItemID         string
	ItemNil        bool
	StepBusy       bool
	StepTarget     string
	Immersive      bool
	ChromeVisible  bool
	ShowInfo       bool
	Video          bool
	Archive, Error bool
}

func (a *App) viewerChrome(th *ui.Theme) {
	key := a.memo(func() viewerChromeKey {
		it := a.viewer.Item
		k := viewerChromeKey{
			StepBusy: a.viewer.StepBusy, StepTarget: a.viewer.StepTarget,
			Immersive: a.viewerImmersive(), ChromeVisible: a.viewer.ChromeVisible,
			ShowInfo: a.viewer.ShowInfo,
		}
		if it == nil {
			k.ItemNil = true
			return k
		}
		k.ItemID = it.ID
		k.Video = it.Kind == "video"
		k.Archive = isArchivePath(it.Path)
		k.Error = a.viewer.Err != ""
		return k
	})
	ui.DynamicOn(key.Get, func(k viewerChromeKey) {
		it := a.viewer.Item
		// The bars carry derived labels, the status fade's side effect and the
		// control layout, so they follow the revision; the canvas and the info
		// panel below are bound and keep their place.
		a.perRevision(func() {
			it := a.viewer.Item
			immersive := a.viewerImmersive()
			if immersive {
				// The viewer fills the host window. Its title and controls are
				// transient overlays, never a Win32 fullscreen transition.
				if a.viewer.ChromeVisible {
					a.viewerHeader(it, th, true)
				}
			} else {
				a.viewerHeader(it, th, false)
			}
			_ = immersive
		})
		if k.Immersive {
			a.viewerCanvas(it, th)
		} else {
			ui.Row().Style(s.Grow(1)).Children(func() {
				a.viewerCanvas(it, th)
				if k.ShowInfo && it != nil {
					a.viewerInfoPanel(it, th)
				}
			})
		}
		a.perRevision(func() {
			it := a.viewer.Item
			if a.viewerImmersive() {
				if a.viewer.ChromeVisible {
					a.viewerFooter(it, th, true, false)
				} else {
					// The controls are gone; the readouts are not.
					a.viewerFooter(it, th, true, true)
				}
				return
			}
			a.viewerFooter(it, th, false, false)
		})
		a.viewerShortcuts(it)
	})
}

func (a *App) viewerHeader(it *Item, th *ui.Theme, floating bool) {
	t := a.tab()
	bar := ui.Row().Style(s.Height(50), s.Padding(8, 14, 8, 14), s.Gap(8))
	if floating {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
		bar.Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0),
			s.Background(th.Surface.Alpha(.94)),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.Border.Alpha(.6)),
		)
	} else {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		bar.Style(s.Background(th.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.Border.Alpha(.55)))
	}
	bar.Children(func() {
		if it == nil {
			// A cross-folder step in flight: the header says what is opening
			// instead of which picture is showing.
			// TODO(mygo 1.0): .TextColor(th.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			components.Icon(lucide.FolderOpen()).Style(s.Width(15), s.Height(15), s.TextColor(th.TextMuted))
			components.Text("正在打开 " + a.viewer.StepTarget + "…").FontSize(13.5).FontWeight(600).SingleLine().Ellipsis("…")
			return
		}
		icon := lucide.Image()
		if it.Kind == "video" {
			icon = lucide.Film()
		}
		// TODO(mygo 1.0): .Background(th.SurfaceHover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(30), s.Height(30), s.Radius(8), s.Background(th.SurfaceHover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(th.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			components.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(th.TextMuted))
		})
		title := ui.Column().Style(s.Grow(1), s.MinWidth(0))
		if !floating {
			title.DragWindow()
		}
		title.Children(func() {
			components.Text(it.Name).FontSize(13.5).FontWeight(600).SingleLine().Ellipsis("…")
			if t != nil {
				pos, total := viewerMediaPosition(t.Items, a.viewer.Item)
				if total == 0 {
					pos, total = a.viewer.Index+1, len(t.Items)
				}
				if total > 0 {
					components.Text(fmt.Sprintf("%d / %d", pos, total)).
						FontSize(10).TextColor(th.TextMuted)
				}
			}
		})
		// Starring from the viewer is the natural place for it: the photo is
		// open, and the grid may be scrolled far away from it.
		starLabel := "收藏 (Space)"
		starIcon := lucide.Star()
		if a.isFavorite(it.Path) {
			starLabel = "取消收藏 (Space)"
			starIcon = lucide.StarOff()
		}
		star := components.IconButton(starIcon, starLabel, components.IconButtonPlain)
		if a.isFavorite(it.Path) {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			star = star.Style(s.TextColor(th.Accent))
		}
		star.OnClick(func() {
			item := it
			a.later(func() { a.toggleViewerFavorite(item) })
		})
		if !floating {
			infoLabel := "显示信息 (I)"
			if a.viewer.ShowInfo {
				infoLabel = "隐藏信息 (I)"
			}
			info := components.IconButton(lucide.Info(), infoLabel, components.IconButtonPlain)
			if a.viewer.ShowInfo {
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				info = info.Style(s.TextColor(th.Accent))
			}
			info.OnClick(func() {
				a.viewerToggleInfo()
			})
		}
		immersiveLabel := "进入沉浸 (F11)"
		immersiveIcon := lucide.Fullscreen()
		if a.viewer.Immersive {
			immersiveLabel = "退出沉浸 (F11)"
			immersiveIcon = lucide.Minimize2()
		}
		components.IconButton(immersiveIcon, immersiveLabel, components.IconButtonPlain).OnClick(func() {
			a.viewerToggleImmersive()
		})
		components.IconButton(lucide.X(), "关闭查看器 (Esc)", components.IconButtonPlain).
			OnClick(a.closeViewer)
	})
}

func (a *App) viewerShortcuts(it *Item) {
	// Steps and escape stay alive during a cross-folder transition; the
	// picture-bound shortcuts below need a picture to act on.
	if it == nil {
		return
	}
	ui.Shortcut(0, ui.KeyLeft, func() { a.viewerStep(-1) })
	ui.Shortcut(0, ui.KeyRight, func() { a.viewerStep(1) })
	// Ctrl+arrows carry on into the neighbouring folder, the same move the
	// step buttons make at the ends. Shift+arrows seek in a video, so the
	// folder step takes the modifier nothing else uses.
	ui.Shortcut(ui.Ctrl, ui.KeyLeft, func() { a.viewerFolderStep(-1) })
	ui.Shortcut(ui.Ctrl, ui.KeyRight, func() { a.viewerFolderStep(1) })
	// Windows mouse side buttons arrive as back/forward keys. The settings page
	// records each direction's click and long-press shortcut, including vendor
	// drivers that send a different named key.
	a.viewerSideShortcuts()
	if !a.viewerImmersive() {
		// The info panel is deliberately absent in immersive viewer mode; F11
		// returns to the windowed layout where it can be shown again.
		ui.Shortcut(0, ui.KeyI, func() { a.viewerToggleInfo() })
	}
	ui.Shortcut(0, ui.KeyF11, func() { a.viewerToggleImmersive() })
	if it.Kind == "video" {
		// Space plays a video, so starring a video uses Shift+Space; an image
		// has no transport control to compete with.
		ui.Shortcut(ui.Shift, ui.KeySpace, func() { a.toggleViewerFavorite(it) })
		ui.Shortcut(0, ui.KeySpace, func() { a.viewerTogglePlay() })
		ui.Shortcut(0, ui.KeyJ, func() { a.viewerSeekBy(-10 * time.Second) })
		ui.Shortcut(0, ui.KeyL, func() { a.viewerSeekBy(10 * time.Second) })
		ui.Shortcut(0, ui.KeyM, func() { a.viewerToggleMute() })
		ui.Shortcut(ui.Shift, ui.KeyLeft, func() { a.viewerSeekBy(-10 * time.Second) })
		ui.Shortcut(ui.Shift, ui.KeyRight, func() { a.viewerSeekBy(10 * time.Second) })
		return
	}
	ui.Shortcut(0, ui.KeySpace, func() { a.toggleViewerFavorite(it) })
	ui.Shortcut(0, ui.KeyEqual, func() { a.viewerZoom(1.25) })
	// "+" is Shift+"=" on a US keyboard; accept both spellings.
	ui.Shortcut(ui.Shift, ui.KeyEqual, func() { a.viewerZoom(1.25) })
	ui.Shortcut(0, ui.KeyMinus, func() { a.viewerZoom(0.8) })
	ui.Shortcut(0, ui.Key0, func() { a.viewerReset() })
	ui.Shortcut(0, ui.Key1, func() { a.viewerActualSize() })
	ui.Shortcut(0, ui.KeyC, func() { a.viewerCenter() })
	ui.Shortcut(0, ui.KeyR, func() { a.viewerRotate(90) })
	ui.Shortcut(ui.Shift, ui.KeyR, func() { a.viewerRotate(-90) })
}

// viewerFooter draws the control bar. compact draws only the resident readouts:
// in the immersive layout the controls fade with the pointer, but what the
// picture is showing and how the neighbour preload is going stay on screen.
// It reports whether anything was drawn, so the caller can skip an empty row.
func (a *App) viewerFooter(it *Item, th *ui.Theme, floating, compact bool) bool {
	if it == nil {
		// No picture to control while a cross-folder step is in flight.
		return false
	}
	if compact {
		stats := a.viewerStatusItems()
		if len(stats) == 0 {
			return false
		}
		if !a.revealViewerStatus(stats) {
			return false
		}
		bar := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, 16, 16, 16), s.Gap(8)).PassThrough(true)
		bar.Children(func() {
			a.drawViewerStatsFloat(th)
		})
		return true
	}
	a.viewerStatusChrome = true
	bar := ui.Row().Style(s.Height(52), s.Padding(8, 12, 8, 12), s.Gap(4))
	if floating {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Absolute is an attribute now: put s.Position(s.Absolute) in the element's Style, given a signal or a function of the state
		bar.Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(th.Surface.Alpha(.94)),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(th.Border.Alpha(.6)),
		)
	} else {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		bar.Style(s.Background(th.Surface), s.BorderWidth(1, 0, 0, 0), s.BorderColor(th.Border.Alpha(.55)))
	}
	bar.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if it.Kind == "video" {
			a.viewerVideoControls(it, th)
		} else {
			a.viewerImageControls(th)
			ui.Spacer()
		}
		a.viewerNavControls(it, th)
	})
	return true
}

func (a *App) viewerImageControls(th *ui.Theme) {
	a.drawViewerStats(th)
	components.IconButton(lucide.ZoomOut(), "缩小 (−)", components.IconButtonPlain).
		OnClick(func() { a.viewerZoom(0.8) })
	components.IconButton(lucide.ZoomIn(), "放大 (+, =)", components.IconButtonPlain).
		OnClick(func() { a.viewerZoom(1.25) })
	components.IconButton(lucide.Maximize2(), "适合窗口 (0)", components.IconButtonPlain).
		OnClick(a.viewerReset)
	components.IconButton(lucide.ScanLine(), "实际大小 1:1 (1)", components.IconButtonPlain).
		OnClick(a.viewerActualSize)
	components.IconButton(lucide.Crosshair(), "居中图片 (C)", components.IconButtonPlain).
		OnClick(a.viewerCenter)
	components.IconButton(lucide.RotateCw(), "顺时针旋转 (R)", components.IconButtonPlain).
		OnClick(func() { a.viewerRotate(90) })
	// TODO(mygo 1.0): .Background(th.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(1), s.Height(20), s.Background(th.Border), s.Margin(2, 6))
}

func (a *App) viewerVideoControls(it *Item, th *ui.Theme) {
	p := a.viewer.Player
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p == nil {
		ui.Spacer()
		return
	}
	playing := p.Playing()
	playIcon, playLabel := lucide.Play(), "播放 (Space)"
	if playing {
		playIcon, playLabel = lucide.Pause(), "暂停 (Space)"
	}
	components.IconButton(playIcon, playLabel, components.IconButtonPlain).OnClick(func() {
		a.viewerTogglePlay()
	})
	components.IconButton(lucide.Rewind(), "后退 10 秒 (J)", components.IconButtonPlain).
		OnClick(func() { a.viewerSeekBy(-10 * time.Second) })
	components.IconButton(lucide.FastForward(), "前进 10 秒 (L)", components.IconButtonPlain).
		OnClick(func() { a.viewerSeekBy(10 * time.Second) })

	pos, dur := p.Position(), p.Duration()
	if dur > 0 && pos > dur {
		pos = dur
	}
	components.Text(fmt.Sprintf("%s / %s", formatClock(pos), formatClock(dur))).
		FontSize(10.5).TextColor(th.TextMuted).SingleLine().Width(104)

	durSec := dur.Seconds()
	sliderDisabled := durSec <= 0
	if durSec <= 0 {
		durSec = 1
	}
	now := time.Now()
	if !a.viewer.DraggingSeek && now.After(a.viewer.SeekUntil) {
		a.viewer.SeekSeconds = math.Max(0, math.Min(durSec, pos.Seconds()))
	}
	ui.Box().Style(s.Grow(1), s.MinWidth(70), s.Height(24)).Children(func() {
		slider := components.Slider(&a.viewer.SeekSeconds, 0, durSec)
		slider.Label("播放进度").FillWidth()
		if sliderDisabled {
			slider.Disabled(true)
		}
		if slider.Changed() {
			a.viewer.SeekUntil = time.Now().Add(700 * time.Millisecond)
			a.viewerSeekTo(a.viewer.SeekSeconds)
		}
		_, _, held := slider.Dragged()
		a.viewer.DraggingSeek = held
	})

	rateLabel := fmt.Sprintf("%g×", p.Rate())
	if p.Rate() == 1 {
		rateLabel = "1×"
	}
	speed := components.Button(rateLabel, components.ButtonGhost).
		Style(s.Width(44), s.Height(28), s.Padding(0, 6), s.Radius(7)).
		Tooltip("播放速度")
	speed.OnClick(func() {
		a.viewerCycleRate()
	})

	muteIcon, muteLabel := lucide.Volume2(), "静音 (M)"
	if p.Muted() {
		muteIcon, muteLabel = lucide.VolumeX(), "取消静音 (M)"
	}
	components.IconButton(muteIcon, muteLabel, components.IconButtonPlain).OnClick(func() {
		a.viewerToggleMute()
	})
	loopIcon := lucide.Repeat()
	if a.settings.LoopVideo {
		loopIcon = lucide.Repeat1()
	}
	loop := components.IconButton(loopIcon, "循环播放", components.IconButtonPlain)
	if a.settings.LoopVideo {
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		loop = loop.Style(s.TextColor(th.Accent))
	}
	// TODO(mygo 1.0): this handler changes a.settings.LoopVideo, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	loop.OnClick(func() {
		a.settings.LoopVideo = !a.settings.LoopVideo
		_ = saveSettings(a.settings)
		p.SetLoop(a.settings.LoopVideo)
		a.refresh()
	})
}

func (a *App) viewerNavControls(it *Item, th *ui.Theme) {
	_ = it
	_ = th
	pos, total := 0, 0
	inArchive := false
	if t := a.tab(); t != nil {
		pos, total = viewerMediaPosition(t.Items, a.viewer.Item)
		inArchive = isArchivePath(t.Path)
	}
	atStart := pos <= 1
	atEnd := total == 0 || pos >= total

	// At the ends the step becomes a folder step: the viewer carries on into
	// the neighbouring folder rather than stopping, which is how a folder of
	// photos is read as one run. The label says so, so the button never
	// silently means something else. Inside an archive the neighbours are
	// the containers beside it.
	prevKind, nextKind := "上一文件夹", "下一文件夹"
	if inArchive {
		prevKind, nextKind = "上一压缩包", "下一压缩包"
	}
	prevLabel, prevIcon := "上一张 (←)", lucide.ChevronLeft()
	prevDisabled := atStart
	if atStart {
		if !a.viewerFolderStepPossible(-1) {
			prevDisabled = true
		} else {
			prevLabel, prevIcon = prevKind+"的最后一张 (Ctrl+←)", lucide.ChevronsLeft()
			prevDisabled = false
		}
	}
	nextLabel, nextIcon := "下一张 (→)", lucide.ChevronRight()
	nextDisabled := atEnd
	if atEnd {
		if !a.viewerFolderStepPossible(1) {
			nextDisabled = true
		} else {
			nextLabel, nextIcon = nextKind+"的第一张 (Ctrl+→)", lucide.ChevronsRight()
			nextDisabled = false
		}
	}

	prev := components.IconButton(prevIcon, prevLabel, components.IconButtonPlain).
		Disabled(prevDisabled)
	prev.OnClick(func() {
		if atStart {
			a.viewerFolderStep(-1)
		} else {
			a.viewerStep(-1)
		}
	})
	next := components.IconButton(nextIcon, nextLabel, components.IconButtonPlain).
		Disabled(nextDisabled)
	next.OnClick(func() {
		if atEnd {
			a.viewerFolderStep(1)
		} else {
			a.viewerStep(1)
		}
	})
}

// viewerFolderStepPossible reports whether there is a neighbouring folder to
// carry on into. It reads only the parent's listing, which is cheap and
// already cached by the file system.
func (a *App) viewerFolderStepPossible(dir int) bool {
	t := a.tab()
	if t == nil || t.Path == "" || isRemotePath(t.Path) || isFavoritesPath(t.Path) {
		return false
	}
	res := (FS{}).Sibling(t.Path, dir, a.settings.ShowHidden)
	// A package sibling lands on a virtual root that never equals the tab's
	// path; a folder sibling is skipped when it is where we already are.
	if !res.Found || res.Path == "" {
		return false
	}
	return !strings.EqualFold(res.Path, t.Path) &&
		!(isArchivePath(res.Path) && isArchivePath(t.Path) && strings.EqualFold(archivePartsRoot(res.Path), archivePartsRoot(t.Path)))
}

// archivePartsRoot is the container half of a virtual archive path, for
// comparisons where the entry inside does not matter.
func archivePartsRoot(p string) string {
	if c, _, err := archiveParts(p); err == nil {
		return strings.ToLower(filepath.Clean(c))
	}
	return ""
}

// viewerFolderStep moves the viewer into the neighbouring folder: the last
// picture going back, the first going forward. The tab follows, so the grid
// and the viewer stay on the same folder.
//
// The neighbour's listing is read in the background: for a package that
// means opening the container and walking its index, and doing that between
// the key press and the repaint froze the viewer on exactly the switch the
// user was waiting for. The canvas shows the loading transition instead, and
// the browse lands when it lands.
func (a *App) viewerFolderStep(dir int) {
	t := a.tab()
	if t == nil || t.Path == "" {
		return
	}
	if a.viewer.StepBusy {
		// One neighbour at a time: the browse under way decides what the next
		// step works from, so queueing another would only pile up work that
		// the first result makes stale.
		return
	}
	res := (FS{}).Sibling(t.Path, dir, a.settings.ShowHidden)
	if !res.Found || res.Path == "" || strings.EqualFold(res.Path, t.Path) {
		return
	}
	a.viewer.StepBusy = true
	a.viewer.StepTarget = displayName(res.Path)
	// The transition replaces the picture immediately: the old neighbours no
	// longer matter, the preload cache is rebuilt when the listing lands.
	a.cancelViewerHold()
	a.clearViewerHover()
	a.clearViewerFullRes()
	a.clearViewerPendingActualSize()
	a.releaseViewerOwnedBitmap(true)
	if a.viewer.Player != nil {
		a.viewer.Player.Close()
		a.viewer.Player = nil
	}
	if a.viewer.ArchiveVideoCleanup != nil {
		a.viewer.ArchiveVideoCleanup()
		a.viewer.ArchiveVideoCleanup = nil
	}
	a.viewer.Item = nil
	a.viewer.Bitmap = nil
	a.viewer.BitmapOwned = false
	a.viewer.Placeholder = nil
	a.viewer.Player = nil
	a.viewer.Loading = true
	a.viewer.Err = ""
	a.viewer.VideoReady = false
	a.viewer.InfoReady = false
	dropArchiveVideos()
	a.refresh()

	source := t.Path
	history := append([]string(nil), t.History...)
	gen := t.Gen
	go func() {
		listing := (FS{}).Browse(BrowseRequest{
			Path:       res.Path,
			Recursive:  a.settings.Recursive || isArchivePath(res.Path),
			Sort:       t.Sort,
			Desc:       t.Desc,
			ShowHidden: a.settings.ShowHidden,
			ShowOther:  a.settings.ShowOther,
			Limit:      6000,
			// The step needs the picture list to pick the first/last from; the
			// grid behind the viewer settles its layout when it reloads. Inside
			// an archive the probe would decompress every picture's header
			// between the key press and the switch.
			SkipDims: true,
		})
		a.update(func() {
			// The viewer may have closed, or another step may have started,
			// while this browse was out.
			if !a.viewer.Open || !a.viewer.StepBusy || a.viewer.StepTarget != displayName(res.Path) {
				a.viewer.StepBusy = false
				return
			}
			cur := a.tab()
			if cur == nil || !strings.EqualFold(cur.Path, source) {
				// The tab has moved on; this step is stale.
				a.viewer.StepBusy = false
				return
			}
			_ = gen
			if listing.Error != "" || len(listing.Items) == 0 {
				a.viewer.StepBusy = false
				a.viewer.Loading = false
				a.viewer.Err = "无法打开 " + a.viewer.StepTarget
				a.viewer.StepTarget = ""
				a.refresh()
				return
			}
			var media []*Item
			for _, item := range listing.Items {
				if isMediaKind(item.Kind) {
					media = append(media, item)
				}
			}
			if len(media) == 0 {
				a.viewer.StepBusy = false
				a.viewer.Loading = false
				a.viewer.Err = a.viewer.StepTarget + " 内没有图片或视频"
				a.viewer.StepTarget = ""
				a.refresh()
				return
			}
			target := media[0]
			idx := 0
			if dir < 0 {
				target = media[len(media)-1]
			}
			for i, item := range listing.Items {
				if item.ID == target.ID {
					idx = i
					break
				}
			}

			// Switch the tab first, so the grid behind the viewer already
			// shows the folder the picture belongs to.
			cur.History = history
			cur.History = append(cur.History, source)
			if len(cur.History) > 40 {
				cur.History = cur.History[len(cur.History)-40:]
			}
			cur.Path = res.Path
			cur.Name = displayName(res.Path)
			cur.Selected = map[string]bool{}
			cur.Anchor = ""
			cur.MultiSelect = false
			cur.pendingSelect = ""
			// The override belongs to the place being viewed; the neighbour
			// re-arms its own default.
			cur.RecursiveOverride = nil
			if isArchivePath(res.Path) {
				cur.RecursiveOverride = &recursiveOverrideTrue
			}
			cur.Scroll.ScrollTo(0, 0)
			cur.Gen++
			cur.Loading = false
			cur.Err = ""
			cur.Result = listing
			cur.All = listing.Items
			cur.Items = listing.Items
			a.centeredFolderTree = ""

			a.viewer.StepBusy = false
			a.viewer.StepTarget = ""
			a.viewer.Index = idx
			a.viewer.Item = target
			a.viewer.Zoom = 1
			a.viewer.Angle = 0
			a.viewer.PanX = 0
			a.viewer.PanY = 0
			if win := a.win; win != nil {
				a.setWindowTitle(cur)
			}
			a.loadViewerMedia(target)
			a.persist()
			a.refresh()
		})
	}()
}

func (a *App) cancelViewerHold() {
	a.viewer.HoldActive = false
	a.viewer.HoldButton = -1
	a.viewer.HoldAt = time.Time{}
}

// dragViewer applies a real pointer movement. MyGo reports held=true for a
// stationary primary press too, so zero movement must not cancel the pending
// long-press actual-size transition. While a peek holds the picture at 100%,
// the same drag pans it, which is what makes the glance usable on a big photo.
func (a *App) dragViewer(dx, dy, w, h float32) {
	if dx == 0 && dy == 0 {
		return
	}
	if a.viewer.Peeking {
		a.viewer.PanX += dx
		a.viewer.PanY += dy
		a.clampViewerPan(w, h)
		a.refresh()
		return
	}
	a.clearViewerPendingActualSize()
	a.viewer.PanX += dx
	a.viewer.PanY += dy
	a.clampViewerPan(w, h)
}

func (a *App) beginViewerHold(button int, x, y float32, at time.Time) {
	if button != 0 && button != 1 {
		return
	}
	a.viewer.HoldActive = true
	a.viewer.HoldButton = button
	a.viewer.HoldAt = at
	a.viewer.HoldX = x
	a.viewer.HoldY = y
	// The gesture fires once the delay has passed. A timer asks for the frame
	// that shows it; the canvas also checks on every build, which covers a
	// caller that started the hold outside a window.
	if c := viewContext(); c != nil {
		if delay := viewerHoldDelay - c.Now().Sub(at); delay > 0 {
			c.After(delay, func() {
				if a.viewer.HoldActive {
					a.finishViewerHold()
					a.refresh()
				}
			})
		}
	}
}

func (a *App) moveViewerHold(x, y float32) {
	if !a.viewer.HoldActive {
		return
	}
	dx, dy := x-a.viewer.HoldX, y-a.viewer.HoldY
	if dx*dx+dy*dy > viewerHoldSlop*viewerHoldSlop {
		a.cancelViewerHold()
	}
}

func (a *App) endViewerHold(button int, canceled bool) {
	if a.viewer.Peeking && (canceled || button == a.viewer.PeekButton) {
		// The button that started the peek came up, or the system took it.
		a.endViewerPeek()
	}
	if !a.viewer.HoldActive {
		return
	}
	if canceled || button == a.viewer.HoldButton {
		a.cancelViewerHold()
	}
}

// finishViewerHold turns a stationary long press into a pointer-anchored jump
// to 100% on the primary button, and a fit-and-center reset on the secondary
// button. If the image already displays at 100% or more, the primary gesture
// does nothing. The secondary gesture ignores the pointer position entirely.
func (a *App) finishViewerHold() {
	if !a.viewer.HoldActive {
		return
	}
	w, h := a.viewerCanvasSize()
	now := time.Now()
	if c := viewContext(); c != nil {
		now = c.Now()
	}
	if now.Sub(a.viewer.HoldAt) < viewerHoldDelay {
		return
	}
	button, x, y := a.viewer.HoldButton, a.viewer.HoldX, a.viewer.HoldY
	mode := a.settings.ViewerHoldZoom
	a.cancelViewerHold()
	if button == 0 {
		switch mode {
		case "off":
			// The gesture is turned off: a long press does nothing.
		case "jump":
			a.viewerActualSizeAt(x, y, w, h)
		default: // peek
			a.beginViewerPeek(x, y, w, h)
		}
	} else if button == 1 {
		switch a.settings.ViewerHoldFit {
		case "off":
			// The gesture is turned off: a long press does nothing.
		case "fit":
			a.viewerFit()
		default: // peek
			a.beginViewerFitPeek()
		}
	}
}

// beginViewerFitPeek fits the whole picture for as long as the button is held,
// saving the view it came from. Releasing restores it, so the gesture is a look
// at the whole frame rather than a change of state.
func (a *App) beginViewerFitPeek() {
	if a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	a.saveViewerPeekState()
	a.viewer.Peeking = true
	a.viewer.PeekButton = 1
	a.viewer.Zoom = 1
	a.viewer.PanX = 0
	a.viewer.PanY = 0
	a.viewer.OneToOne = false
	a.clearViewerPendingActualSize()
	a.refresh()
}

// beginViewerPeek jumps to 100% for as long as the button is held, saving the
// view it came from. Releasing restores it, so a long press is a glance at the
// pixels rather than a change of state.
func (a *App) beginViewerPeek(x, y, w, h float32) {
	if a.viewer.Bitmap == nil || a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	a.saveViewerPeekState()
	a.viewer.Peeking = true
	a.viewer.PeekButton = 0
	a.viewerActualSizeAt(x, y, w, h)
}

// saveViewerPeekState records the view a peek starts from, so releasing can put
// it back exactly.
func (a *App) saveViewerPeekState() {
	a.viewer.PeekZoom = a.viewer.Zoom
	a.viewer.PeekPanX = a.viewer.PanX
	a.viewer.PeekPanY = a.viewer.PanY
	a.viewer.PeekAngle = a.viewer.Angle
	a.viewer.PeekOneToOne = a.viewer.OneToOne
}

// endViewerPeek restores the view a peek came from. A press that never reached
// 100% changed nothing, so restoring is harmless either way.
func (a *App) endViewerPeek() {
	if !a.viewer.Peeking {
		return
	}
	a.viewer.Peeking = false
	a.viewer.Zoom = a.viewer.PeekZoom
	a.viewer.PanX = a.viewer.PeekPanX
	a.viewer.PanY = a.viewer.PeekPanY
	a.viewer.Angle = a.viewer.PeekAngle
	a.viewer.OneToOne = a.viewer.PeekOneToOne
	a.clearViewerPendingActualSize()
	a.refresh()
}

// showViewerCursor gives the pointer its own idle clock. Moving over the
// canvas wakes it even when the floating bars are hidden, so the two
// visibility states cannot strand a hidden cursor.
func (a *App) showViewerCursor() {
	if a.wakeViewerCursor() {
		a.refresh()
	}
}

// wakeViewerCursor extends the cursor's idle clock and reports whether it
// changed from hidden to visible. Input handlers and the chrome ticker both use
// it, so the cursor wakes whether a pointer event reaches the canvas or only
// the physical pointer moved.
func (a *App) wakeViewerCursor() bool {
	if !a.viewer.Open || !a.viewer.Immersive {
		return false
	}
	a.viewer.CursorUntil = time.Now().Add(viewerCursorIdle)
	if !a.viewer.CursorVisible {
		a.viewer.CursorVisible = true
		if a.win != nil {
			restoreCursorOverWindow(a.win.NativeHandle())
		}
		return true
	}
	return false
}

func viewerCursorShouldHide(immersive, visible bool, now, until time.Time) bool {
	return immersive && visible && !now.Before(until)
}

func viewerCursorMoved(tracked bool, x0, y0, x, y int32) bool {
	return tracked && (x != x0 || y != y0)
}

func (a *App) viewerCanvas(it *Item, th *ui.Theme) {
	c := ui.Current()
	if it == nil {
		// A cross-folder step in flight: the loading canvas, with the place
		// being opened as the message. No picture exists yet.
		ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, s.Palette.Background, 0)
				msg := "正在载入…"
				if a.viewer.StepTarget != "" {
					msg = "正在打开 " + a.viewer.StepTarget + "…"
				}
				w := measureText(msg, 13, 400)
				drawInterfaceText(p, r.X+(r.W-w)/2, r.Y+r.H/2, msg, 13, 0, s.RGBA(230, 230, 235, 255))
			})
		})
		return
	}
	ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		canvasW, canvasH := a.viewerCanvasSize()
		// A hold started before this build and past its delay fires here, which
		// is what shows the gesture on the frame that follows the press.
		if a.viewer.HoldActive {
			a.finishViewerHold()
		}
		box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Focusable().Label("媒体查看器")
		box.Style(s.When(a.memo(func() bool {
			return a.viewerImmersive() && !a.viewer.CursorVisible
		}), s.Cursor(s.CursorNone)))
		// The canvas follows the revision in place: zoom, pan, rotation, a
		// bitmap arriving or the readouts changing repaint without a remake.
		// A long press that came due fires here, as it did when the canvas was
		// rebuilt every frame.
		ui.Effect(func() {
			a.viewRev.Get()
			if a.viewer.HoldActive {
				a.finishViewerHold()
			}
			box.Repaint()
		})
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			switch {
			case it.Kind == "video" && a.viewer.Player != nil:
				p.Fill(r, s.Palette.Background, 0)
				if !a.viewer.Player.Ready() {
					msg := "正在载入视频…"
					if err := a.viewer.Player.Err(); err != nil {
						msg = err.Error()
					}
					w := measureText(msg, 13, 400)
					drawInterfaceText(p, r.X+(r.W-w)/2, r.Y+r.H/2, msg, 13, 0, s.RGBA(230, 230, 235, 255))
				}
			case a.viewer.Bitmap == nil && a.viewer.Placeholder != nil:
				bw, bh := a.viewer.Placeholder.Size()
				if bw > 0 && bh > 0 {
					fit := viewerFitScale(bw, bh, a.viewer.Angle, r.W, r.H)
					s := fit
					cx := r.X + r.W/2
					cy := r.Y + r.H/2
					w, h := float32(bw), float32(bh)
					p.Transform(ui.Scaling(s, s).Then(ui.Rotation(a.viewer.Angle)).Then(ui.Translation(cx, cy)).Around(0, 0), func() {
						p.Image(a.viewer.Placeholder, ui.Rect{X: -w / 2, Y: -h / 2, W: w, H: h}, ui.FillBox)
					})
				}
				if a.viewer.Err != "" {
					// The picture never arrived and the grid tile is standing
					// in for it: dim the stand-in and say why, instead of
					// showing a tile that will never become the real thing.
					p.Fill(r, s.RGBA(0, 0, 0, 0.62), 0)
					drawViewerCenteredText(p, r, a.viewer.Err, s.RGBA(240, 210, 210, 255))
				}
			case a.viewer.Bitmap == nil:
				p.Fill(r, s.Palette.Background, 0)
				msg := "正在载入…"
				if a.viewer.StepTarget != "" {
					// A cross-folder step in flight: name the place being opened,
					// so the wait reads as "the switch is under way" and not as
					// "this image is slow".
					msg = "正在打开 " + a.viewer.StepTarget + "…"
				}
				if a.viewer.Err != "" {
					msg = a.viewer.Err
				}
				w := measureText(msg, 13, 400)
				drawInterfaceText(p, r.X+(r.W-w)/2, r.Y+r.H/2, msg, 13, 0, s.RGBA(230, 230, 235, 255))
			default:
				bw, bh := a.viewer.Bitmap.Size()
				if bw <= 0 || bh <= 0 {
					return
				}
				p.Fill(r, s.Palette.Background, 0)
				fit := viewerFitScale(bw, bh, a.viewer.Angle, r.W, r.H)
				s := fit * a.viewer.Zoom
				cx := r.X + r.W/2 + a.viewer.PanX
				cy := r.Y + r.H/2 + a.viewer.PanY
				w, h := float32(bw), float32(bh)
				p.Transform(ui.Scaling(s, s).Then(ui.Rotation(a.viewer.Angle)).Then(ui.Translation(cx, cy)).Around(0, 0), func() {
					p.Image(a.viewer.Bitmap, ui.Rect{X: -w / 2, Y: -h / 2, W: w, H: h}, ui.FillBox)
				})
			}
		})
		if a.viewer.Player != nil {
			ui.Video(a.viewer.Player).Fit(ui.Contain).Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill)).IgnoreInput(true)
		}
		if it.Kind == "video" {
			// The video branch returns before the image canvas handler below.
			// Without its own handler, moving over the video never woke the
			// independently timed cursor, leaving the pointer hidden over a
			// playing video. The physical-pointer ticker is a second net for
			// events the video layer consumes.
			box.OnPointerMove(func(x, y float32) { a.showViewerCursor() })
			box.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind != ui.PointerRelease || ev.Button != 0 {
					return
				}
				if ev.Clicks == 2 {
					a.viewerToggleImmersive()
				} else {
					a.viewerTogglePlay()
				}
			})
			return
		}
		box.OnPointerMove(func(x, y float32) {
			a.showViewerCursor()
			a.updateViewerHover(x, y, canvasW, canvasH)
			a.moveViewerHold(x, y)
		})
		box.OnScroll(func(ev ui.ScrollEvent) bool {
			a.showViewerCursor()
			if ev.Precise {
				a.clearViewerPendingActualSize()
				a.viewer.PanX -= ev.DX
				a.viewer.PanY -= ev.DY
				a.clampViewerPan(canvasW, canvasH)
				a.refresh()
				return true
			}
			// A wheel tick zooms around the pointer, as the old input handler
			// did; the pointer is the canvas centre when it is not known.
			cx, cy := ev.X, ev.Y
			if ev.DY < 0 {
				a.viewerZoomAt(1.12, cx, cy, canvasW, canvasH)
			} else if ev.DY > 0 {
				a.viewerZoomAt(0.89, cx, cy, canvasW, canvasH)
			}
			return true
		})
		box.OnPinch(func(p ui.Pinch) {
			a.showViewerCursor()
			if p.Scale > 0 {
				a.viewerZoomAt(p.Scale, p.X, p.Y, canvasW, canvasH)
			}
		})
		box.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				a.showViewerCursor()
				a.beginViewerHold(ev.Button, ev.X, ev.Y, c.Now())
				// beginViewerHold arms the timer that fires the gesture.
			case ui.PointerRelease:
				a.endViewerHold(ev.Button, false)
			}
		})
	})
	_ = th
}

func (a *App) viewerInfoPanel(it *Item, th *ui.Theme) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW := c.Size().Peek().Width
	// TODO(mygo 1.0): .Width(viewerInfoPanelWidth(winW)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(th.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(th.Border.Alpha(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): a border's sides are an attribute in 1.0: s.BorderWidth(s.Pad(top, end, bottom, start).Logical()) for sides that swap right to left
	ui.Column().Style(
		s.Width(viewerInfoPanelWidth(winW)), s.Height(s.Fill),
		s.Background(th.Surface), s.BorderColor(th.Border.Alpha(.7)),
		s.BorderWidth(s.Pad(0, 0, 0, 1).Logical()),
		s.Padding(12, 14), s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(th.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			components.Icon(lucide.Info()).Style(s.Width(14), s.Height(14), s.TextColor(th.TextMuted))
			components.Text("信息").FontSize(12).FontWeight(600)
			ui.Spacer()
			components.IconButton(lucide.X(), "隐藏信息 (I)", components.IconButtonPlain).
				OnClick(a.viewerToggleInfo)
		})

		ui.Column().Style(s.Gap(3)).Children(func() {
			components.Text(it.Name).FontSize(13.5).FontWeight(600).SingleLine().Ellipsis("…").Tooltip(it.Name)
			components.Text(it.Path).FontSize(9.5).TextColor(th.TextMuted).SingleLine().Ellipsis("…").Tooltip(it.Path)
		})

		// A glanceable summary replaces the old stack of identical label/value
		// paragraphs. Dimensions and weight are the two facts a viewer reads
		// before opening the disclosure sections below.
		ui.Row().Style(s.Gap(16)).Children(func() {
			if it.Kind == "video" {
				_, _, dur := a.viewerVideoSummary()
				infoMetric("时长", formatClock(dur))
				infoMetric("大小", (MediaSvc{}).FormatSize(it.Size))
			} else {
				infoMetric("尺寸", a.viewerImageDimensions(it))
				infoMetric("大小", (MediaSvc{}).FormatSize(it.Size))
			}
		})
		ui.Divider()

		ui.ScrollView().Style(s.Grow(1)).Scrollbars(true).Children(func() {
			ui.Column().Style(s.Gap(11)).Children(func() {
				infoSection("文件")
				infoDetailRow("格式", infoFormat(it))
				infoDetailRow("修改时间", (AppSvc{}).FormatTime(it.Mtime))
				if it.Kind == "video" {
					a.viewerVideoInfoDetails()
				} else if a.viewer.InfoReady {
					infoSection("图像")
					switch {
					case a.viewer.FullResUnsupported:
						infoDetailRow("清晰度", "2560 预览")
					case a.viewer.FullResReady:
						infoDetailRow("清晰度", "全分辨率")
					case a.viewer.FullResLoading:
						infoDetailRow("清晰度", "正在载入全分辨率…")
					}
					if len(a.viewer.Info.Exif) == 0 {
						components.Text("没有可读取的拍摄参数").FontSize(10).TextColor(th.TextMuted)
					}
					for _, kv := range a.viewer.Info.Exif {
						infoDetailRow(kv.K, kv.V)
					}
				} else {
					components.Text("正在读取元数据…").FontSize(10.5).TextColor(th.TextMuted)
				}
			})
		})

		ui.Divider()
		ui.Row().Style(s.Gap(6)).Children(func() {
			// "定位" needs a file on disk. An archive entry and a file on a
			// share are both virtual paths with nothing for Explorer to
			// select, so the middle action copies the file itself instead of
			// revealing nothing. The row keeps its order and weight so it does
			// not shift between locations.
			noDiskPath := isArchivePath(it.Path) || isRemotePath(it.Path)
			viewerInfoAction(th, "打开", lucide.ExternalLink, true, func() {
				if err := (AppSvc{}).OpenExternal(it.Path); err != nil {
					a.showError(err.Error())
				}
			}).Style(s.Grow(1))
			if noDiskPath {
				viewerInfoAction(th, "复制文件", lucide.Copy, false, func() {
					if err := (AppSvc{}).CopyFile(it.Path); err != nil {
						a.showError(err.Error())
					}
				}).Style(s.Grow(1))
			} else {
				viewerInfoAction(th, "定位", lucide.FolderOpen, false, func() {
					if err := (AppSvc{}).Reveal(it.Path); err != nil {
						a.showError(err.Error())
					}
				}).Style(s.Grow(1))
			}
			viewerInfoAction(th, "复制路径", lucide.Copy, false, func() {
				if err := (AppSvc{}).CopyText(it.Path); err != nil {
					a.showError(err.Error())
				}
			}).Style(s.Grow(1))
		})
	})
}

func (a *App) viewerImageDimensions(it *Item) string {
	w, h := it.W, it.H
	if a.viewer.InfoReady && a.viewer.Info.Width > 0 && a.viewer.Info.Height > 0 {
		w, h = a.viewer.Info.Width, a.viewer.Info.Height
	}
	if w <= 0 || h <= 0 {
		return "—"
	}
	return fmt.Sprintf("%d × %d", w, h)
}

func (a *App) viewerVideoSummary() (w, h int, dur time.Duration) {
	p := a.viewer.Player
	meta := a.viewer.Video
	if p != nil {
		if p.Ready() {
			w, h = p.Size()
		}
		dur = p.Duration()
	}
	if w <= 0 || h <= 0 {
		w, h = meta.Width, meta.Height
	}
	if dur <= 0 && meta.DurationMS > 0 {
		dur = time.Duration(meta.DurationMS) * time.Millisecond
	}
	return w, h, dur
}

func (a *App) viewerVideoInfoDetails() {
	w, h, dur := a.viewerVideoSummary()
	meta := a.viewer.Video
	res := "—"
	if w > 0 && h > 0 {
		res = fmt.Sprintf("%d × %d", w, h)
	}
	infoDetailRow("分辨率", res)
	if !a.viewer.VideoReady {
		components.Text("正在读取视频元数据…").FontSize(10.5).TextColor(s.Palette.TextMuted)
		return
	}
	fps := "—"
	if meta.FPS > 0 {
		fps = fmt.Sprintf("%.1f fps", meta.FPS)
	}
	infoDetailRow("帧率", fps)
	label, bitrate := "实时码率", 0
	if meta.LiveBitrate && a.viewer.Player != nil {
		bitrate = meta.BitrateAtMS(a.viewer.Player.Position().Milliseconds(), 2*time.Second)
	} else {
		label = "平均码率"
		bitrate = meta.BitrateKbps
		if bitrate <= 0 && dur > 0 {
			bitrate = int(math.Round(float64(a.viewer.Item.Size) * 8 / dur.Seconds() / 1000))
		}
	}
	value := "—"
	if bitrate > 0 {
		if bitrate >= 1000 {
			value = fmt.Sprintf("%.2f Mbps", float64(bitrate)/1000)
		} else {
			value = fmt.Sprintf("%d kbps", bitrate)
		}
	}
	infoDetailRow(label, value)
}

func infoFormat(it *Item) string {
	ext := stringsUpper(it.Ext)
	if ext == "" {
		return "文件"
	}
	return ext
}

func infoMetric(label, value string) {
	ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
		components.Text(label).FontSize(9.5).TextColor(s.Palette.TextMuted)
		components.Text(value).FontSize(16.5).FontWeight(600).SingleLine().Ellipsis("…")
	})
}

func infoSection(label string) {
	components.Text(label).FontSize(9.5).FontWeight(600).
		TextColor(s.Palette.TextMuted).Style(s.Margin(2, 0, 0, 0))
}

// infoDetailRow is a compact key/value row: a short label column and one line
// of value, instead of the old stacked paragraph that made six EXIF fields
// fill an entire panel.
func infoDetailRow(key, value string) {
	ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
		components.Text(key).FontSize(9.5).TextColor(s.Palette.TextMuted).Width(62).SingleLine()
		components.Text(value).FontSize(10.5).TextColor(s.Palette.Text).Grow(1).SingleLine().Ellipsis("…")
	})
}

// viewerInfoAction is a darkroom-native button. Onevra's shared button styles
// resolve against the app's light theme, which makes their labels nearly
// invisible on a #141416 panel; these colors come from the viewer palette.
func viewerInfoAction(th *ui.Theme, label string, icon func() *ui.SVG, primary bool, onClick func()) ui.Element {
	b := ui.ButtonBase().Label(label).Style(s.Radius(7), s.Height(30), s.Padding(0, 8))
	bg, hover, pressed := th.Surface, th.SurfaceHover, th.SurfacePressed
	fg, border := th.Text, th.Border.Alpha(.65)
	if primary {
		bg, hover, pressed = th.Text, th.Text.Alpha(.88), th.Text.Alpha(.78)
		fg, border = th.Background, th.Text
	}
	b.Style(
		s.Background(bg), s.TextColor(fg), s.BorderWidth(1), s.BorderColor(border),
		s.Hover(s.Background(hover)),
		s.Pressed(s.Background(pressed)),
	)
	b.Children(func() {
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			components.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(fg))
			components.Text(label).FontSize(10.5).FontWeight(600).TextColor(fg).SingleLine()
		})
	})
	b.OnClick(func() {
		onClick()
	})
	return b
}

func formatClock(d time.Duration) string {
	if d <= 0 {
		return "0:00"
	}
	d = d.Round(time.Second)
	if d >= time.Hour {
		return fmt.Sprintf("%d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
	}
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}

func stringsUpper(s string) string {
	if s == "" {
		return "文件"
	}
	s = strings.TrimPrefix(s, ".")
	return strings.ToUpper(s)
}

// viewerQualityLabel names what the viewer is showing right now: the grid's
// thumbnail while the real picture decodes, the 2560 preview, or the original.
// Without it a soft picture looked the same whether it was a slow decode or a
// small source, and there was no way to tell whether pressing 1 would help.
func (a *App) viewerQualityLabel() (text, tip string) {
	if a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return "", ""
	}
	switch {
	case a.viewer.FullResUnsupported:
		tip := "原图无法载入，正在显示 2560 预览"
		if a.viewer.FullResErr != "" {
			tip = "原图无法载入：" + a.viewer.FullResErr
		}
		return "原图失败", tip
	case a.viewerShowsOriginal():
		return "原图", "正在显示原始分辨率"
	case a.viewer.Bitmap == nil:
		return "缩略图", "正在显示网格缩略图，大图解码中"
	case a.viewerPendingActual:
		// The one thing a notice used to say that a percentage cannot: the
		// picture is on its way to 100% and will switch by itself.
		return "大图 · 待切 100%", "正在载入原图，完成后切换到 100%"
	case a.viewer.FullResLoading:
		return "大图 · 载入中", "正在显示 2560 预览，原图载入中"
	default:
		return "大图", "正在显示 2560 预览；按 1 载入原图"
	}
}

// drawViewerCenteredText writes one line in the middle of the canvas.
func drawViewerCenteredText(p *ui.Painter, r ui.Rect, msg string, color s.Color) {
	w := measureText(msg, 13, 400)
	drawInterfaceText(p, r.X+(r.W-w)/2, r.Y+r.H/2, msg, 13, 0, color)
}

// viewerStat is one resident readout in the footer: what the picture is
// showing, and how far the neighbour preload has got. They are built as data so
// the same two lines can be drawn inside the control bar and, on their own,
// over the photo when the controls are hidden.
type viewerStat struct {
	Text   string
	Tip    string
	Strong bool
	// Danger marks the one state that is a failure rather than a stage.
	Danger bool
	// MinWidth keeps a readout from changing the layout as its number grows,
	// which matters for the percentage: 9% and 100% must not shift the buttons.
	MinWidth float32
}

// viewerShowsOriginal reports whether the picture on screen is the whole
// picture. A preview is capped at 2560, so anything at or below that limit is
// already the original: the full-resolution decode is deliberately skipped for
// those, which means FullResReady never becomes true and testing it alone
// labelled every small picture "大图" forever.
func (a *App) viewerShowsOriginal() bool {
	if a.viewer.FullResReady {
		return true
	}
	if a.viewer.Bitmap == nil {
		return false
	}
	bw, bh := a.viewer.Bitmap.Size()
	w, h := a.viewerReferenceSize()
	return w > 0 && h > 0 && bw >= w && bh >= h
}

// viewerStatusLinger is how long the readouts stay after their last change.
// Longer than a glance, shorter than the control bar, which carries more.
const viewerStatusLinger = 2 * time.Second

// revealViewerStatus decides whether the readouts are on screen this frame.
// They follow the controls out of sight, and come back the moment one of them
// changes, or when the control bar itself goes away: a number that changes
// while nobody can see it is the same as no number at all.
func (a *App) revealViewerStatus(stats []viewerStat) bool {
	key := viewerStatusSnapshot(stats)
	now := time.Now()
	changed := key != a.viewerStatusKey || a.viewerStatusChrome
	if changed {
		a.viewerStatusKey = key
		a.viewerStatusUntil = now.Add(viewerStatusLinger)
		if a.viewerStatusTimer != nil {
			a.viewerStatusTimer.Stop()
		}
		a.viewerStatusTimer = time.AfterFunc(viewerStatusLinger, func() {
			a.update(func() { a.refresh() })
		})
	}
	a.viewerStatusChrome = false
	return now.Before(a.viewerStatusUntil)
}

// viewerStatusSnapshot turns the readouts into the string whose change brings
// them back on screen.
func viewerStatusSnapshot(stats []viewerStat) string {
	parts := make([]string, 0, len(stats))
	for _, stat := range stats {
		parts = append(parts, stat.Text)
	}
	return strings.Join(parts, "|")
}

// viewerStatusItems returns the readouts worth keeping on screen at all times.
func (a *App) viewerStatusItems() []viewerStat {
	stats := make([]viewerStat, 0, 3)
	if text, tip := a.viewerQualityLabel(); text != "" {
		// The original is the state the user wants, so it stays quiet; the
		// interim states are the ones worth noticing.
		stats = append(stats, viewerStat{
			Text:   text,
			Tip:    tip,
			Strong: !a.viewerShowsOriginal(),
			Danger: a.viewer.FullResUnsupported,
		})
	}
	if text, tip := a.viewerPreloadLabel(); text != "" {
		back, backReady, fwd, fwdReady := a.viewerPreloadProgress()
		stats = append(stats, viewerStat{Text: text, Tip: tip, Strong: backReady+fwdReady < back+fwd})
	}
	if a.viewer.Item != nil && a.viewer.Item.Kind == "image" {
		// The percentage belongs with the other two: all three answer "what am I
		// looking at", and none of them should disappear when the pointer rests.
		stats = append(stats, viewerStat{
			Text:     fmt.Sprintf("%d%%", a.viewerPercent()),
			Tip:      "当前显示比例，相对原图尺寸",
			MinWidth: 48,
		})
	}
	return stats
}

// drawViewerStats draws the readouts inline in the control bar.
// viewerStatsMemo is the readouts as data, recomputed per revision and
// compared so a change wakes only the pills that moved.
func (a *App) viewerStatsMemo() *ui.Memo[[]viewerStat] {
	return ui.NewMemoFunc(func() []viewerStat {
		a.viewRev.Get()
		return a.viewerStatusItems()
	}, sameViewerStats)
}

func sameViewerStats(x, y []viewerStat) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

func (a *App) drawViewerStats(th *ui.Theme) {
	stats := a.viewerStatsMemo()
	ui.For(stats, func(st viewerStat) string { return st.Text }, func(st viewerStat) {
		color := th.TextMuted.Alpha(.75)
		if st.Strong {
			color = th.Text.Alpha(.85)
		}
		if st.Danger {
			color = th.Danger
		}
		text := components.Text(st.Text).FontSize(10).FontWeight(600).TextColor(color).
			Padding(2, 6).Radius(4).Background(th.Text.Alpha(.05)).Shrink(0).
			Tooltip(st.Tip)
		if st.MinWidth > 0 {
			// A readout held to a minimum width has to centre inside it,
			// otherwise the number sits at the left edge of its own pill.
			text.Style(s.MinWidth(st.MinWidth), s.TextAlign(s.Center))
		}
	})
}

// drawViewerStatsFloat draws the same readouts as one pill over the photo, for
// the immersive layout where the control bar has faded out. It is dark and
// translucent because the picture underneath can be any brightness, and it is
// pass-through so a drag or a double click near the bottom edge still reaches
// the canvas.
func (a *App) drawViewerStatsFloat(th *ui.Theme) {
	stats := a.viewerStatsMemo()
	ui.Show(ui.NewMemo(func() bool { return len(stats.Get()) > 0 }), func() {
		row := ui.Row().Style(s.Padding(4, 10), s.Radius(999), s.Gap(8), s.Background(s.RGBA(0, 0, 0, 0.45)), s.Align(s.Center)).PassThrough(true)
		row.Children(func() {
			ui.For(stats, func(st viewerStat) string { return st.Text }, func(st viewerStat) {
				// The pill sits on a photograph, not on a bar, so the quiet
				// state still has to carry against a bright sky: th.TextMuted
				// is tuned for the bar and disappears here.
				color := th.Text.Alpha(.7)
				if st.Strong {
					color = th.Text
				}
				if st.Danger {
					color = th.Danger
				}
				components.Text(st.Text).FontSize(10).FontWeight(600).TextColor(color).
					PassThrough(true).Tooltip(st.Tip)
			})
		})
	})
}

// viewerPreloadLabel names the neighbour preload when there is one to show.
// The two sides are counted separately: 前后张数并不对称——当前图在第 2 张时
// 前面只有 1 张——分开说才知道是哪一侧在补。
func (a *App) viewerPreloadLabel() (text, tip string) {
	back, backReady, fwd, fwdReady := a.viewerPreloadProgress()
	want := back + fwd
	if want == 0 {
		return "", ""
	}
	ready := backReady + fwdReady
	_ = ready
	_ = want
	// 两侧各写各的：前后张数并不对称——当前图在第 2 张时前面只有 1 张——
	// 并成一组数就把不对称藏起来了。
	text = fmt.Sprintf("预取 前%d/%d 后%d/%d", fwdReady, fwd, backReady, back)
	if ready < want {
		tip = fmt.Sprintf("正在解码相邻图片的 2560 预览：往前 %d/%d，往后 %d/%d；切到相邻图片时立即显示", fwdReady, fwd, backReady, back)
	} else {
		tip = fmt.Sprintf("往前 %d 张、往后 %d 张的 2560 预览已就绪，切到相邻图片时立即显示", fwd, back)
	}
	return text, tip
}

// viewerPreloadProgress counts the neighbours the window wants and the ones
// already decoded, split by side: backwards from the current picture, and
// forwards. A picture being decoded right now is not ready yet, which is
// what makes the counters move.
func (a *App) viewerPreloadProgress() (back, backReady, fwd, fwdReady int) {
	// Nothing is being prefetched when the window is zero or the feature is
	// off: the readout disappears rather than promising work nobody started.
	n := a.settings.ViewerPreload
	if os.Getenv("FLOWVISION_VIEWER_PRELOAD") == "off" {
		n = 0
	}
	if n <= 0 {
		return 0, 0, 0, 0
	}
	a.viewerPreloadMu.Lock()
	defer a.viewerPreloadMu.Unlock()
	// The window order is what viewerPreloadItems built: going back first,
	// then forward. The desired set loses that order, so recount from the
	// tab's list instead.
	t := a.tab()
	if t == nil || a.viewer.Index < 0 || a.viewer.Index >= len(t.Items) {
		return 0, 0, 0, 0
	}
	for i := a.viewer.Index - 1; i >= 0 && back < n; i-- {
		if t.Items[i].Kind != "image" {
			continue
		}
		back++
		key := viewerPreloadKey(t.Items[i])
		if a.viewerPreload[key] != nil {
			backReady++
		}
	}
	for i := a.viewer.Index + 1; i < len(t.Items) && fwd < n; i++ {
		if t.Items[i].Kind != "image" {
			continue
		}
		fwd++
		key := viewerPreloadKey(t.Items[i])
		if a.viewerPreload[key] != nil {
			fwdReady++
		}
	}
	return back, backReady, fwd, fwdReady
}
