package widgets

import (
	"math"
	"strconv"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Extended Button Styles (Outline, Ghost, Danger, Success, Disabled)

func OutlineButtonStyle(th *core.ThemePalette, accent uint32) ButtonStyle {
	th = core.ResolveTheme(th)
	if accent == 0 {
		accent = th.Accent
	}
	hovBg := core.WithAlpha(accent, 34)
	downBg := core.WithAlpha(accent, 56)
	txt := accent
	if th.IsLight {
		txt = darkenColor(accent, 0.85)
	}
	return ButtonStyle{
		Bg1: th.Transparent, Bg2: th.Transparent, Border: accent,
		HoverBg1: hovBg, HoverBg2: hovBg, HoverBdr: accent,
		DownBg1: downBg, DownBg2: downBg,
		TextColor: txt, Radius: 6, FontSize: 13, FontID: core.FontBold,
	}
}

func GhostButtonStyle(th *core.ThemePalette) ButtonStyle {
	th = core.ResolveTheme(th)
	return ButtonStyle{
		Bg1: th.Transparent, Bg2: th.Transparent, Border: th.Transparent,
		HoverBg1: th.TabHoverBg, HoverBg2: th.TabHoverBg, HoverBdr: th.BorderSub,
		DownBg1: th.SecDown1, DownBg2: th.SecDown2,
		TextColor: th.SecText, Radius: 6, FontSize: 13, FontID: core.FontBold,
	}
}

func DangerButtonStyle() ButtonStyle {
	p := core.ResolveTheme(nil)
	return ButtonStyle{
		Bg1: p.Danger, Bg2: p.Danger, Border: p.Danger,
		HoverBg1: p.DangerHover, HoverBg2: p.DangerHover, HoverBdr: p.DangerHover,
		DownBg1: p.DangerActive, DownBg2: p.DangerActive,
		TextColor: p.OnDanger, Radius: 6, FontSize: 13, FontID: core.FontBold,
	}
}

func SuccessButtonStyle() ButtonStyle {
	p := core.ResolveTheme(nil)
	return ButtonStyle{
		Bg1: p.Success, Bg2: p.Success, Border: p.Success,
		HoverBg1: p.SuccessHover, HoverBg2: p.SuccessHover, HoverBdr: p.SuccessHover,
		DownBg1: p.SuccessActive, DownBg2: p.SuccessActive,
		TextColor: p.OnStatus, Radius: 6, FontSize: 13, FontID: core.FontBold,
	}
}

func DisabledButtonStyle(th *core.ThemePalette) ButtonStyle {
	th = core.ResolveTheme(th)
	return ButtonStyle{
		Bg1: th.ChipBg, Bg2: th.ChipBg, Border: th.BorderSub,
		HoverBg1: th.ChipBg, HoverBg2: th.ChipBg, HoverBdr: th.BorderSub,
		DownBg1: th.ChipBg, DownBg2: th.ChipBg,
		TextColor: th.TextMuted, Radius: 6, FontSize: 13, FontID: core.FontBold,
		Disabled: true,
	}
}

// RadioGroup Widget (Vertical / Horizontal, core.Spring-Animated Dot, Disabled Items)

type RadioGroup struct {
	Options     []string
	Selected    int
	DisabledIdx []bool
	Horizontal  bool
	hoveredIdx  int
	dotAnim     []core.Spring
}

func NewRadioGroup(options []string, selected int) *RadioGroup {
	rg := &RadioGroup{
		Options:    options,
		Selected:   selected,
		hoveredIdx: -1,
		dotAnim:    make([]core.Spring, len(options)),
	}
	for i := range options {
		initV := float32(0)
		if i == selected {
			initV = 1
		}
		rg.dotAnim[i] = core.NewSpring(initV, 420, 26)
	}
	return rg
}

func (rg *RadioGroup) isDisabled(i int) bool {
	return i >= 0 && i < len(rg.DisabledIdx) && rg.DisabledIdx[i]
}

func (rg *RadioGroup) itemRect(r core.Rect, i int) core.Rect {
	n := len(rg.Options)
	if n == 0 {
		return core.Rect{}
	}
	if rg.Horizontal {
		w := r.W / float32(n)
		return core.Rect{X: r.X + float32(i)*w, Y: r.Y, W: w, H: r.H}
	}
	rowH := r.H / float32(n)
	if rowH < 24 {
		rowH = 24
	}
	return core.Rect{X: r.X, Y: r.Y + float32(i)*rowH, W: r.W, H: rowH}
}

func (rg *RadioGroup) ensureDotAnim() {
	n := len(rg.Options)
	if len(rg.dotAnim) >= n {
		return
	}
	for i := len(rg.dotAnim); i < n; i++ {
		initV := float32(0)
		if i == rg.Selected {
			initV = 1
		}
		rg.dotAnim = append(rg.dotAnim, core.NewSpring(initV, 420, 26))
	}
}

func (rg *RadioGroup) StepAnim(dt float32) bool {
	return rg.StepAnimMode(dt, false)
}

func (rg *RadioGroup) StepAnimMode(dt float32, reducedMotion bool) bool {
	if rg == nil {
		return false
	}
	rg.ensureDotAnim()
	active := false
	for i := range rg.dotAnim {
		target := float32(0)
		if i == rg.Selected {
			target = 1
		}
		if reducedMotion {
			rg.dotAnim[i].Snap(target)
			continue
		}
		rg.dotAnim[i].Target = target
		if rg.dotAnim[i].Step(dt) {
			active = true
		}
	}
	return active
}

func (rg *RadioGroup) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	if rg == nil || in == nil {
		return false, false
	}
	n := len(rg.Options)
	newHov := -1
	mx, my := float32(in.MouseX), float32(in.MouseY)
	for i := range n {
		ir := rg.itemRect(r, i)
		if !rg.isDisabled(i) && ir.Contains(mx, my) {
			newHov = i
			break
		}
	}
	if newHov != rg.hoveredIdx {
		rg.hoveredIdx = newHov
		redraw = true
	}
	if newHov >= 0 && in.Clicked && newHov != rg.Selected {
		rg.Selected = newHov
		changed = true
		redraw = true
	}
	return changed, redraw
}

