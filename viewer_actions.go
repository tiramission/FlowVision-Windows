package main

import (
	"image"
	"math"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	mvideo "github.com/egoist/mygo/ui/video"
)

func (a *App) openViewer(it *Item) {
	if it == nil {
		return
	}
	if !isMediaKind(it.Kind) {
		// A folder or an "other" tile can arrive through a context menu or
		// the debug command. Never put a non-decodable file in the viewer.
		a.activateItem(it)
		return
	}
	t := a.tab()
	if t == nil {
		return
	}
	a.closeViewer()
	now := time.Now()
	a.viewer = Viewer{
		Open:          true,
		Item:          it,
		Zoom:          1,
		ShowInfo:      a.settings.InfoPanel,
		Immersive:     a.settings.ViewerAutoImmersive,
		CursorVisible: true,
		CursorUntil:   now.Add(viewerCursorIdle),
	}
	a.viewer.Index = t.indexOf(it.ID)
	if x, y, ok := cursorPosition(); ok {
		// Establish the baseline at open, so the first pointer movement after
		// opening is recognized instead of being consumed as the initial sample.
		a.viewer.CursorX, a.viewer.CursorY, a.viewer.CursorTracked = x, y, true
	}
	a.installViewerSideMouseHook()
	a.loadViewerMedia(it)
	a.refresh()
}

