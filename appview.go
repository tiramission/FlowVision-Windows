package main

import (
	"flowvision/internal/components"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) attach(win *mygo.Window) {
	a.win = win
	if a.sidebarScroll == nil {
		a.sidebarScroll = ui.NewScrollState()
	}
	if a.tabScroll == nil {
		a.tabScroll = ui.NewScrollState()
	}
	a.loadTab(a.tabs[a.active], false)
}

func (a *App) tab() *Tab {
	if a.active < 0 || a.active >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.active]
}

// refresh asks the view to take the app's fields up again. The view is built
// once and its bindings recompute from the memos that read viewRev, so the
// bump wakes only the values that changed: a field changed and refresh()
// called still shows, and nothing is remade.
func (a *App) refresh() {
	if a.viewRev == nil {
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	a.viewMu.Lock()
	if a.buildingView {
		a.refreshPending = true
		a.viewMu.Unlock()
		return
	}
	a.viewMu.Unlock()
	if a.win != nil {
		// A signal lives on the window's thread: a refresh from a goroutine
		// posts the write there, as the frame's other state changes do.
		a.win.Update(a.bumpView)
		return
	}
	// A Tester has no window thread: the request from a handler is applied on
	// the next frame, on the goroutine that makes it.
	a.viewMu.Lock()
	// A press in progress holds a rebuilt region still: remaking it would drop
	// the pointer the control captured, and a drag would stop at its first
	// move. (Regions already bound to signals update in place and are not
	// affected by this.)
	if a.pointerDown {
		a.viewMu.Unlock()
		return
	}
	a.tickPending = true
	a.viewMu.Unlock()
}

// bumpView bumps the view revision on the window's thread. Every memo the
// view binds to recomputes and wakes its readers only where the value moved.
func (a *App) bumpView() {
	if a.viewRev != nil {
		// Fields the app changed itself reach the signals bound to them first,
		// so the widgets follow before the view's memos read them.
		components.SyncFields()
		a.viewRev.Update(func(v int) int { return v + 1 })
	}
}

// applyTick applies a refresh asked for between frames, on the frame's thread.
func (a *App) applyTick() bool {
	a.viewMu.Lock()
	want := a.tickPending
	a.tickPending = false
	a.viewMu.Unlock()
	if want {
		a.bumpView()
	}
	return want
}

// later runs a command after the current build pass, so a menu or a row can
// change the collection it was built from without interrupting the loop.
func (a *App) later(fn func()) {
	a.pending = append(a.pending, fn)
	// In 1.0 a handler runs between frames, so queueing alone would leave the
	// command waiting for something else to redraw. A command queued while the
	// view is being made runs at the end of that same pass.
	a.viewMu.Lock()
	building := a.buildingView
	a.viewMu.Unlock()
	if !building {
		// A command queued from a handler runs now: nothing else will come for
		// it, since the view is not being made.
		a.runPending()
		a.refresh()
	}
}

func (a *App) runPending() {
	if len(a.pending) == 0 {
		return
	}
	jobs := a.pending
	a.pending = nil
	for _, fn := range jobs {
		fn()
	}
}

func (a *App) update(fn func()) {
	if a.win == nil {
		// A Tester has no window thread. A result that arrives between frames
		// runs at once, as it always did; one that arrives while the tree is
		// being made waits for the next frame, which is what a window's Update
		// would have made it do.
		a.viewMu.Lock()
		building := a.buildingView
		if !building {
			a.inWorker = true
		}
		a.viewMu.Unlock()
		if !building {
			// Two workers finishing together would otherwise write the tree's
			// maps at the same time; a window's Update runs them one after the
			// other on its thread, and this is that turn.
			a.applyMu.Lock()
			fn()
			a.applyMu.Unlock()
			a.viewMu.Lock()
			a.inWorker = false
			a.viewMu.Unlock()
			a.refresh()
			return
		}
		a.queueModel(fn)
		return
	}
	a.win.Update(fn)
}

func (a *App) queueModel(fn func()) {
	a.modelMu.Lock()
	a.modelQueue = append(a.modelQueue, fn)
	a.modelMu.Unlock()
	a.refresh()
}

// drainModel runs what workers handed over, on the thread making the frame.
func (a *App) drainModel() {
	a.modelMu.Lock()
	jobs := a.modelQueue
	a.modelQueue = nil
	a.modelMu.Unlock()
	for _, fn := range jobs {
		fn()
	}
}