func (rg *RadioGroup) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if rg == nil || u == nil {
		return
	}
	rg.ensureDotAnim()
	th = core.ResolveTheme(th)
	textH := render.LineHeight(core.FontSans, 13, u.Scale)
	const circleSz = float32(18)

	for i := range rg.Options {
		ir := rg.itemRect(r, i)
		dis := rg.isDisabled(i)
		sel := i == rg.Selected
		hov := i == rg.hoveredIdx && !dis

		cx := ir.X
		cy := ir.Y + (ir.H-circleSz)*0.5

		bg := th.InputBg
		bdr := th.Border
		if dis {
			bg = th.ChipBg
			bdr = th.BorderSub
		} else if sel {
			bdr = accent
			if hov {
				bdr = lightenColor(accent, 1.2)
			}
		} else if hov {
			bdr = accent
		}

		u.Rect(cx, cy, circleSz, circleSz, bg, 0, bdr, circleSz*0.5, 1.75)

		// core.Spring-animated inner radio dot
		t := float32(0)
		if i < len(rg.dotAnim) {
			t = rg.dotAnim[i].Pos
		} else if sel {
			t = 1
		}
		if t > 0.04 {
			if t > 1.08 {
				t = 1.08
			}
			dotSz := float32(8.5) * t
			dotCol := accent
			if dis {
				dotCol = th.TextMuted
			}
			u.Rect(cx+(circleSz-dotSz)*0.5, cy+(circleSz-dotSz)*0.5, dotSz, dotSz, dotCol, 0, 0, dotSz*0.5, 0)
		}

		lblCol := th.TextSecondary
		if dis {
			lblCol = th.TextMuted
		} else if hov || sel {
			lblCol = th.TextPrimary
		}
		u.Text(cx+circleSz+9, ir.Y+(ir.H-textH)*0.5, core.FontSans, 13, lblCol, rg.Options[i])
	}
}

