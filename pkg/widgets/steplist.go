package widgets

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// StepState represents the visual status of one item in a StepList.
type StepState uint8

const (
	StepPending StepState = iota
	StepActive
	StepDone
	StepError
)

// StepItem defines one wizard step entry.
type StepItem struct {
	Label string
	State StepState
}

const stepListSlideDuration float32 = 0.130

// StepList renders a vertical step indicator for multi-step flows.
type StepList struct {
	Items            []StepItem
	RowHeight        float32
	Clickable        bool
	AllowJumpForward bool
	hoverIdx         int
	activeY          core.AnimFloat
	activeIdx        int
	hasActive        bool
	sb               core.StrBuf
}

// NewStepList creates a vertical StepList initialized with the first step active.
func NewStepList(labels ...string) *StepList {
	items := make([]StepItem, len(labels))
	for i, lbl := range labels {
		st := StepPending
		if i == 0 {
			st = StepActive
		}
		items[i] = StepItem{Label: lbl, State: st}
	}
	return &StepList{
		Items:     items,
		RowHeight: 32,
		hoverIdx:  -1,
	}
}

func (sl *StepList) findActiveIdx() int {
	if sl == nil {
		return -1
	}
	for i := range sl.Items {
		if sl.Items[i].State == StepActive {
			return i
		}
	}
	return -1
}

// SetActive marks steps before idx as done, idx as active, and steps after idx as pending.
func (sl *StepList) SetActive(idx int) {
	if sl == nil {
		return
	}
	for i := range sl.Items {
		switch {
		case i < idx:
			sl.Items[i].State = StepDone
		case i == idx:
			sl.Items[i].State = StepActive
		default:
			sl.Items[i].State = StepPending
		}
	}
	if idx >= 0 && idx < len(sl.Items) {
		targetY := float32(idx) * sl.rowH()
		if !sl.hasActive {
			sl.activeY.Snap(targetY)
			sl.hasActive = true
		} else if idx != sl.activeIdx {
			sl.activeY.AnimateTo(targetY, stepListSlideDuration, core.EaseOutCubicKind)
		}
		sl.activeIdx = idx
	}
}

// StepAnim advances the sliding active-step indicator (130 ms EaseOutCubic).
// Returns true while the transition is still running.
func (sl *StepList) StepAnim(dt float32, reducedMotion bool) bool {
	idx := sl.findActiveIdx()
	if idx < 0 {
		return false
	}
	targetY := float32(idx) * sl.rowH()
	if !sl.hasActive {
		sl.activeY.Snap(targetY)
		sl.hasActive = true
		sl.activeIdx = idx
		return false
	}
	if idx != sl.activeIdx {
		sl.activeY.AnimateTo(targetY, stepListSlideDuration, core.EaseOutCubicKind)
		sl.activeIdx = idx
	}
	_, active := sl.activeY.Step(dt, reducedMotion)
	return active
}

// Update handles hover and click selection on the step list.
// Returns clicked step index or -1 when no step was activated.
func (sl *StepList) Update(r core.Rect, in *core.InputSnapshot) (clickedIdx int, redraw bool) {
	clickedIdx = -1
	if sl == nil || !sl.Clickable || in == nil {
		return -1, false
	}
	mx, my := float32(in.MouseX), float32(in.MouseY)
	newHov := -1
	if r.Contains(mx, my) {
		rowH := sl.rowH()
		idx := int((my - r.Y) / rowH)
		if idx >= 0 && idx < len(sl.Items) {
			st := sl.Items[idx].State
			if sl.AllowJumpForward || st == StepDone || st == StepActive {
				newHov = idx
			}
		}
	}
	if newHov != sl.hoverIdx {
		sl.hoverIdx = newHov
		redraw = true
	}
	if newHov >= 0 && in.Clicked {
		return newHov, true
	}
	return -1, redraw
}

func (sl *StepList) rowH() float32 {
	if sl.RowHeight < 24 {
		return 32
	}
	return sl.RowHeight
}

// Draw renders step badges, connecting lines, and labels.
func (sl *StepList) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if sl == nil || u == nil || len(sl.Items) == 0 {
		return
	}
	th = core.ResolveTheme(th)
	if accent == 0 {
		accent = th.AccentFill
	}
	rowH := sl.rowH()
	const badgeSz = float32(20)
	badgeX := r.X + 8
	_, textH := render.MeasureText("Ag", core.FontSans, 12, u.Scale)

	activeIdx := sl.findActiveIdx()
	if activeIdx >= 0 {
		slideY := r.Y + float32(activeIdx)*rowH
		if sl.hasActive {
			slideY = r.Y + sl.activeY.Value()
		}
		u.Rect(r.X+2, slideY+2, r.W-4, rowH-4, th.SurfaceSub, th.SurfaceSub, th.Border, 6, 1)
		u.Rect(r.X+2, slideY+6, 3, rowH-12, accent, accent, 0, 1.5, 0)
	}

	for i := range sl.Items {
		it := sl.Items[i]
		ry := r.Y + float32(i)*rowH
		by := ry + (rowH-badgeSz)*0.5

		if i < len(sl.Items)-1 {
			cx := badgeX + badgeSz*0.5 - 0.5
			lineCol := th.Border
			if it.State == StepDone {
				lineCol = th.Success
			}
			u.Rect(cx, by+badgeSz+1, 1, rowH-badgeSz-2, lineCol, lineCol, 0, 0, 0)
		}

		if it.State != StepActive && sl.Clickable && i == sl.hoverIdx {
			u.Rect(r.X+2, ry+2, r.W-4, rowH-4, th.RowHover1, th.RowHover1, 0, 6, 0)
		}

		bg := th.SurfaceSub
		bdr := th.Border
		fg := th.TextMuted
		lblCol := th.TextMuted
		fontID := core.FontSans

		switch it.State {
		case StepDone:
			bg = th.Success
			bdr = th.Success
			fg = th.OnStatus
			lblCol = th.TextSecondary
		case StepActive:
			bg = accent
			bdr = accent
			fg = th.AccentText
			lblCol = th.TextPrimary
			fontID = core.FontBold
		case StepError:
			bg = th.Danger
			bdr = th.Danger
			fg = th.OnDanger
			lblCol = th.Danger
		}

		u.Rect(badgeX, by, badgeSz, badgeSz, bg, bg, bdr, badgeSz*0.5, 1)
		switch it.State {
		case StepDone:
			render.DrawIcon(u, "check", badgeX+4, by+4, 12, fg)
		case StepError:
			u.TextCentered(badgeX, by, badgeSz, badgeSz, core.FontBold, 11, fg, "!")
		default:
			numStr := sl.sb.Reset().Int(i + 1).StringUnsafe()
			u.TextCentered(badgeX, by, badgeSz, badgeSz, core.FontBold, 10, fg, numStr)
		}

		maxW := r.W - (badgeSz + 26)
		lbl := truncateText(it.Label, fontID, 12, maxW, u.Scale)
		u.Text(badgeX+badgeSz+10, ry+(rowH-textH)*0.5, fontID, 12, lblCol, lbl)
	}
}
