package widgets

import (
	"math"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// ScrollView Widget (Virtualized + Smooth Inertial core.Spring + Scroll-Blit)

type ScrollView struct {
	OffsetY        float32
	TargetY        float32
	SmoothEnabled  bool
	ContentHeight  float32
	lastRenderedY  float32
	dragBar        bool
	scrolling      bool
	dragStartMouse float32
	dragStartOff   float32
	ScrollbarW     float32
}

// IsScrolling reports whether the view is actively scrolling or dragging its scrollbar.
func (sv *ScrollView) IsScrolling() bool {
	return sv != nil && (sv.scrolling || sv.dragBar)
}

// ClipRect returns the content clip rectangle inside view, excluding the scrollbar gutter.
func (sv *ScrollView) ClipRect(view core.Rect) core.Rect {
	w := view.W - sv.ScrollbarW - 8
	if w < 0 {
		w = 0
	}
	h := view.H - 4
	if h < 0 {
		h = 0
	}
	return core.Rect{X: view.X + 2, Y: view.Y + 2, W: w, H: h}
}

func NewScrollView() *ScrollView {
	return &ScrollView{
		ScrollbarW:    10,
		SmoothEnabled: true,
	}
}

func (sv *ScrollView) maxOffset(viewH float32) float32 {
	m := sv.ContentHeight - viewH
	if m < 0 {
		return 0
	}
	return m
}

func (sv *ScrollView) Clamp(viewH float32) {
	maxO := sv.maxOffset(viewH)
	if sv.TargetY < 0 {
		sv.TargetY = 0
	}
	if sv.TargetY > maxO {
		sv.TargetY = maxO
	}
	if sv.OffsetY < 0 {
		sv.OffsetY = 0
	}
	if sv.OffsetY > maxO {
		sv.OffsetY = maxO
	}
}

func (sv *ScrollView) JumpTo(y float32) {
	sv.OffsetY = y
	sv.TargetY = y
}

func (sv *ScrollView) StepAnim(viewH, dt float32) bool {
	return sv.StepAnimMode(viewH, dt, false)
}

// StepAnimMode interpolates OffsetY toward TargetY and snaps cleanly below 0.5 px
// so event-driven render loops return to idle sleep. When reducedMotion is true,
// OffsetY snaps immediately to TargetY.
func (sv *ScrollView) StepAnimMode(viewH, dt float32, reducedMotion bool) bool {
	sv.Clamp(viewH)
	if reducedMotion || !sv.SmoothEnabled || sv.dragBar {
		moved := sv.OffsetY != sv.TargetY
		sv.OffsetY = sv.TargetY
		sv.scrolling = sv.dragBar
		return moved
	}
	diff := sv.TargetY - sv.OffsetY
	if float32(math.Abs(float64(diff))) < 0.5 {
		if sv.OffsetY != sv.TargetY {
			sv.OffsetY = sv.TargetY
			sv.scrolling = false
			return true
		}
		sv.scrolling = false
		return false
	}
	stepDt := dt
	if stepDt < 0.001 {
		stepDt = 0.001
	} else if stepDt > 0.025 {
		stepDt = 0.025
	}
	alpha := float32(1.0 - math.Exp(-24.0*float64(stepDt)))
	sv.OffsetY += diff * alpha
	if float32(math.Abs(float64(sv.TargetY-sv.OffsetY))) < 0.5 {
		sv.OffsetY = sv.TargetY
		sv.scrolling = false
		sv.Clamp(viewH)
		return true
	}
	sv.Clamp(viewH)
	active := sv.OffsetY != sv.TargetY
	sv.scrolling = active
	return active
}

func (sv *ScrollView) Update(view core.Rect, in *core.InputSnapshot, speedMul float32) (scrolled bool) {
	if speedMul <= 0.1 {
		speedMul = 1.0
	}
	sv.Clamp(view.H)
	oldTarget := sv.TargetY
	oldOff := sv.OffsetY
	inside := view.Contains(float32(in.MouseX), float32(in.MouseY))

	if inside && in.ScrollY != 0 {
		sv.TargetY += float32(in.ScrollY) * speedMul
		sv.Clamp(view.H)
		if !sv.SmoothEnabled {
			sv.OffsetY = sv.TargetY
		}
	}

	maxO := sv.maxOffset(view.H)
	if maxO > 0 {
		barX := view.X + view.W - sv.ScrollbarW - 4
		barRect := core.Rect{X: barX - 4, Y: view.Y + 4, W: sv.ScrollbarW + 8, H: view.H - 8}
		trackY := view.Y + 6
		trackH := view.H - 12
		thumbH := trackH * (view.H / sv.ContentHeight)
		if thumbH < 28 {
			thumbH = 28
		}
		if thumbH > trackH {
			thumbH = trackH
		}
		usable := trackH - thumbH
		thumbY := trackY
		if usable > 0 {
			thumbY = trackY + (sv.OffsetY/maxO)*usable
		}
		my := float32(in.MouseY)
		if in.JustPressed() && barRect.Contains(float32(in.MouseX), my) {
			sv.dragBar = true
			if my >= thumbY && my <= thumbY+thumbH {
				sv.dragStartMouse = my
				sv.dragStartOff = sv.OffsetY
				sv.TargetY = sv.OffsetY
			} else if usable > 1 {
				sv.OffsetY = ((my - trackY - thumbH*0.5) / usable) * maxO
				sv.Clamp(view.H)
				sv.TargetY = sv.OffsetY
				sv.dragStartMouse = my
				sv.dragStartOff = sv.OffsetY
			} else {
				sv.dragStartMouse = my
				sv.dragStartOff = sv.OffsetY
				sv.TargetY = sv.OffsetY
			}
		}
		if sv.dragBar {
			if in.MouseDown {
				if usable > 1 {
					dy := my - sv.dragStartMouse
					sv.OffsetY = sv.dragStartOff + (dy/usable)*maxO
					sv.Clamp(view.H)
					sv.TargetY = sv.OffsetY
				}
			} else {
				sv.dragBar = false
				sv.Clamp(view.H)
				sv.TargetY = sv.OffsetY
			}
		}
	} else {
		sv.dragBar = false
	}

	scrolled = sv.TargetY != oldTarget || sv.OffsetY != oldOff
	sv.scrolling = scrolled || sv.dragBar
	return scrolled
}

func (sv *ScrollView) Begin(u *render.UIBuilder, view core.Rect, allowBlit bool) {
	_ = allowBlit
	sv.Clamp(view.H)
	sv.lastRenderedY = float32(math.Round(float64(sv.OffsetY)))
	clip := sv.ClipRect(view)
	u.PushClip(clip.X, clip.Y, clip.W, clip.H)
}

func (sv *ScrollView) End(u *render.UIBuilder, th *core.ThemePalette, view core.Rect, accent uint32) {
	th = core.ResolveTheme(th)
	u.PopClip()
	maxO := sv.maxOffset(view.H)
	if maxO <= 0 {
		return
	}
	trackX := view.X + view.W - sv.ScrollbarW - 4
	trackY := view.Y + 6
	trackH := view.H - 12
	u.Rect(trackX, trackY, sv.ScrollbarW, trackH, th.TrackBg, 0, 0, sv.ScrollbarW*0.5, 0)

	thumbH := trackH * (view.H / sv.ContentHeight)
	if thumbH < 28 {
		thumbH = 28
	}
	ratio := sv.OffsetY / maxO
	thumbY := trackY + ratio*(trackH-thumbH)
	col := th.TextMuted
	if sv.dragBar {
		col = accent
	}
	u.Rect(trackX+1, thumbY, sv.ScrollbarW-2, thumbH, col, 0, 0, (sv.ScrollbarW-2)*0.5, 0)
}