// SegmentedControl (Button Group with core.Spring-Animated Active Pill)

type SegmentedControl struct {
	Options  []string
	Selected int
	Disabled bool
	hoverIdx int
	pillX    core.Spring
	pillW    core.Spring
	inited   bool
}

func NewSegmentedControl(options []string, selected int) *SegmentedControl {
	return &SegmentedControl{
		Options:  options,
		Selected: selected,
		hoverIdx: -1,
		pillX:    core.NewSpring(0, 360, 28),
		pillW:    core.NewSpring(80, 360, 28),
	}
}

func (sc *SegmentedControl) segRect(r core.Rect, i int) core.Rect {
	n := len(sc.Options)
	if n == 0 {
		return core.Rect{}
	}
	pad := float32(3)
	innerW := r.W - pad*2
	segW := innerW / float32(n)
	return core.Rect{X: r.X + pad + float32(i)*segW, Y: r.Y + pad, W: segW, H: r.H - pad*2}
}

func (sc *SegmentedControl) StepAnim(r core.Rect, dt float32) bool {
	return sc.StepAnimMode(r, dt, false)
}

func (sc *SegmentedControl) StepAnimMode(r core.Rect, dt float32, reducedMotion bool) bool {
	if sc == nil || sc.Selected < 0 || sc.Selected >= len(sc.Options) {
		return false
	}
	tr := sc.segRect(r, sc.Selected)
	if !sc.inited || reducedMotion {
		sc.pillX.Snap(tr.X)
		sc.pillW.Snap(tr.W)
		sc.inited = true
		return false
	}
	sc.pillX.Target = tr.X
	sc.pillW.Target = tr.W
	a1 := sc.pillX.Step(dt)
	a2 := sc.pillW.Step(dt)
	return a1 || a2
}

func (sc *SegmentedControl) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	if sc == nil || in == nil {
		return false, false
	}
	if sc.Disabled {
		sc.hoverIdx = -1
		return false, false
	}
	newHov := -1
	mx, my := float32(in.MouseX), float32(in.MouseY)
	for i := range sc.Options {
		sr := sc.segRect(r, i)
		if sr.Contains(mx, my) {
			newHov = i
			break
		}
	}
	if newHov != sc.hoverIdx {
		sc.hoverIdx = newHov
		redraw = true
	}
	if newHov >= 0 && in.Clicked && newHov != sc.Selected {
		sc.Selected = newHov
		changed = true
		redraw = true
	}
	return changed, redraw
}

func (sc *SegmentedControl) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if sc == nil || u == nil {
		return
	}
	th = core.ResolveTheme(th)
	u.Rect(r.X, r.Y, r.W, r.H, th.TabBarBg, th.TabBarBg, th.TabBarBdr, 9, 1.0)
	n := len(sc.Options)
	if n == 0 {
		return
	}
	if !sc.inited && sc.Selected >= 0 && sc.Selected < n {
		sr := sc.segRect(r, sc.Selected)
		sc.pillX.Snap(sr.X)
		sc.pillW.Snap(sr.W)
		sc.inited = true
	}

	// Hover highlight on inactive segments
	for i := range n {
		sr := sc.segRect(r, i)
		if i == sc.hoverIdx && i != sc.Selected && !sc.Disabled {
			u.Rect(sr.X, sr.Y, sr.W, sr.H, th.TabHoverBg, 0, 0, 7, 0)
		}
	}

	// Sliding active pill
	pillBg1 := accent
	pillBg2 := darkenColor(accent, 0.84)
	if sc.Disabled {
		pillBg1 = th.ChipBg
		pillBg2 = th.ChipBg
	}
	u.Rect(sc.pillX.Pos, r.Y+3, sc.pillW.Pos, r.H-6, pillBg1, pillBg2, 0, 7, 0)

	// Labels
	for i := range n {
		sr := sc.segRect(r, i)
		fg := th.TextSecondary
		fid := core.FontSans
		if sc.Disabled {
			fg = th.TextMuted
		} else if i == sc.Selected {
			fg = th.AccentText
			fid = core.FontBold
		} else if i == sc.hoverIdx {
			fg = th.TextPrimary
		}
		u.TextCentered(sr.X, sr.Y, sr.W, sr.H, fid, 12, fg, sc.Options[i])
	}
}