func (a *App) loadViewerMedia(it *Item) {
	// Viewer generations must keep increasing across close/open cycles. If
	// Viewer.Gen restarted at 1, a ticker left over from the previous video
	// could mistake the next video for its own and keep running.
	a.viewerGen++
	a.viewer.Gen = a.viewerGen
	gen := a.viewer.Gen
	a.startViewerChromeTicker(gen)
	a.clearViewerHover()
	a.clearViewerFullRes()
	a.clearViewerPendingActualSize()
	// No recycling here: by this point Viewer.Item is already the new item, so
	// anything still owned belongs to the item being left and was handled by
	// the caller before it reassigned the field.
	a.releaseViewerOwnedBitmap(false)
	a.viewerStats = viewerLoadStats{}
	a.viewer.Loading = true
	a.viewer.Err = ""
	a.viewer.StepTarget = ""
	a.viewer.Bitmap = nil
	a.viewer.BitmapOwned = false
	a.viewer.Placeholder = a.viewerPlaceholder(it)
	a.viewer.FullResReady = false
	a.viewer.FullResLoading = false
	a.viewer.FullResUnsupported = false
	a.viewer.FullResErr = ""
	a.viewer.OneToOne = false
	a.viewer.LoadStarted = time.Now()
	a.viewer.SeekSeconds = 0
	a.viewer.SeekUntil = time.Time{}
	a.viewer.DraggingSeek = false
	a.viewer.Video = VideoMeta{}
	a.viewer.VideoReady = false
	if a.viewer.ArchiveVideoCleanup != nil {
		// The player above was closed first; now its temporary file can go.
		a.viewer.ArchiveVideoCleanup()
		a.viewer.ArchiveVideoCleanup = nil
	}
	if a.viewer.Player != nil {
		a.viewer.Player.Close()
		a.viewer.Player = nil
	}
	if a.viewer.Placeholder != nil {
		a.viewerStats.PlaceholderHit = true
	}
	if it.Kind == "video" {
		// Read the container before Media Foundation opens the file. Some
		// decoders keep an exclusive handle while playing, which would make a
		// later probe fail even though the file itself is valid.
		if isArchivePath(it.Path) {
			// The moov box sits inside the compressed payload; the extraction
			// the player is about to do covers it anyway.
			a.viewer.Video = fallbackVideoMeta(it.Size)
		} else {
			a.viewer.Video = probeVideoMeta(it.Path)
		}
		a.viewer.VideoReady = true
	}
	if a.viewer.ShowInfo {
		if it.Kind == "video" {
			a.viewer.Info = MediaInfo{Video: a.viewer.Video}
			a.viewer.InfoReady = true
		} else {
			a.viewer.InfoReady = false
			go func() {
				info := (MediaSvc{}).Info(it.ID)
				a.update(func() {
					if a.viewer.Gen != gen || a.viewer.Item != it {
						return
					}
					a.viewer.Info = info
					a.viewer.InfoReady = true
					a.refresh()
				})
			}()
		}
	}
	switch it.Kind {
	case "video":
		// The whole open runs in the background: an archive video means
		// decompressing the entire entry first — hundreds of megabytes for a
		// movie — and doing that on this thread froze the UI for as long as
		// the extraction took, exactly at the moment the user pressed the
		// key to arrive here.
		gen := a.viewer.Gen
		go func() {
			var player *ui.VideoPlayer
			var cleanup func()
			var err error
			switch {
			case isArchivePath(it.Path):
				// Media Foundation needs a seekable file; the entry's stream is
				// neither. The extraction's cleanup moves to the viewer: Media
				// Foundation opens the file asynchronously and reads it for
				// the whole playback, so the copy must outlive this function.
				var tmp string
				if tmp, cleanup, err = archiveVideoExtract(it.Path); err == nil {
					player, err = mvideo.Open(tmp)
				}
			case isRemotePath(it.Path):
				// Media Foundation cannot open a share with this app's
				// credentials, so the local media server hands it a loopback
				// URL that answers Range requests straight from the share.
				var mediaURL string
				if mediaURL, err = remoteMediaServer.URL(it.Path); err == nil {
					player, err = mvideo.OpenURL(mediaURL)
				}
			default:
				player, err = mvideo.Open(it.Path)
			}
			a.update(func() {
				if a.viewer.Gen != gen || a.viewer.Item != it {
					if player != nil {
						player.Close()
					}
					if cleanup != nil {
						cleanup()
					}
					return
				}
				a.viewer.Loading = false
				a.viewer.Placeholder = nil
				if err != nil {
					if cleanup != nil {
						cleanup()
					}
					a.viewer.Err = err.Error()
				} else {
					a.viewer.ArchiveVideoCleanup = cleanup
					a.viewer.Player = player
					player.SetLoop(a.settings.LoopVideo)
					if a.settings.PlayVideo {
						player.Play()
					} else {
						player.Pause()
					}
					a.startVideoTicker(gen)
				}
				a.refresh()
			})
		}()
	default:
		if bmp := a.takeViewerPreload(it); bmp != nil {
			a.viewer.Loading = false
			a.viewer.Bitmap = bmp
			a.viewer.BitmapOwned = true
			a.viewer.Placeholder = nil
			a.viewerStats.PreloadHit = true
			a.viewerStats.LoadMs = time.Since(a.viewer.LoadStarted).Milliseconds()
			a.scheduleViewerPreload()
			a.refresh()
			break
		}
		go func() {
			res, err := loadViewerPreviewData(it)
			a.update(func() {
				if a.viewer.Gen != gen || a.viewer.Item != it {
					if res != nil && res.Bmp != nil {
						res.Bmp.ReleasePixels()
					}
					return
				}
				a.viewer.Loading = false
				if err != nil {
					if res != nil && res.Bmp != nil {
						res.Bmp.ReleasePixels()
					}
					a.viewer.Err = err.Error()
					a.refresh()
					return
				}
				bitmapMs := res.BitmapMs
				if res.Img != nil {
					bitmapMs = a.attachViewerPreview(res.Img)
				} else {
					a.viewer.Bitmap = res.Bmp
					a.viewer.BitmapOwned = false
				}
				a.viewer.Placeholder = nil
				a.viewerStats.CacheHit = res.CacheHit
				a.viewerStats.DecodeMs = res.DecodeMs
				a.viewerStats.ScaleMs = res.ScaleMs
				a.viewerStats.EncodeMs = res.EncodeMs
				a.viewerStats.BitmapMs = bitmapMs
				a.viewerStats.LoadMs = time.Since(a.viewer.LoadStarted).Milliseconds()
				if res.Bmp != nil {
					a.storeViewerPreload(it, res.Bmp)
				}
				a.scheduleViewerPreload()
				a.refresh()
			})
		}()
	}
}

