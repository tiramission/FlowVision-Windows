package components

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SwitchOptions controls the visible label independently of the accessible name.
type SwitchOptions struct {
	// HideLabel hides the adjacent text while retaining the switch's accessible name.
	HideLabel bool
	// Compact draws a smaller switch for dense rows.
	Compact bool
}

// Switch creates a switch toggling *on, with a label. The label is also the
// accessible name. Edits are written back to the field and ask for a render.
//
// The track and knob are painted here rather than by MyGo's Switch so the
// control matches the glass material: a tinted translucent track with an inset
// rim, and a frosted knob that lifts off it with a soft shadow.
func Switch(on *bool, label string, options ...SwitchOptions) Control {
	c := ui.Current()
	var o SwitchOptions
	if len(options) > 0 {
		o = options[0]
	}
	t := c.Theme()
	sig := BindBool(on)
	row := ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center))
	sw := glassSwitch(sig).Label(label)
	if o.Compact {
		sw.Style(s.AlignSelf(s.Center))
	}
	sw.OnChange(func() { CommitBool(on, sig) })
	row.Children(func() {
		_ = sw
		if !o.HideLabel && label != "" {
			ui.Text(label).Style(s.SingleLine(true), s.TextColor(s.Palette.Text))
		}
	})
	return C(row)
}

func glassSwitch(sig *ui.Signal[bool]) ui.Element {
	el := ui.SwitchBase(sig)
	el.Style(
		s.Width(36), s.Height(20), s.Padding(0), s.NoShrink(true),
		s.Cursor(s.CursorPointer),
	)
	el.FocusRing(false)
	var start float32
	if sig.Peek() {
		start = 1
	}
	k := newGlassTween(start)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		th := p.Theme()
		pos := k.at(p, 140*time.Millisecond)
		rad := r.H / 2
		text := th.Resolve(s.Palette.Text)
		accent := th.Resolve(s.Palette.Accent)

		off := text.Alpha(.10)
		on := accent.Alpha(.84)
		if th.Dark {
			off, on = text.Alpha(.13), accent.Alpha(.72)
		}
		face := off.Mix(on, pos)
		p.Fill(r, face, rad)

		rim := text.Alpha(.17).Mix(accent.Alpha(.55), pos*.7)
		if th.Dark {
			rim = text.Alpha(.21).Mix(accent.Alpha(.50), pos*.7)
		}
		if p.Hovered() {
			rim = rim.Mix(text.Alpha(.24), .35)
		}
		p.Border(r, rim, 1, rad)
		// A narrow top sheen makes the recessed face read as glass rather than a
		// flat pill; it stays subtle so the on/off color remains the signal.
		gloss := s.RGBA(255, 255, 255, .28)
		if th.Dark {
			gloss = s.RGBA(255, 255, 255, .10)
		}
		p.Clip(r, rad, func() {
			p.Fill(ui.Rect{X: r.X + 3, Y: r.Y + 1.2, W: r.W - 6, H: 1.5}, gloss, 1)
		})

		const inset float32 = 2
		d := r.H - 2*inset
		knob := ui.Rect{X: r.X + inset + pos*(r.W-r.H), Y: r.Y + inset, W: d, H: d}
		drop := s.RGBA(0, 0, 0, .20)
		if th.Dark {
			drop = s.RGBA(0, 0, 0, .45)
		}
		p.Shadow(knob, d/2, 0, 1, 3, 0, drop)
		knobFace := s.RGBA(255, 255, 255, .98)
		knobRim := text.Alpha(.14)
		if th.Dark {
			knobFace, knobRim = s.RGBA(244, 247, 250, .94), s.RGBA(255, 255, 255, .22)
		}
		p.Fill(knob, knobFace, d/2)
		p.Border(knob, knobRim, 1, d/2)
		p.Fill(ui.Rect{X: knob.X + d*.26, Y: knob.Y + 2, W: d * .48, H: 1.5}, s.RGBA(255, 255, 255, .65), 1)

		if el.FocusVisible() {
			p.FocusRing(r, rad)
		}
	})
	ui.Effect(func() {
		if sig.Get() {
			k.set(1)
		} else {
			k.set(0)
		}
		el.FocusVisible()
		el.Repaint()
	})
	return el
}