// Stepper / Numeric SpinBox (- Value +)

type Stepper struct {
	Label    string
	Value    int
	Min      int
	Max      int
	Step     int
	Unit     string
	Disabled bool
	hovMinus bool
	hovPlus  bool
}

func (sp *Stepper) clamp() {
	if sp.Step <= 0 {
		sp.Step = 1
	}
	if sp.Value < sp.Min {
		sp.Value = sp.Min
	}
	if sp.Value > sp.Max {
		sp.Value = sp.Max
	}
}

func (sp *Stepper) controlRects(r core.Rect) (minusR, valR, plusR core.Rect) {
	ctrlW := float32(118)
	if ctrlW > r.W*0.55 {
		ctrlW = r.W * 0.55
	}
	btnW := float32(30)
	cx := r.X + r.W - ctrlW
	cy := r.Y + (r.H-28)*0.5
	minusR = core.Rect{X: cx, Y: cy, W: btnW, H: 28}
	plusR = core.Rect{X: cx + ctrlW - btnW, Y: cy, W: btnW, H: 28}
	valR = core.Rect{X: cx + btnW, Y: cy, W: ctrlW - btnW*2, H: 28}
	return
}

func (sp *Stepper) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	if sp == nil || in == nil {
		return false, false
	}
	sp.clamp()
	if sp.Disabled {
		sp.hovMinus, sp.hovPlus = false, false
		return false, false
	}
	minusR, _, plusR := sp.controlRects(r)
	hm := minusR.Contains(float32(in.MouseX), float32(in.MouseY)) && sp.Value > sp.Min
	hp := plusR.Contains(float32(in.MouseX), float32(in.MouseY)) && sp.Value < sp.Max
	if hm != sp.hovMinus || hp != sp.hovPlus {
		sp.hovMinus, sp.hovPlus = hm, hp
		redraw = true
	}
	if hm && in.Clicked {
		sp.Value -= sp.Step
		sp.clamp()
		return true, true
	}
	if hp && in.Clicked {
		sp.Value += sp.Step
		sp.clamp()
		return true, true
	}
	if r.Contains(float32(in.MouseX), float32(in.MouseY)) && in.ScrollY != 0 {
		old := sp.Value
		if in.ScrollY < 0 {
			sp.Value += sp.Step
		} else {
			sp.Value -= sp.Step
		}
		sp.clamp()
		if sp.Value != old {
			return true, true
		}
	}
	return false, redraw
}

