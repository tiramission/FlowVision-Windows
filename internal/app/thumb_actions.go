package app

import (
	"context"
	"fmt"
	"image"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	thumbCacheMax = 1200
	// thumbCacheBytesMax is the in-memory bitmap budget for grid cards. It
	// covers a full screen of very large thumbnails (640 px at 12 columns)
	// several times over, so scrolling back never decodes again.
	thumbCacheBytesMax = 512 << 20

	// A background fill is queued thumbFillIdle tasks deep; while the user is
	// scrolling it drops to thumbFillBusy so the cards being looked at always
	// have workers. The depth is also the width: a fill task never waits for a
	// slot of its own, it simply waits in the queue behind visible cards.
	thumbFillIdle = 4
	thumbFillBusy = 2
	// thumbFillBusyWindow is how long after the last scroll the fill stays
	// narrow. It is longer than a flick, shorter than reading a screen.
	thumbFillBusyWindow = 700 * time.Millisecond
	// thumbPrefetchBase keeps fills behind every visible card (whose priority
	// is a viewport distance in DIP) and ahead of nothing else.
	thumbPrefetchBase = 1e9

	// thumbCacheLaneWorkers is how many cards can be read back from disk at
	// once. The work is a stat, a 30 KB read and a JPEG decode, so a small
	// number covers a screen; more would only contend for the disk.
	thumbCacheLaneWorkers = 3
)

// thumbKey includes the source version and the requested bucket, so a file
// replaced in place never shows an old picture.
func thumbKey(it *Item, size int) string {
	return fmt.Sprintf("%s-%d-%d-%d", it.ID, thumbBudget(size), it.Mtime, it.Size)
}

// ensureThumb queues the thumbnail of an item if it is not in memory yet.
// priority is the card's distance from the viewport center; lower loads first.
// It must be called on the main thread.
func (a *App) ensureThumb(it *Item, size int, priority float64, frame uint64) {
	key := thumbKey(it, size)
	if a.thumbLoad == nil {
		a.thumbLoad = map[string]bool{}
	}
	if e := a.thumbs[key]; e != nil && !e.Preview {
		return
	}
	a.submitThumbTask(key+"|f", key, it, size, priority, frame, thumbStageFinal, false)
	// Archive entries decode in one container pass: dimensions, embedded
	// shortcut and the final card all come from that stream. A separate
	// embedded preview would open the entry a second time for no gain.
	if e := a.thumbs[key]; e == nil && it.HasThumb && !isArchivePath(it.Path) {
		previewSize := size
		if previewSize > 160 {
			previewSize = 160
		}
		// Preview is closer to the viewport center than the final decode, so
		// it runs first and paints the card while WIC works on the full image.
		a.submitThumbTask(key+"|p", key, it, previewSize, priority-1, frame, thumbStagePreview, false)
	}
}

func (a *App) submitThumbTask(taskKey, base string, it *Item, size int, priority float64, frame uint64, stage thumbStage, preload bool) bool {
	if thumbDir == "" {
		// Without a cache directory a decoded thumbnail cannot be stored, so do
		// not start workers. Headless view tests take this path.
		return false
	}
	if a.thumbLoad == nil {
		a.thumbLoad = map[string]bool{}
	}
	if a.thumbLoad[taskKey] {
		if a.thumbQueue != nil {
			a.thumbQueue.touch(taskKey, priority, frame)
		}
		return false
	}
	if a.thumbQueue == nil {
		a.thumbQueue = newThumbQueue()
	}
	a.thumbLoad[taskKey] = true
	a.startThumbWorkers()
	task := &thumbTask{
		key:      taskKey,
		base:     base,
		item:     it,
		size:     size,
		priority: priority,
		frame:    frame,
		stage:    stage,
		preload:  preload,
	}
	// A card whose file is already on disk only has to be read and decoded.
	// Sending it to the decode pool put it behind a full 24 MP render, which is
	// why scrolling back through a warm folder still stuttered.
	if !preload && stage == thumbStageFinal && a.win != nil && thumbCacheExists(it, size) {
		if a.thumbFastQueue == nil {
			a.thumbFastQueue = newThumbQueue()
		}
		a.thumbFastQueue.submit(task)
		return true
	}
	a.thumbQueue.submit(task)
	return true
}