const (
	viewerChromeEdgeBandDIP = 64
	viewerChromeLinger      = 2500 * time.Millisecond
	viewerCursorIdle        = 2500 * time.Millisecond
)

func (a *App) startViewerChromeTicker(gen int) {
	go func() {
		ticker := time.NewTicker(120 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			alive := true
			mygo.RunOnMain(func() {
				if a.viewer.Gen != gen || !a.viewer.Open {
					alive = false
					return
				}
				if a.win == nil || !a.viewer.Immersive {
					return
				}
				x, y, pointerOK := cursorPosition()
				pointerMoved := false
				needRefresh := false
				if pointerOK {
					// A pointer moving over the video layer may never deliver a
					// canvas input event. Watching the physical position keeps the
					// cursor's own idle clock working there as over image content.
					pointerMoved = viewerCursorMoved(a.viewer.CursorTracked, a.viewer.CursorX, a.viewer.CursorY, x, y)
					a.viewer.CursorX, a.viewer.CursorY = x, y
					a.viewer.CursorTracked = true
					if pointerMoved {
						if a.wakeViewerCursor() {
							needRefresh = true
						}
						// Keep the native pointer in step even when the app already
						// believes it is visible: a video surface can hide it out of
						// band, and only physical movement tells us to restore it.
						if a.viewer.CursorVisible && a.win != nil {
							restoreCursorOverWindow(a.win.NativeHandle())
						}
					}
				}
				now := time.Now()
				inTop, inBottom, edgeOK := false, false, false
				if pointerOK {
					inTop, inBottom, edgeOK = cursorAtWindowVerticalEdge(a.win.NativeHandle(), viewerChromeEdgeBandDIP)
				}
				if edgeOK && (inTop || inBottom) {
					// Keep the bars alive while the pointer rests at either edge.
					// Leaving the edge starts the normal fade timer.
					a.viewer.ChromeUntil = now.Add(viewerChromeLinger)
					if !a.viewer.ChromeVisible {
						a.viewer.ChromeVisible = true
						needRefresh = true
					}
				} else if a.viewer.ChromeVisible && !now.Before(a.viewer.ChromeUntil) {
					a.viewer.ChromeVisible = false
					needRefresh = true
				}
				// Cursor visibility has its own idle timer. It never follows
				// ChromeVisible, so hiding the bars does not hide the pointer.
				if viewerCursorShouldHide(a.viewer.Immersive, a.viewer.CursorVisible, now, a.viewer.CursorUntil) {
					a.viewer.CursorVisible = false
					needRefresh = true
				}
				if needRefresh {
					a.refresh()
				}
			})
			if !alive {
				return
			}
		}
	}()
}

func (a *App) closeViewer() {
	wasOpen := a.viewer.Open
	// Archive video extractions live exactly as long as the viewer that
	// played them and the cards it spawned.
	dropArchiveVideos()
	a.stopViewerSideMouseHook()
	if a.viewerStatusTimer != nil {
		a.viewerStatusTimer.Stop()
		a.viewerStatusTimer = nil
	}
	a.viewerStatusKey = ""
	a.viewerStatusUntil = time.Time{}
	a.viewerStatusChrome = false
	a.clearViewerHover()
	a.clearViewerFullRes()
	a.clearViewerPendingActualSize()
	a.releaseViewerOwnedBitmap(false)
	a.clearViewerPreloadCache()
	a.viewerKeysDown = nil
	if a.viewer.Player != nil {
		a.viewer.Player.Close()
		a.viewer.Player = nil
	}
	if a.viewer.ArchiveVideoCleanup != nil {
		// The player is closed first: Media Foundation holds the temporary
		// file open, and a delete against an open handle would silently fail
		// and leave the extraction behind.
		a.viewer.ArchiveVideoCleanup()
		a.viewer.ArchiveVideoCleanup = nil
	}
	a.viewer = Viewer{}
	if wasOpen {
		// A 24MP decode allocates ~100MB in a few short-lived buffers. Go's
		// pacer otherwise keeps that high-water mark for the next open, which
		// looks like a leak across fifty open/close cycles on a 4GB machine.
		// Collect and return the freed pages once the viewer's owner has
		// dropped every bitmap; closing the viewer is already a transition.
		debug.FreeOSMemory()
		a.refresh()
	}
}

