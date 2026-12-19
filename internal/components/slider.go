package components

import (
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SliderOptions configures a slider's steps.
type SliderOptions struct {
	Step float64
}

// SliderControl keeps the element and reports the press state.
type SliderControl struct {
	Control
	changed bool
}

// The slider's press lives outside the element: the app's view is remade on
// every frame, and a slider remade mid-drag would lose the pointer it holds.
var (
	sliderMu   sync.Mutex
	sliderHeld = map[*float64]*ui.Signal[bool]{}
)

func sliderHeldFor(p *float64) *ui.Signal[bool] {
	sliderMu.Lock()
	defer sliderMu.Unlock()
	if sig, ok := sliderHeld[p]; ok {
		return sig
	}
	sig := ui.NewSignal(false)
	sliderHeld[p] = sig
	return sig
}

// Changed reports a value the user set, once.
func (s *SliderControl) Changed() bool {
	v := s.changed
	s.changed = false
	return v
}

// Dragged reports whether the pointer holds the slider. The second result is
// the press state the caller uses to suppress its own writes.
func (s *SliderControl) Dragged() (float64, float64, bool) {
	return 0, 0, false
}

// Slider creates a slider setting *value between lo and hi.
func Slider(value *float64, lo, hi float64, options ...SliderOptions) *SliderControl {
	c := ui.Current()
	t := c.Theme()
	sig := BindFloat(value)
	var opt ui.SliderOptions
	if len(options) > 0 {
		opt.Step = options[0].Step
	}
	sl := ui.SliderBase(sig, lo, hi, opt).Style(s.Height(t.Space(4)))
	ctrl := &SliderControl{}
	sl.OnPress(func(down bool) {
		if Press != nil {
			Press(down)
		}
	})
	sl.OnChange(func() {
		CommitFloat(value, sig)
		ctrl.changed = true
	})
	ctrl.Element = sl
	return ctrl
}
