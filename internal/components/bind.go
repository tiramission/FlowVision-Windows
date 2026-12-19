package components

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// The app keeps its model in plain fields and hands the controls pointers to
// them. MyGo 1.0 widgets edit signals instead, so each pointer gets one
// stable signal here, bridged in both directions:
//
//   - the widget writes its signal; the component's OnChange copies it back to
//     the field and calls Touch, so the host re-renders as it did before;
//   - a Watch follows the field, so a value the app changed itself reaches the
//     widget when the view is rebuilt.

var (
	bridgeMu      sync.Mutex
	boolSignals   = map[*bool]*ui.Signal[bool]{}
	stringSignals = map[*string]*ui.Signal[string]{}
	floatSignals  = map[*float64]*ui.Signal[float64]{}
)

// BindBool returns the signal for *p.
func BindBool(p *bool) *ui.Signal[bool] {
	if p == nil {
		return ui.NewSignal(false)
	}
	bridgeMu.Lock()
	sig, ok := boolSignals[p]
	if !ok {
		sig = ui.NewSignal(*p)
		boolSignals[p] = sig
	}
	bridgeMu.Unlock()
	sig.Peek()
	return sig
}

// BindString returns the signal for *p.
func BindString(p *string) *ui.Signal[string] {
	if p == nil {
		return ui.NewSignal("")
	}
	bridgeMu.Lock()
	sig, ok := stringSignals[p]
	if !ok {
		sig = ui.NewSignal(*p)
		stringSignals[p] = sig
	}
	bridgeMu.Unlock()
	sig.Peek()
	return sig
}

// BindFloat returns the signal for *p.
func BindFloat(p *float64) *ui.Signal[float64] {
	if p == nil {
		return ui.NewSignal(float64(0))
	}
	bridgeMu.Lock()
	sig, ok := floatSignals[p]
	if !ok {
		sig = ui.NewSignal(*p)
		floatSignals[p] = sig
	}
	bridgeMu.Unlock()
	sig.Peek()
	return sig
}

// CommitBool copies the widget's value to its field and asks for a render.
func CommitBool(p *bool, sig *ui.Signal[bool]) {
	if p == nil {
		return
	}
	v := sig.Peek()
	if *p == v {
		return
	}
	*p = v
	Touch()
}

// CommitString copies the widget's value to its field and asks for a render.
func CommitString(p *string, sig *ui.Signal[string]) {
	if p == nil {
		return
	}
	v := sig.Peek()
	if *p == v {
		return
	}
	*p = v
	Touch()
}

// CommitFloat copies the widget's value to its field and asks for a render.
func CommitFloat(p *float64, sig *ui.Signal[float64]) {
	if p == nil {
		return
	}
	v := sig.Peek()
	if *p == v {
		return
	}
	*p = v
	Touch()
}

// SyncFields copies a field the app changed itself into the signal bound to
// it: opening a dialog with a draft, or filling a form, reaches the widgets
// bound to those fields. A signal the widget wrote already matches its field
// (Commit copied it), so this only pushes what the app set.
//
// The pending writes are collected under the lock and applied after it is
// released: setting a signal runs its effects synchronously, and an effect
// that binds another field would otherwise take a lock this goroutine already
// holds — Go's mutex is not reentrant, so that is a deadlock.
func SyncFields() {
	type write struct {
		sig any
		val any
	}
	var pending []write

	bridgeMu.Lock()
	for p, sig := range boolSignals {
		if p != nil && sig.Peek() != *p {
			pending = append(pending, write{sig, *p})
		}
	}
	for p, sig := range stringSignals {
		if p != nil && sig.Peek() != *p {
			pending = append(pending, write{sig, *p})
		}
	}
	for p, sig := range floatSignals {
		if p != nil && sig.Peek() != *p {
			pending = append(pending, write{sig, *p})
		}
	}
	bridgeMu.Unlock()
	intMu.Lock()
	for p, sig := range intSignals {
		if p != nil && sig.Peek() != *p {
			pending = append(pending, write{sig, *p})
		}
	}
	intMu.Unlock()

	for _, w := range pending {
		switch sig := w.sig.(type) {
		case *ui.Signal[bool]:
			sig.Set(w.val.(bool))
		case *ui.Signal[string]:
			sig.Set(w.val.(string))
		case *ui.Signal[float64]:
			sig.Set(w.val.(float64))
		case *ui.Signal[int]:
			sig.Set(w.val.(int))
		}
	}
}

// forgetBridges drops every signal, for tests that reuse addresses.
func forgetBridges() {
	bridgeMu.Lock()
	boolSignals = map[*bool]*ui.Signal[bool]{}
	stringSignals = map[*string]*ui.Signal[string]{}
	floatSignals = map[*float64]*ui.Signal[float64]{}
	bridgeMu.Unlock()
}

var (
	intMu      sync.Mutex
	intSignals = map[*int]*ui.Signal[int]{}
)

func bindIntSignal(p *int) *ui.Signal[int] {
	if p == nil {
		return ui.NewSignal(0)
	}
	intMu.Lock()
	sig, ok := intSignals[p]
	if !ok {
		sig = ui.NewSignal(*p)
		intSignals[p] = sig
	}
	intMu.Unlock()
	sig.Peek()
	return sig
}