func (a *App) attachViewerPreview(img image.Image) int64 {
	start := time.Now()
	if a.viewerSlot == nil {
		a.viewerSlot = ui.NewBitmap(img)
	} else {
		a.viewerSlot.Update(img)
	}
	a.viewer.Bitmap = a.viewerSlot
	// The app, not the viewer, owns the slot; it survives close/open so MyGo
	// keeps one GPU texture instead of one per image for 240 frames.
	a.viewer.BitmapOwned = false
	return time.Since(start).Milliseconds()
}

// releaseViewerOwnedBitmap drops the picture the viewer drew. Stepping is the
// common caller, and there the bitmap is worth keeping: the image just left is
// the neighbour the next step back will want, so it becomes a preload entry
// instead of being thrown away and decoded again on the way back.
//
// recycle is false when the viewer is closing: nothing will step back, and the
// preload cache is about to be emptied anyway.
func (a *App) releaseViewerOwnedBitmap(recycle bool) {
	if a.viewer.BitmapOwned && a.viewer.Bitmap != nil {
		owned := a.viewerFullRes == nil || a.viewer.Bitmap != a.viewerFullRes.Bmp
		if owned && recycle && a.recycleViewerBitmap(a.viewer.Bitmap) {
			// Ownership moved to the preload cache; do not release it here.
			a.viewer.Bitmap = nil
			a.viewer.BitmapOwned = false
			return
		}
		if owned {
			a.viewer.Bitmap.ReleasePixels()
		}
	}
	a.viewer.Bitmap = nil
	a.viewer.BitmapOwned = false
}

// recycleViewerBitmap hands the picture the viewer is leaving to the preload
// cache under its own key, so stepping back to it is a cache hit instead of a
// decode. It reports whether the cache took ownership.
//
// Only the plain preview is recycled. A 1:1 original or a full-resolution
// decode is a different bitmap with a different size, and putting it under the
// preview's key would hand a later preview a picture of the wrong scale.
func (a *App) recycleViewerBitmap(bmp *ui.Bitmap) bool {
	it := a.viewer.Item
	if it == nil || it.Kind != "image" || bmp == nil {
		return false
	}
	if !a.viewer.Open {
		return false
	}
	// The 1:1 original and the full-resolution decode are not the preview.
	if a.viewer.OneToOne || a.viewer.FullResReady {
		return false
	}
	key := viewerPreloadKey(it)
	a.viewerPreloadMu.Lock()
	defer a.viewerPreloadMu.Unlock()
	if a.viewerPreload == nil {
		a.viewerPreload = map[string]*viewerPreloadEntry{}
	}
	if a.viewerPreload[key] != nil {
		// Already cached: this bitmap is a duplicate, release it normally.
		return false
	}
	entry := &viewerPreloadEntry{Bmp: bmp, Bytes: viewerBitmapBytes(bmp), At: time.Now().UnixNano()}
	a.viewerPreload[key] = entry
	a.viewerPreloadBytes += entry.Bytes
	a.pruneViewerPreloadLocked(viewerPreloadKey(a.viewer.Item))
	return true
}