func (a *App) startThumbWorkers() {
	if a.win == nil {
		// Results are applied on the window's thread, so there is nothing to
		// start without a window. The headless view builder runs on one thread;
		// letting workers apply results there would race its map access.
		return
	}
	a.thumbOnce.Do(func() {
		n := cap(thumbSlots)
		if n < 1 {
			n = 6
		}
		for i := 0; i < n; i++ {
			go a.thumbWorker()
		}
		// The cache lane is separate on purpose: its work is a read and a JPEG
		// decode of a 30 KB file, and sharing the pool with the decoders is
		// exactly what made it wait.
		if a.thumbFastQueue == nil {
			a.thumbFastQueue = newThumbQueue()
		}
		for i := 0; i < thumbCacheLaneWorkers; i++ {
			go a.thumbCacheWorker()
		}
	})
}

// thumbCacheWorker serves cards that are already cached on disk.
func (a *App) thumbCacheWorker() {
	for {
		task := a.thumbFastQueue.next()
		if task == nil {
			return
		}
		a.serveCachedCard(task)
	}
}

// serveCachedCard answers one card from the cache lane. A miss is handed to the
// decode pool rather than rendered here: the lane exists to be quick, not to
// become a second decoder. It reports whether the card was answered here.
func (a *App) serveCachedCard(task *thumbTask) bool {
	if data, ok := readThumbCache(task.item, task.size); ok {
		a.postThumbResult(task, data, nil, dimInfo{}, a.thumbFastQueue)
		return true
	}
	a.thumbFastQueue.done(task.key)
	a.thumbQueue.submit(task)
	return false
}

// endThumbFrame drops queued loads that the latest grid frame did not mark
// visible. Running loads finish, so at most the workers' current tasks delay
// a newly visible card. Background fills are exempt: the grid never marks
// them, so the queue would otherwise cancel them every frame.
func (a *App) endThumbFrame(frame uint64) {
	if a.thumbQueue == nil {
		return
	}
	dropped := a.thumbQueue.retain(frame)
	if a.thumbFastQueue != nil {
		dropped = append(dropped, a.thumbFastQueue.retain(frame)...)
	}
	for _, key := range dropped {
		delete(a.thumbLoad, key)
	}
}

// pumpThumbPrefetch keeps filling the active folder after the visible cards
// are queued. Fills run at the lowest priority, so scrolling always wins, and
// two at a time, so a burst of new cards still finds free workers. Nothing
// keeps a bitmap: the fill stops at the disk cache and the waterfall learns
// each aspect ratio when its card actually becomes visible.
//
// The fill belongs to one listing. Switching tabs, opening another folder or
// turning the feature off cancels what is still queued; a decode already in
// flight just finishes and leaves a valid cache file behind.
func (a *App) pumpThumbPrefetch(t *Tab) {
	if thumbDir == "" || a.thumbQueue == nil || !a.settings.ThumbPrefetch || t == nil || !t.Loaded || t.Loading ||
		// A whole-folder fill over SMB would saturate the share and the
		// cache budget alike; network folders fill as they scroll.
		isRemotePath(t.Path) ||
		// Background fills never touch archive entries: each card needs a
		// container stream (RAR rescans from the start), so archives warm
		// only as their cards become visible.
		isArchivePath(t.Path) ||
		// A folder past the limit would fill hundreds of pictures the user may
		// never reach; it fills as it scrolls instead.
		a.settings.ThumbPrefetchMax > 0 && len(t.All) > a.settings.ThumbPrefetchMax {
		a.cancelThumbPrefetch()
		a.dropTasksOfKind(taskKindFill)
		return
	}
	if a.fillStoppedTab == t && a.fillStoppedGen == t.Gen {
		// Checked before the identity reset below, so cancelling on the current
		// folder keeps its "stopped" row instead of dropping it as stale.
		a.cancelThumbPrefetch()
		return
	}
	if a.prefetchTab != t || a.prefetchGen != t.Gen {
		a.cancelThumbPrefetch()
		// Another folder ends the old fill by itself; that is not a cancel the
		// user asked for, so it leaves no row behind.
		a.dropTasksOfKind(taskKindFill)
		a.prefetchTab = t
		a.prefetchGen = t.Gen
	}
	size := a.settings.ThumbSize
	width := a.fillWidth(time.Now())
	for a.prefetchActive < width && a.prefetchNext < len(t.All) {
		it := t.All[a.prefetchNext]
		a.prefetchNext++
		if it.Kind != "image" && it.Kind != "video" {
			continue
		}
		if isArchivePath(it.Path) {
			// Recursive walls can contain archive media; leave those to
			// visible cards as well.
			continue
		}
		key := thumbKey(it, size)
		if e := a.thumbs[key]; e != nil {
			// Already decoded for a visible card, so the file is cached too.
			continue
		}
		if a.thumbLoad[key+"|f"] {
			// A visible card is loading it right now; a fill would duplicate it.
			continue
		}
		priority := thumbPrefetchBase + float64(a.prefetchNext)
		if a.submitThumbTask(key+"|f", key, it, size, priority, a.thumbFrame, thumbStageFinal, true) {
			a.prefetchActive++
		}
	}
	a.syncFillTask(t)
}

