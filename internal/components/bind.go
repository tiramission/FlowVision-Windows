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