func (a *App) startVideoTicker(gen int) {
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		lastPlaying, lastReady := false, false
		for range ticker.C {
			alive := true
			a.update(func() {
				if a.viewer.Gen != gen || !a.viewer.Open || a.viewer.Player == nil {
					alive = false
					return
				}
				p := a.viewer.Player
				playing, ready := p.Playing(), p.Ready()
				now := time.Now()
				if !a.viewer.DraggingSeek && now.After(a.viewer.SeekUntil) {
					dur := p.Duration().Seconds()
					seconds := p.Position().Seconds()
					if seconds < 0 {
						seconds = 0
					}
					if dur > 0 && seconds > dur {
						seconds = dur
					}
					a.viewer.SeekSeconds = seconds
				}
				// Refresh while playing, until metadata is ready, and once more
				// when playback stops or readiness changes, so the transport row
				// does not stay stuck on 00:00 / pause after the clip ends.
				if playing || (!ready && p.Err() == nil) || playing != lastPlaying || ready != lastReady {
					lastPlaying, lastReady = playing, ready
					a.refresh()
				}
			})
			if !alive {
				return
			}
		}
	}()
}

func (a *App) viewerTogglePlay() {
	p := a.viewer.Player
	if p == nil {
		return
	}
	if p.Playing() {
		p.Pause()
	} else {
		p.Play()
	}
	a.refresh()
}

func (a *App) viewerSeekBy(delta time.Duration) {
	p := a.viewer.Player
	if p == nil {
		return
	}
	pos := p.Position() + delta
	dur := p.Duration()
	if pos < 0 {
		pos = 0
	}
	if dur > 0 && pos > dur {
		pos = dur
	}
	p.Seek(pos)
	a.viewer.SeekSeconds = pos.Seconds()
	a.viewer.SeekUntil = time.Now().Add(500 * time.Millisecond)
	a.refresh()
}

func (a *App) viewerSeekTo(seconds float64) {
	p := a.viewer.Player
	if p == nil {
		return
	}
	dur := p.Duration()
	if seconds < 0 {
		seconds = 0
	}
	if dur > 0 && seconds > dur.Seconds() {
		seconds = dur.Seconds()
	}
	p.Seek(time.Duration(seconds * float64(time.Second)))
	a.viewer.SeekSeconds = seconds
	a.refresh()
}

func (a *App) viewerToggleImmersive() {
	if !a.viewer.Open {
		return
	}
	a.viewer.Immersive = !a.viewer.Immersive
	a.viewer.ChromeVisible = false
	a.viewer.ChromeUntil = time.Time{}
	a.viewer.CursorVisible = true
	a.viewer.CursorUntil = time.Now().Add(viewerCursorIdle)
	a.refresh()
}

// toggleWindowFullscreen changes only the host window. The media viewer's
// immersive state is independent, so closing the viewer can never leave the
// main window in a mode it did not own.
func (a *App) toggleWindowFullscreen() {
	if a.win == nil {
		return
	}
	full := !a.win.IsFullScreen()
	a.win.SetFullScreen(full)
	a.fullscreen = full
	a.maximized = a.win.IsMaximized()
	a.refresh()
}

func (a *App) viewerToggleMute() {
	p := a.viewer.Player
	if p == nil {
		return
	}
	p.SetMuted(!p.Muted())
	a.refresh()
}

var viewerRates = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}

func (a *App) viewerCycleRate() {
	p := a.viewer.Player
	if p == nil {
		return
	}
	cur := p.Rate()
	next := viewerRates[0]
	for i, r := range viewerRates {
		if math.Abs(cur-r) < 0.01 {
			next = viewerRates[(i+1)%len(viewerRates)]
			break
		}
	}
	p.SetRate(next)
	a.refresh()
}