func (sp *Stepper) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if sp == nil || u == nil {
		return
	}
	sp.clamp()
	th = core.ResolveTheme(th)
	textH := render.LineHeight(core.FontSans, 13, u.Scale)
	lblCol := th.TextSecondary
	if sp.Disabled {
		lblCol = th.TextMuted
	}
	u.Text(r.X, r.Y+(r.H-textH)*0.5, core.FontSans, 13, lblCol, sp.Label)

	minusR, valR, plusR := sp.controlRects(r)
	boxR := core.Rect{X: minusR.X, Y: minusR.Y, W: plusR.X + plusR.W - minusR.X, H: minusR.H}
	u.Rect(boxR.X, boxR.Y, boxR.W, boxR.H, th.InputBg, 0, th.InputBorder, 8, 1.0)

	// Minus button
	mBg := th.SecBg1
	mFg := th.SecText
	if sp.Disabled || sp.Value <= sp.Min {
		mBg = th.ChipBg
		mFg = th.TextMuted
	} else if sp.hovMinus {
		mBg = th.SecHover1
		mFg = accent
	}
	u.Rect(minusR.X+1, minusR.Y+1, minusR.W-2, minusR.H-2, mBg, 0, 0, 7, 0)
	render.DrawIcon(u, "minus", minusR.X+(minusR.W-14)*0.5, minusR.Y+(minusR.H-14)*0.5, 14, mFg)

	// Plus button
	pBg := th.SecBg1
	pFg := th.SecText
	if sp.Disabled || sp.Value >= sp.Max {
		pBg = th.ChipBg
		pFg = th.TextMuted
	} else if sp.hovPlus {
		pBg = th.SecHover1
		pFg = accent
	}
	u.Rect(plusR.X+1, plusR.Y+1, plusR.W-2, plusR.H-2, pBg, 0, 0, 7, 0)
	render.DrawIcon(u, "plus", plusR.X+(plusR.W-14)*0.5, plusR.Y+(plusR.H-14)*0.5, 14, pFg)

	// Center value
	var buf [64]byte
	valBytes := strconv.AppendInt(buf[:0], int64(sp.Value), 10)
	valBytes = append(valBytes, sp.Unit...)
	vCol := th.TextPrimary
	if sp.Disabled {
		vCol = th.TextMuted
	}
	u.TextCenteredBytes(valR.X, valR.Y, valR.W, valR.H, core.FontMono, 13, vCol, valBytes)
}

// ProgressBar Widget (Determinate core.Spring Fill & Indeterminate Shimmer)

type ProgressBar struct {
	Label         string
	Value         float32 // 0.0 .. 1.0
	Indeterminate bool
	I18n          *i18n.Bundle
	anim          core.Spring
	inited        bool
	phase         float32
}

func NewProgressBar(label string, val float32, indeterminate bool) *ProgressBar {
	return &ProgressBar{
		Label:         label,
		Value:         val,
		Indeterminate: indeterminate,
		anim:          core.NewSpring(val, 220, 24),
		inited:        true,
	}
}

func (pb *ProgressBar) StepAnim(dt float32) bool {
	if pb.Indeterminate {
		pb.phase += dt * 1.15
		if pb.phase > 1.0 {
			pb.phase -= 1.0
		}
		return true
	}
	v := pb.Value
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	if !pb.inited {
		pb.anim = core.NewSpring(v, 220, 24)
		pb.inited = true
		return false
	}
	pb.anim.Target = v
	return pb.anim.Step(dt)
}

func (pb *ProgressBar) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if pb == nil || u == nil {
		return
	}
	th = core.ResolveTheme(th)
	u.Text(r.X, r.Y, core.FontSans, 12, th.TextSecondary, pb.Label)
	if !pb.Indeterminate {
		pct := max(int(math.Round(float64(pb.Value*100))), 0)
		if pct > 100 {
			pct = 100
		}
		var buf [16]byte
		ps := strconv.AppendInt(buf[:0], int64(pct), 10)
		ps = append(ps, '%')
		pw, _ := render.MeasureTextBytes(ps, core.FontMono, 12, u.Scale)
		u.TextBytes(r.X+r.W-pw, r.Y, core.FontMono, 12, accent, ps)
	} else {
		ps := i18n.Resolve(pb.I18n).T("progress.loading")
		pw, _ := render.MeasureText(ps, core.FontMono, 11, u.Scale)
		u.Text(r.X+r.W-pw, r.Y+1, core.FontMono, 11, th.TextMuted, ps)
	}

	trackY := r.Y + 20
	trackH := float32(8)
	u.Rect(r.X, trackY, r.W, trackH, th.TrackBg, 0, th.TrackBorder, 4, 1.0)

	u.PushClip(r.X, trackY, r.W, trackH)
	if pb.Indeterminate {
		barW := r.W * 0.34
		bx := r.X - barW + pb.phase*(r.W+barW)
		u.Rect(bx, trackY, barW, trackH, accent, lightenColor(accent, 1.2), 0, 4, 0)
	} else {
		v := pb.anim.Pos
		if !pb.inited {
			v = pb.Value
		}
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		fw := r.W * v
		if fw > 2 {
			u.Rect(r.X, trackY, fw, trackH, accent, darkenColor(accent, 0.85), 0, 4, 0)
		}
	}
	u.PopClip()
}