// taskKindFill is the only background task: filling a folder's thumbnail
// cache. The viewer's original-resolution decode is not a task because it can
// only happen while the viewer owns the window, where the status bar and the
// task panel are not drawn.
const taskKindFill = "fill"

// fillWidth is how many background fills may be outstanding. Four decode at
// once when the app is at rest; two while the user is scrolling, so the cards
// under the pointer keep most of the workers.
func (a *App) fillWidth(now time.Time) int {
	if now.Sub(a.lastGridActivity) < thumbFillBusyWindow {
		return thumbFillBusy
	}
	return thumbFillIdle
}

// noteGridActivity records that the grid moved, which is what narrows the fill.
func (a *App) noteGridActivity(t *Tab) {
	if t == nil {
		return
	}
	if t.Scroll.Y() != a.lastGridScrollY {
		a.lastGridScrollY = t.Scroll.Y()
		a.lastGridActivity = time.Now()
	}
}

// syncFillTask mirrors the folder fill into the task list: it starts a row on
// the first frame that has work, reports how much is still outstanding, and
// finishes it once the folder is exhausted.
func (a *App) syncFillTask(t *Tab) {
	if t == nil || len(t.All) == 0 {
		return
	}
	total := len(t.All)
	// The cursor counts pictures handed to the workers; the ones still in
	// flight are not finished. Subtracting the in-flight count from the total
	// instead, as this once did, reported almost 100% from the first frame.
	done := a.prefetchNext - a.prefetchActive
	if done < 0 {
		done = 0
	}
	task := a.taskByKind(taskKindFill)
	if a.prefetchNext >= total && a.prefetchActive == 0 {
		if task != nil {
			a.finishTask(task.ID)
		}
		return
	}
	if task == nil {
		folder := t.Name
		task = a.startTask(taskKindFill, "补载缩略图", folder, total, func() { a.stopThumbFill(t) })
	}
	a.setTaskProgress(task.ID, done, total)
}

// stopThumbFill is the user cancelling a folder fill. The marker keeps the next
// grid frame from queueing the same work again.
func (a *App) stopThumbFill(t *Tab) {
	if t == nil {
		return
	}
	a.fillStoppedTab = t
	a.fillStoppedGen = t.Gen
	a.cancelThumbPrefetch()
}

// cancelThumbPrefetch drops the queued remainder of a folder fill. The cursor
// restarts at the top of the next listing, so a folder visited again warms the
// files that were skipped rather than repeating nothing.
func (a *App) cancelThumbPrefetch() {
	if a.prefetchTab == nil && a.prefetchNext == 0 && a.prefetchActive == 0 {
		return
	}
	a.prefetchTab = nil
	a.prefetchNext = 0
	a.prefetchActive = 0
	if a.thumbQueue != nil {
		for _, key := range a.thumbQueue.dropPreload() {
			delete(a.thumbLoad, key)
		}
	}
}

func (a *App) thumbWorker() {
	for {
		task := a.thumbQueue.next()
		if task == nil {
			return
		}
		a.runThumbTask(task)
	}
}

// runThumbTask loads one queued thumbnail and applies the result on the main
// thread.
func (a *App) runThumbTask(task *thumbTask) {
	if !task.preload && isRemotePath(task.item.Path) {
		remoteThumbSlots <- struct{}{}
		defer func() { <-remoteThumbSlots }()
	}
	if task.preload {
		// Background fill: stop at the disk cache. No bitmap, no dims, no
		// repaint; the card decodes from cache when it becomes visible. The
		// fill's width is bounded by how many tasks the pump queues, not by a
		// slot taken here, because a worker parked on a fill would leave a
		// visible card waiting behind it.
		_, _ = getThumb(context.Background(), task.item, task.size)
		a.update(func() {
			delete(a.thumbLoad, task.key)
			a.thumbQueue.done(task.key)
			if a.prefetchActive > 0 {
				a.prefetchActive--
			}
			a.pumpThumbPrefetch(a.tab())
		})
		return
	}
	var data []byte
	var src image.Image
	var dims dimInfo
	if task.stage == thumbStagePreview {
		data, _ = embeddedThumbPreview(task.item, task.size)
	} else {
		// The pixels come back whenever the backend had them anyway, which is
		// every card that is rendered rather than read from the cache.
		rendered, err := renderThumbForCard(context.Background(), task.item, task.size)
		data, src, dims = rendered.Data, rendered.Img, rendered.Dims
		if err != nil {
			data = nil
		}
		a.postThumbResult(task, data, src, dims, a.thumbQueue)
		if err == nil && !rendered.Cached && len(rendered.Data) > 0 {
			// After the bitmap has been handed over: the picture reaches the
			// screen before the worker spends time on its own cache file.
			writeThumbCache(thumbCachePath(task.item, task.size), rendered.Data)
		}
		return
	}
	a.postThumbResult(task, data, src, dims, a.thumbQueue)
}