func (a *App) viewerStep(delta int) {
	t := a.tab()
	if t == nil || len(t.Items) == 0 {
		return
	}
	idx := nextViewerIndex(t.Items, a.viewer.Index, delta)
	if idx < 0 {
		return
	}
	it := t.Items[idx]
	a.cancelViewerHold()
	// The picture being left is recycled under the key of the item it
	// actually is, so this runs before Viewer.Item moves: recycling after the
	// assignment would file the old bitmap under the new item's key and hand
	// a later step the wrong picture.
	a.releaseViewerOwnedBitmap(true)
	// Stepping off an archive video leaves its extraction behind; the next
	// video replaces it, and closing the viewer drops them all.
	a.viewer.Open = true
	a.viewer.Item = it
	a.viewer.Index = idx
	a.viewer.Zoom = 1
	a.viewer.Angle = 0
	a.viewer.PanX = 0
	a.viewer.PanY = 0
	a.loadViewerMedia(it)
	a.refresh()
}

// viewerFit fits the current orientation into the canvas without undoing a
// rotation. The long-press right gesture uses it, matching upstream's "switch
// zoom to view".
func (a *App) viewerFit() {
	if a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	a.clearViewerPendingActualSize()
	a.viewer.Zoom = 1
	a.viewer.PanX = 0
	a.viewer.PanY = 0
	a.viewer.OneToOne = false
	a.refresh()
}

func (a *App) viewerReset() {
	if a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	a.clearViewerPendingActualSize()
	a.viewer.Zoom = 1
	a.viewer.Angle = 0
	a.viewer.PanX = 0
	a.viewer.PanY = 0
	a.viewer.OneToOne = false
	a.refresh()
}

// viewerActualSize sets the image to 100%: one bitmap pixel per display pixel.
// Zoom is stored relative to the fit scale, so it is the reciprocal of that fit.
// Unlike the long-press gesture, the explicit action always recenters the image
// and keeps working after the image has already reached 100%.
func (a *App) viewerActualSize() {
	if a.viewer.Bitmap == nil || a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	if a.viewerNeedsFullResForActualSize() {
		// Do not enlarge the 2560 preview to 1:1 while the original is still
		// decoding. The blurry intermediate frame is what makes the first
		// switch feel discontinuous, so hold the current fit view and apply
		// 1:1 only when the original bitmap arrives.
		a.deferViewerActualSize(false, 0, 0, 0, 0)
		return
	}
	a.clearViewerPendingActualSize()
	bw, bh := a.viewer.Bitmap.Size()
	w, h := a.viewerCanvasSize()
	fit := viewerFitScale(bw, bh, a.viewer.Angle, w, h)
	if fit <= 0 {
		return
	}
	scale := a.viewerDeviceScale()
	a.viewer.Zoom = clampViewerZoom(viewerActualZoom(fit, scale), fit, scale)
	a.viewer.PanX = 0
	a.viewer.PanY = 0
	a.viewer.OneToOne = true
	a.refresh()
}

// viewerActualSizeAt jumps to 100% while keeping the bitmap point under the
// pointer fixed. Once the display is already at 100% or beyond, it leaves the
// image alone so repeated long presses cannot keep enlarging it.
func (a *App) viewerActualSizeAt(x, y, w, h float32) {
	if a.viewer.Bitmap == nil || a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	if w <= 0 || h <= 0 {
		w, h = a.viewerCanvasSize()
	}
	if x < 0 || y < 0 {
		x, y = w/2, h/2
	}
	if !a.viewerPointInImage(x, y, w, h) {
		return
	}
	if a.viewerNeedsFullResForActualSize() {
		a.deferViewerActualSize(true, x, y, w, h)
		return
	}
	a.clearViewerPendingActualSize()
	a.viewer.OneToOne = true
	bw, bh := a.viewer.Bitmap.Size()
	fit := viewerFitScale(bw, bh, a.viewer.Angle, w, h)
	if fit <= 0 {
		return
	}
	scale := a.viewerDeviceScale()
	actual := clampViewerZoom(viewerActualZoom(fit, scale), fit, scale)
	if a.viewer.Zoom >= actual {
		return
	}
	a.viewer.Zoom, a.viewer.PanX, a.viewer.PanY = viewerZoomAtPoint(
		a.viewer.Zoom, a.viewer.PanX, a.viewer.PanY, actual/a.viewer.Zoom, x, y, w, h, fit, scale)
	a.refresh()
}

