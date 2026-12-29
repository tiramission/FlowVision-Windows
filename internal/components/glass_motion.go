package components

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// glassTween eases a value between states for custom-painted controls. It is
// driven from within Draw, asking for animation frames only while moving, and
// snaps immediately when the system asks for reduced motion.
type glassTween struct {
	from, to, shown float32
	turned          bool
	start           time.Time
}

func newGlassTween(v float32) *glassTween {
	return &glassTween{from: v, to: v, shown: v}
}

// set starts moving toward to from wherever the control currently shows.
func (k *glassTween) set(to float32) {
	if to == k.to {
		return
	}
	k.from, k.to, k.turned = k.shown, to, true
}

// at returns the eased value for the frame being painted.
func (k *glassTween) at(p *ui.Painter, d time.Duration) float32 {
	if k.turned {
		k.turned, k.start = false, p.Now()
	}
	el := p.Now().Sub(k.start)
	if k.from == k.to || el >= d || p.ReduceMotion() {
		k.from, k.shown = k.to, k.to
		return k.to
	}
	f := float32(el) / float32(d)
	f = 1 - (1-f)*(1-f)*(1-f)
	p.AnimationFrame()
	k.shown = k.from + (k.to-k.from)*f
	return k.shown
}