// postThumbResult turns encoded card bytes into the in-memory bitmap and hands
// them to the window thread. q is the lane the task came from, so its running
// marker is cleared on the right queue. dims carries dimensions already known
// by the renderer; archive cards use it so the result never opens the entry a
// second time through imageDims.
func (a *App) postThumbResult(task *thumbTask, data []byte, src image.Image, dims dimInfo, q *thumbQueue) {
	var bmp *ui.Bitmap
	var err error
	if task.stage == thumbStageFinal && src != nil {
		// The bytes were just rendered from these pixels, so decoding them
		// back would be a second, pointless trip through the JPEG codec.
		bmp = ui.NewBitmap(src)
	} else {
		bmp, err = ui.DecodeBitmap(data)
	}
	if (err != nil || bmp == nil) && task.stage == thumbStageFinal {
		if data, e := brokenThumb(task.item, task.size); e == nil {
			bmp, err = ui.DecodeBitmap(data)
		}
	}
	d := dims
	if err == nil && task.stage == thumbStageFinal && task.item.Kind == "image" && d.W <= 0 {
		d = imageDims(task.item.Path, task.item.Mtime)
	}
	if q == nil {
		q = a.thumbQueue
	}
	a.update(func() {
		delete(a.thumbLoad, task.key)
		q.done(task.key)
		if err != nil || bmp == nil {
			return
		}
		w, h := bmp.Size()
		a.thumbClock++
		e := &thumbEntry{Bmp: bmp, At: a.thumbClock, Bytes: int64(w * h * 4), Preview: task.stage == thumbStagePreview}
		old := a.thumbs[task.base]
		if old != nil {
			if !old.Preview && e.Preview {
				// A full image already won; do not replace it with a
				// late preview.
				bmp.ReleasePixels()
				return
			}
			a.thumbBytes -= old.Bytes
			old.Bmp.ReleasePixels()
		}
		a.thumbs[task.base] = e
		a.thumbBytes += e.Bytes
		if d.W > 0 && (task.item.W == 0 || task.item.H == 0) {
			task.item.W, task.item.H, task.item.Orient = d.W, d.H, d.Orient
			task.item.HasThumb = d.Thumb
		}
		a.pruneThumbs()
		a.refreshThumbs()
	})
}

// refreshThumbs coalesces the invalidations from a burst of workers into one
// redraw per pending frame. A 300-image folder otherwise invalidates the
// window hundreds of times while the thumbnails arrive.
func (a *App) refreshThumbs() {
	if a.thumbPendingRefresh {
		return
	}
	a.thumbPendingRefresh = true
	a.later(func() {
		a.thumbPendingRefresh = false
		a.refresh()
	})
}

func (a *App) thumb(it *Item, size int) *ui.Bitmap {
	if e := a.thumbs[thumbKey(it, size)]; e != nil {
		// Mark the card as recently used. The cache is tiny, so a monotonic
		// stamp plus an on-demand scan is cheaper than maintaining an LRU list
		// on every frame the grid paints.
		a.thumbClock++
		e.At = a.thumbClock
		return e.Bmp
	}
	return nil
}

func (a *App) pruneThumbs() {
	for len(a.thumbs) > thumbCacheMax || a.thumbBytes > thumbCacheBytesMax {
		var oldestKey string
		var oldestAt int64 = 1<<63 - 1
		for key, e := range a.thumbs {
			if e != nil && e.At < oldestAt {
				oldestAt, oldestKey = e.At, key
			}
		}
		if oldestKey == "" {
			break
		}
		e := a.thumbs[oldestKey]
		a.thumbBytes -= e.Bytes
		if e.Bmp != nil {
			e.Bmp.ReleasePixels()
		}
		delete(a.thumbs, oldestKey)
	}
}
