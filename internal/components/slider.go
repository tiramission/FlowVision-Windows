package components

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SliderOptions configures a slider's steps.
type SliderOptions struct {
	Step float64
	// OnChange runs after the widget's value has been committed to the bound
	// field, for callers that act on the new value directly instead of polling
	// Changed() during a later rebuild.
	OnChange func(float64)
}

// SliderControl keeps the element and reports the press state.
type SliderControl struct {
	Control
	changed bool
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
//
// With a Step it snaps and shows tick marks; without one it moves freely. The
// track and knob are painted with the glass material: a recessed tinted groove,
// an accent-tinted fill, and a frosted capsule knob that grows into a clear
// lens while held, echoing the system's glass slider.
func Slider(value *float64, lo, hi float64, options ...SliderOptions) *SliderControl {
	sig := BindFloat(value)
	var step float64
	if len(options) > 0 {
		step = options[0].Step
	}
	ticks := sliderTickCount(lo, hi, step)
	height := float32(20)
	if ticks > 0 {
		height = 28
	}
	var sl ui.Element
	if step > 0 {
		sl = ui.SliderBase(sig, lo, hi, ui.SliderOptions{Step: step})
	} else {
		sl = ui.SliderBase(sig, lo, hi)
	}
	sl.Style(s.Height(height), s.MinWidth(80), s.Cursor(s.CursorPointer))
	sl.FocusRing(false)
	held := newGlassTween(0)

	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		th := p.Theme()
		f := sliderFraction(sig.Peek(), lo, hi)
		h := held.at(p, 150*time.Millisecond)
		// Same geometry as MyGo's slider: a 6 DIP bar and a 20x16 knob that
		// travels from its half-width inset on each side.
		const th6, knobW, knobH = float32(6), float32(20), float32(16)
		y := r.Y + 10
		x := r.X + knobW/2 + (r.W-knobW)*f
		track := ui.Rect{X: r.X, Y: y - th6/2, W: r.W, H: th6}
		fill := ui.Rect{X: r.X, Y: y - th6/2, W: x - r.X, H: th6}

		text := th.Resolve(s.Palette.Text)
		accent := th.Resolve(s.Palette.Accent)
		border := th.Resolve(s.Palette.Border)
		trackBg := text.Alpha(.075)
		trackRim := border.Alpha(.45)
		if th.Dark {
			trackBg, trackRim = text.Alpha(.10), text.Alpha(.10)
		}
		if p.Hovered() {
			trackRim = trackRim.Mix(text.Alpha(.22), .5)
		}
		p.Fill(track, trackBg, th6/2)
		p.Border(track, trackRim, 1, th6/2)

		if fill.W > 0 {
			fillFace := accent.Alpha(.90)
			if th.Dark {
				fillFace = accent.Alpha(.82)
			}
			p.Fill(fill, fillFace, th6/2)
			// A thin top sheen keeps the fill translucent beside the glass rim.
			sheen := s.RGBA(255, 255, 255, .28)
			if th.Dark {
				sheen = s.RGBA(255, 255, 255, .18)
			}
			p.Clip(fill, th6/2, func() {
				p.Fill(ui.Rect{X: fill.X + 2, Y: fill.Y + 1.2, W: max(fill.W-4, 0), H: 1.2}, sheen, 1)
			})
		}

		for i := 0; i < ticks; i++ {
			tx := r.X + knobW/2 + (r.W-knobW)*float32(i)/float32(max(ticks-1, 1))
			p.Fill(ui.Rect{X: tx - 0.5, Y: y + knobH/2 + 4, W: 1, H: 6}, th.Resolve(s.Palette.TextMuted).Alpha(.55), 0)
		}

		knob := sliderKnobRect(x, y, h)
		drawGlassSliderKnob(p, th, knob, h)
		if sl.FocusVisible() {
			p.FocusRing(ui.Rect{X: r.X, Y: y - knobH/2 - 2, W: r.W, H: knobH + 4}, (knobH+4)/2)
		}
	})

	ctrl := &SliderControl{}
	sl.OnPress(func(down bool) {
		if down {
			held.set(1)
		} else {
			held.set(0)
		}
		sl.Repaint()
		if Press != nil {
			Press(down)
		}
	})
	sl.OnChange(func() {
		CommitFloat(value, sig)
		ctrl.changed = true
		if len(options) > 0 && options[0].OnChange != nil {
			options[0].OnChange(sig.Peek())
		}
	})
	ui.Effect(func() {
		_ = sig.Get()
		sl.FocusVisible()
		sl.Repaint()
	})
	ctrl.Element = sl
	return ctrl
}

func sliderTickCount(lo, hi, step float64) int {
	if step <= 0 || hi <= lo {
		return 0
	}
	n := int(math.Floor((hi-lo)/step+1e-9)) + 1
	if n > 61 {
		return 0
	}
	return n
}

func sliderFraction(v, lo, hi float64) float32 {
	if hi <= lo || math.IsNaN(v) {
		return 0
	}
	return float32(max(0, min(1, (v-lo)/(hi-lo))))
}

func sliderKnobRect(x, y, held float32) ui.Rect {
	const knobW, knobH = float32(20), float32(16)
	g := 1 + 0.35*held
	return ui.Rect{X: x - knobW*g/2, Y: y - knobH*g/2, W: knobW * g, H: knobH * g}
}

func drawGlassSliderKnob(p *ui.Painter, th *ui.Theme, k ui.Rect, held float32) {
	rad := k.H / 2
	drop := s.RGBA(0, 0, 0, .16)
	if th.Dark {
		drop = s.RGBA(0, 0, 0, .48)
	}
	if held > 0 {
		p.Shadow(k, rad, 0, 8, 14, -3, drop.Alpha(held))
	}
	// Frosted capsule at rest; while held it clears into a lens that shows the
	// track through it at the edges, matching the system glass slider.
	face := s.RGBA(255, 255, 255, .97)
	rim := th.Resolve(s.Palette.Text).Alpha(.15)
	if th.Dark {
		face, rim = s.RGBA(244, 247, 250, .94), s.RGBA(255, 255, 255, .22)
	}
	if held < 1 {
		p.Shadow(k, rad, 0, 0.5, 1, 0, s.RGBA(0, 0, 0, .08*(1-held)))
		p.Shadow(k, rad, 0, 1.5, 7, 0, s.RGBA(0, 0, 0, .12*(1-held)))
		p.Fill(k, face.Alpha(1-held), rad)
	}
	if held > 0 {
		p.Fill(k, s.RGBA(255, 255, 255, .10*held), rad)
		p.Border(k, rim.Alpha(max(held, .35*(1-held))), 1, rad)
		p.Border(ui.Rect{X: k.X + 1, Y: k.Y + 1, W: k.W - 2, H: k.H - 2}, s.RGBA(255, 255, 255, .25*held), 1, rad-1)
	}
	if held < 1 {
		p.Border(k, rim.Alpha(.85*(1-held)), 1, rad)
		p.Fill(ui.Rect{X: k.X + k.W*.25, Y: k.Y + 2, W: k.W * .5, H: 1.5}, s.RGBA(255, 255, 255, .65*(1-held)), 1)
	}
}
