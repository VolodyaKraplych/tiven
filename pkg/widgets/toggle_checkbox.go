package widgets

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Checkbox Widget

type Checkbox struct {
	Label         string
	Checked       bool
	Indeterminate bool
	Disabled      bool
	Hovered       bool
}

func (cb *Checkbox) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	if cb.Disabled {
		if cb.Hovered {
			cb.Hovered = false
			return false, true
		}
		return false, false
	}
	hov := r.Contains(float32(in.MouseX), float32(in.MouseY))
	if hov != cb.Hovered {
		cb.Hovered = hov
		redraw = true
	}
	if hov && in.Clicked {
		if cb.Indeterminate {
			cb.Indeterminate = false
			cb.Checked = true
		} else {
			cb.Checked = !cb.Checked
		}
		changed = true
		redraw = true
	}
	return changed, redraw
}

func (cb *Checkbox) UpdateFocused(r core.Rect, in *core.InputSnapshot, focused bool) (changed bool, redraw bool) {
	changed, redraw = cb.Update(r, in)
	if focused && !cb.Disabled && (in.KeyPressed == core.KeyEnter || in.TextUTF8 == " ") {
		if cb.Indeterminate {
			cb.Indeterminate = false
			cb.Checked = true
		} else {
			cb.Checked = !cb.Checked
		}
		changed = true
		redraw = true
	}
	return changed, redraw
}

func (cb *Checkbox) Draw(u *render.UIBuilder, pal *core.ThemePalette, r core.Rect, accent uint32) {
	pal = core.ResolveTheme(pal)
	boxSize := float32(19)
	bx := r.X
	by := r.Y + (r.H-boxSize)*0.5

	bg := pal.InputBg
	bdr := pal.Border
	if cb.Disabled {
		bg = pal.ChipBg
		bdr = pal.BorderSub
		if cb.Checked || cb.Indeterminate {
			bg = pal.TrackBorder
		}
	} else {
		if cb.Hovered {
			halo := core.WithAlpha(accent, 32)
			u.Rect(bx-2, by-2, boxSize+4, boxSize+4, halo, halo, 0, 6, 0)
			bdr = accent
		}
		if cb.Checked || cb.Indeterminate {
			bg = accent
			if cb.Hovered {
				bdr = lightenColor(accent, 1.2)
			} else {
				bdr = lightenColor(accent, 1.15)
			}
		}
	}
	u.Rect(bx, by, boxSize, boxSize, bg, 0, bdr, 5, 1.5)
	if cb.Indeterminate {
		render.DrawIcon(u, "minus", bx+2.5, by+2.5, 14, pal.AccentText)
	} else if cb.Checked {
		render.DrawIcon(u, "check", bx+2.5, by+2.5, 14, pal.AccentText)
	}

	th := render.LineHeight(core.FontSans, 13, u.Scale)
	labelCol := pal.TextSecondary
	if cb.Disabled {
		labelCol = pal.TextMuted
	} else if cb.Hovered {
		labelCol = pal.TextPrimary
	}
	u.Text(bx+boxSize+9, r.Y+(r.H-th)*0.5, core.FontSans, 13, labelCol, cb.Label)
}

// Toggle Switch Widget (core.Spring-Animated Knob & Track Color)

type Toggle struct {
	Label    string
	On       bool
	Disabled bool
	Hovered  bool
	anim     core.Spring
	inited   bool
}

func NewToggle(label string, on bool) *Toggle {
	initVal := float32(0)
	if on {
		initVal = 1
	}
	return &Toggle{
		Label:  label,
		On:     on,
		anim:   core.NewSpring(initVal, 420, 41),
		inited: true,
	}
}

func (tg *Toggle) ensureInit() {
	if !tg.inited {
		initVal := float32(0)
		if tg.On {
			initVal = 1
		}
		tg.anim = core.NewSpring(initVal, 420, 41)
		tg.inited = true
	}
}

func (tg *Toggle) StepAnim(dt float32) bool {
	tg.ensureInit()
	if tg.On {
		tg.anim.Target = 1
	} else {
		tg.anim.Target = 0
	}
	return tg.anim.Step(dt)
}

func (tg *Toggle) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	tg.ensureInit()
	if tg.Disabled {
		if tg.Hovered {
			tg.Hovered = false
			return false, true
		}
		return false, false
	}
	hov := r.Contains(float32(in.MouseX), float32(in.MouseY))
	if hov != tg.Hovered {
		tg.Hovered = hov
		redraw = true
	}
	if hov && in.Clicked {
		tg.On = !tg.On
		if tg.On {
			tg.anim.Target = 1
		} else {
			tg.anim.Target = 0
		}
		changed = true
		redraw = true
	}
	return changed, redraw
}

func (tg *Toggle) UpdateFocused(r core.Rect, in *core.InputSnapshot, focused bool) (changed bool, redraw bool) {
	changed, redraw = tg.Update(r, in)
	if focused && !tg.Disabled && (in.KeyPressed == core.KeyEnter || in.TextUTF8 == " ") {
		tg.On = !tg.On
		if tg.On {
			tg.anim.Target = 1
		} else {
			tg.anim.Target = 0
		}
		changed = true
		redraw = true
	}
	return changed, redraw
}

func (tg *Toggle) Draw(u *render.UIBuilder, pal *core.ThemePalette, r core.Rect, accent uint32) {
	pal = core.ResolveTheme(pal)
	tg.ensureInit()
	trackW := float32(40)
	trackH := float32(22)
	if r.H > 0 && r.H < trackH {
		trackH = r.H
		if trackH < 14 {
			trackH = 14
		}
		trackW = trackH * 1.82
	}
	if tg.Label == "" && r.W > 0 && r.W < trackW {
		trackW = r.W
	}
	tx := r.X + r.W - trackW
	ty := r.Y + (r.H-trackH)*0.5

	if tg.Label != "" {
		th := render.LineHeight(core.FontSans, 13, u.Scale)
		labelCol := pal.TextSecondary
		if tg.Disabled {
			labelCol = pal.TextMuted
		} else if tg.Hovered {
			labelCol = pal.TextPrimary
		}
		u.Text(r.X, r.Y+(r.H-th)*0.5, core.FontSans, 13, labelCol, tg.Label)
	}

	t := tg.anim.Pos
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	offBdr := pal.TrackBorder
	if tg.Hovered {
		offBdr = accent
	}
	effAccent := accent
	if tg.Disabled {
		effAccent = pal.TrackBorder
	}
	trackBg := core.LerpColor(pal.TrackBg, effAccent, t)
	trackBdr := core.LerpColor(offBdr, lightenColor(effAccent, 1.15), t)
	knobCol := core.LerpColor(pal.TextSecondary, pal.KnobBg, t)
	pad := float32(3)
	knobSize := trackH - pad*2
	if knobSize < 8 {
		knobSize = 8
	}
	knobX := tx + pad + t*(trackW-knobSize-pad*2)
	knobY := ty + (trackH-knobSize)*0.5

	u.Rect(tx, ty, trackW, trackH, trackBg, 0, trackBdr, trackH*0.5, 1.25)
	u.Rect(knobX, knobY, knobSize, knobSize, knobCol, 0, 0, knobSize*0.5, 0)
}