func (a *App) viewerToggleInfo() {
	a.viewerSetInfo(!a.viewer.ShowInfo)
}

func (a *App) viewerSetInfo(show bool) {
	a.viewer.ShowInfo = show
	a.settings.InfoPanel = show
	_ = saveSettings(a.settings)
	if show && !a.viewer.InfoReady && a.viewer.Item != nil {
		it := a.viewer.Item
		if it.Kind == "video" {
			// Video metadata is cached before the player opens, so opening the
			// panel later must not try to reopen a file held by the decoder.
			a.viewer.Info = MediaInfo{Video: a.viewer.Video}
			a.viewer.InfoReady = true
			a.refresh()
			return
		}
		gen := a.viewer.Gen
		a.viewer.InfoReady = false
		go func() {
			info := (MediaSvc{}).Info(it.ID)
			a.update(func() {
				if a.viewer.Gen != gen || a.viewer.Item != it {
					return
				}
				a.viewer.Info = info
				a.viewer.InfoReady = true
				a.refresh()
			})
		}()
	}
	a.refresh()
}

func (a *App) viewerCenter() {
	if a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	a.clearViewerPendingActualSize()
	a.viewer.PanX = 0
	a.viewer.PanY = 0
	a.refresh()
}

func (a *App) viewerZoom(delta float32) {
	if a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	a.clearViewerPendingActualSize()
	before := a.viewer.Zoom
	a.viewer.Zoom = clampViewerZoom(a.viewer.Zoom*delta, a.viewerFitForDisplay(), a.viewerDeviceScale())
	if a.viewer.Zoom != before {
		a.viewer.OneToOne = false
	}
	a.maybeRequestViewerFullRes()
	a.refresh()
}

// viewerFitForDisplay is the fit scale of the bitmap on screen, which is what
// the zoom ceiling is expressed against.
func (a *App) viewerFitForDisplay() float32 {
	if a.viewer.Bitmap == nil {
		return 0
	}
	bw, bh := a.viewer.Bitmap.Size()
	w, h := a.viewerCanvasSize()
	return viewerFitScale(bw, bh, a.viewer.Angle, w, h)
}

func (a *App) viewerZoomAt(delta, x, y, w, h float32) {
	if a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	if w <= 0 || h <= 0 {
		w, h = a.viewerCanvasSize()
	}
	if !a.viewerPointInImage(x, y, w, h) {
		return
	}
	a.clearViewerPendingActualSize()
	before := a.viewer.Zoom
	fit := float32(0)
	if a.viewer.Bitmap != nil {
		bw, bh := a.viewer.Bitmap.Size()
		fit = viewerFitScale(bw, bh, a.viewer.Angle, w, h)
	}
	a.viewer.Zoom, a.viewer.PanX, a.viewer.PanY = viewerZoomAtPoint(
		a.viewer.Zoom, a.viewer.PanX, a.viewer.PanY, delta, x, y, w, h, fit, a.viewerDeviceScale())
	if a.viewer.Zoom != before {
		a.viewer.OneToOne = false
	}
	a.maybeRequestViewerFullRes()
	a.refresh()
}

func (a *App) viewerRotate(delta float32) {
	if a.viewer.Item == nil || a.viewer.Item.Kind != "image" {
		return
	}
	a.clearViewerPendingActualSize()
	a.viewer.Angle += delta
	w, h := a.viewerCanvasSize()
	a.clampViewerPan(w, h)
	a.refresh()
}
