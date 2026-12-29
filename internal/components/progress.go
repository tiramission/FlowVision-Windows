package components

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Progress creates a horizontal progress bar. Values in [0, 1] show completion;
// negative values show indeterminate activity. Name the indicator with Label.
func Progress(value float64) Control {
	c := ui.Current()
	t := c.Theme()
	value = progressValue(value)
	e := ui.Box().Style(s.Height(t.Space(1.5)), s.Width(s.Fill)).Role(ui.RoleProgress).Range(0, 1, value)
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		drawProgressBar(p, r, value)
	})
	return C(e)
}

// ProgressMemo is Progress following a memo of its value: the bar repaints
// when the memo changes, without remaking the element.
func ProgressMemo(value *ui.Memo[float64]) Control {
	c := ui.Current()
	t := c.Theme()
	v := progressValue(value.Peek())
	e := ui.Box().Style(s.Height(t.Space(1.5)), s.Width(s.Fill)).Role(ui.RoleProgress).Range(0, 1, v)
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		drawProgressBar(p, r, progressValue(value.Peek()))
	})
	ui.Effect(func() {
		_ = value.Get()
		e.Repaint()
	})
	return C(e)
}

func drawProgressBar(p *ui.Painter, r ui.Rect, value float64) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	th := p.Theme()
	rad := r.H / 2
	text := th.Resolve(s.Palette.Text)
	track := text.Alpha(.08)
	if th.Dark {
		track = text.Alpha(.11)
	}
	p.Fill(r, track, rad)
	x, w := r.X, r.W*float32(value)
	if value < 0 {
		phase := progressPhase(p)
		w = r.W * 0.3
		x = r.X + (r.W-w)*float32((1-math.Cos(phase*2*math.Pi))/2)
	}
	if w > 0 {
		fill := th.Resolve(s.Palette.Accent).Alpha(.90)
		if th.Dark {
			fill = th.Resolve(s.Palette.Accent).Alpha(.84)
		}
		p.Clip(r, rad, func() { p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, fill, rad) })
	}
}

// ProgressRing creates a circular progress indicator with the same value
// semantics as Progress. Completion starts at twelve o'clock, clockwise.
func ProgressRing(value float64) Control {
	c := ui.Current()
	t := c.Theme()
	value = progressValue(value)
	e := ui.Box().Style(s.Width(t.Space(8)), s.Height(t.Space(8))).Role(ui.RoleProgress).Range(0, 1, value)
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		d := min(r.W, r.H)
		if d <= 0 {
			return
		}
		th := p.Theme()
		width := min(th.Space(0.75), d/4)
		radius := (d - width) / 2
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		var track ui.Path
		track.Circle(cx, cy, radius)
		trackColor := th.Resolve(s.Palette.Text).Alpha(.08)
		if th.Dark {
			trackColor = th.Resolve(s.Palette.Text).Alpha(.12)
		}
		p.StrokePath(&track, width, trackColor)
		start, sweep := -math.Pi/2, value*2*math.Pi
		if value < 0 {
			start += progressPhase(p) * 2 * math.Pi
			sweep = math.Pi / 2
		}
		if sweep <= 0 {
			return
		}
		var fill ui.Path
		if value == 1 {
			fill.Circle(cx, cy, radius)
		} else {
			progressArc(&fill, cx, cy, radius, start, sweep)
		}
		p.StrokePath(&fill, width, th.Resolve(s.Palette.Accent).Alpha(.90))
	})
	return C(e)
}

func progressValue(value float64) float64 {
	if math.IsNaN(value) {
		return 0
	}
	if value < 0 {
		return -1
	}
	return min(value, 1)
}

func progressPhase(p *ui.Painter) float64 {
	if p.ReduceMotion() {
		return 0.25
	}
	p.AnimationFrame()
	return float64(p.Now().UnixMilli()%1400) / 1400
}

// progressArc draws an arc as a polyline of short segments: the path primitive
// has no arc, and a ring this thin shows no faceting at one step per degree.
func progressArc(path *ui.Path, cx, cy, radius float32, start, sweep float64) {
	const step = math.Pi / 180
	first := true
	for a := 0.0; a < sweep; a += step {
		angle := start + a
		x := cx + radius*float32(math.Cos(angle))
		y := cy + radius*float32(math.Sin(angle))
		if first {
			path.MoveTo(x, y)
			first = false
			continue
		}
		path.LineTo(x, y)
	}
	angle := start + sweep
	path.LineTo(cx+radius*float32(math.Cos(angle)), cy+radius*float32(math.Sin(angle)))
}