// Closable Tag Chips & Status Badges

type TagChip struct {
	Label string
	Color uint32
}

type TagChipList struct {
	Items    []TagChip
	hoverIdx int
	closeHov int
}

func (tl *TagChipList) iterChips(r core.Rect, scale float32, fn func(i int, cr, xr core.Rect) bool) {
	x := r.X
	y := r.Y
	const chipH = float32(26)
	const gap = float32(7)
	for i, it := range tl.Items {
		tw, _ := render.MeasureText(it.Label, core.FontSans, 12, scale)
		cw := tw + 42
		if x+cw > r.X+r.W && x > r.X {
			x = r.X
			y += chipH + 6
		}
		cr := core.Rect{X: x, Y: y, W: cw, H: chipH}
		xr := core.Rect{X: x + cw - 22, Y: y + 3, W: 20, H: 20}
		if !fn(i, cr, xr) {
			return
		}
		x += cw + gap
	}
}

func (tl *TagChipList) Update(r core.Rect, in *core.InputSnapshot) (removedLabel string, redraw bool) {
	if tl == nil || in == nil {
		return "", false
	}
	newHov, newClose := -1, -1
	mx, my := float32(in.MouseX), float32(in.MouseY)
	tl.iterChips(r, in.EffectiveScale(), func(i int, cr, xr core.Rect) bool {
		if cr.Contains(mx, my) {
			newHov = i
			if xr.Contains(mx, my) {
				newClose = i
			}
			return false
		}
		return true
	})
	if newHov != tl.hoverIdx || newClose != tl.closeHov {
		tl.hoverIdx = newHov
		tl.closeHov = newClose
		redraw = true
	}
	if newClose >= 0 && in.Clicked {
		removedLabel = tl.Items[newClose].Label
		tl.Items = append(tl.Items[:newClose], tl.Items[newClose+1:]...)
		tl.hoverIdx, tl.closeHov = -1, -1
		return removedLabel, true
	}
	return "", redraw
}

func (tl *TagChipList) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect) {
	if tl == nil || u == nil {
		return
	}
	th = core.ResolveTheme(th)
	textH := render.LineHeight(core.FontSans, 12, u.Scale)
	tl.iterChips(r, u.Scale, func(i int, cr, xr core.Rect) bool {
		it := tl.Items[i]
		bdr := it.Color
		bg := th.ChipBg
		if i == tl.hoverIdx {
			bg = th.TabHoverBg
		}
		u.Rect(cr.X, cr.Y, cr.W, cr.H, bg, 0, bdr, 13, 1.0)
		// Status dot
		u.Rect(cr.X+8, cr.Y+(cr.H-6)*0.5, 6, 6, it.Color, 0, 0, 3, 0)
		u.Text(cr.X+18, cr.Y+(cr.H-textH)*0.5, core.FontSans, 12, th.TextPrimary, it.Label)
		// Close X icon
		xCol := th.TextMuted
		if i == tl.closeHov {
			xCol = th.Danger
		}
		render.DrawIcon(u, "x", xr.X+4, xr.Y+4, 12, xCol)
		return true
	})
}
