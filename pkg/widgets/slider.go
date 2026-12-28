package widgets

import (
	"math"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Slider Widget

type Slider struct {
	sb       core.StrBuf
	Label    string
	Min      float32
	Max      float32
	Value    float32
	Unit     string
	Decimals int
	Disabled bool
	Dragging bool
	Hovered  bool
}

func (sl *Slider) clamp() {
	if sl.Value < sl.Min {
		sl.Value = sl.Min
	}
	if sl.Value > sl.Max {
		sl.Value = sl.Max
	}
}

func (sl *Slider) setFromMouseX(r core.Rect, mx float32) bool {
	trackX := r.X + 8
	trackW := r.W - 16
	if trackW <= 1 {
		return false
	}
	t := (mx - trackX) / trackW
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	nv := sl.Min + t*(sl.Max-sl.Min)
	if math.Abs(float64(nv-sl.Value)) > 1e-4 {
		sl.Value = nv
		return true
	}
	return false
}

func (sl *Slider) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	if sl.Disabled {
		sl.Hovered, sl.Dragging = false, false
		return false, false
	}
	hov := r.Contains(float32(in.MouseX), float32(in.MouseY))
	if hov != sl.Hovered {
		sl.Hovered = hov
		redraw = true
	}
	if hov && in.JustPressed() {
		sl.Dragging = true
		if sl.setFromMouseX(r, float32(in.MouseX)) {
			changed = true
		}
		redraw = true
	}
	if sl.Dragging {
		if in.MouseDown {
			if sl.setFromMouseX(r, float32(in.MouseX)) {
				changed = true
				redraw = true
			}
		} else {
			sl.Dragging = false
			redraw = true
		}
	}
	if hov && in.ScrollY != 0 && !sl.Dragging {
		step := (sl.Max - sl.Min) * 0.04
		if in.ScrollY < 0 {
			sl.Value += step
		} else {
			sl.Value -= step
		}
		sl.clamp()
		changed = true
		redraw = true
	}
	return changed, redraw
}

func (sl *Slider) UpdateFocused(r core.Rect, in *core.InputSnapshot, focused bool) (changed bool, redraw bool) {
	changed, redraw = sl.Update(r, in)
	if !focused || sl.Disabled || sl.Max <= sl.Min {
		return changed, redraw
	}
	step := (sl.Max - sl.Min) * 0.05
	if (in.Mods & core.ModShift) != 0 {
		step *= 2
	}
	prev := sl.Value
	switch in.KeyPressed {
	case core.KeyLeft, core.KeyDown:
		sl.Value -= step
	case core.KeyRight, core.KeyUp:
		sl.Value += step
	case core.KeyHome:
		sl.Value = sl.Min
	case core.KeyEnd:
		sl.Value = sl.Max
	}
	sl.clamp()
	if math.Abs(float64(sl.Value-prev)) > 1e-4 {
		changed = true
		redraw = true
	}
	return changed, redraw
}

func (sl *Slider) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	th = core.ResolveTheme(th)
	sl.clamp()
	u.Text(r.X, r.Y+2, core.FontSans, 13, th.TextSecondary, sl.Label)

	dec := max(sl.Decimals, 0)
	valStr := sl.sb.Reset().Float32(sl.Value, dec).Str(sl.Unit).StringUnsafe()
	vw, _ := render.MeasureText(valStr, core.FontMono, 13, u.Scale)
	u.Text(r.X+r.W-vw, r.Y+2, core.FontMono, 13, accent, valStr)

	trackX := r.X + 8
	trackW := r.W - 16
	trackY := r.Y + 29
	trackH := float32(6)
	u.Rect(trackX, trackY, trackW, trackH, th.TrackBg, 0, th.TrackBorder, 3, 1.0)

	ratio := float32(0)
	if sl.Max > sl.Min {
		ratio = (sl.Value - sl.Min) / (sl.Max - sl.Min)
	}
	fillW := trackW * ratio
	if fillW > 2 {
		u.Rect(trackX, trackY, fillW, trackH, accent, 0, 0, 3, 0)
	}

	knobSize := float32(16)
	kx := trackX + fillW - knobSize*0.5
	ky := trackY + (trackH-knobSize)*0.5
	knobBdr := accent
	if sl.Dragging || sl.Hovered {
		knobBdr = th.TextPrimary
	}
	u.Rect(kx, ky, knobSize, knobSize, th.KnobBg, 0, knobBdr, knobSize*0.5, 2.0)
}
