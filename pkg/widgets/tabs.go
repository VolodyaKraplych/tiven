package widgets

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Tabs Widget (with core.Spring-Animated Sliding Active Pill)

type Tabs struct {
	Labels   []string
	Active   int
	hoverIdx int
	indX     core.Spring
	indW     core.Spring
	inited   bool
	rectsBuf []core.Rect
}

func NewTabs(labels ...string) *Tabs {
	return &Tabs{
		Labels:   labels,
		Active:   0,
		hoverIdx: -1,
		indX:     core.NewSpring(0, 320, 28),
		indW:     core.NewSpring(120, 320, 28),
	}
}

func (tb *Tabs) tabRects(r core.Rect, scale float32) []core.Rect {
	if len(tb.Labels) == 0 {
		return nil
	}
	if cap(tb.rectsBuf) < len(tb.Labels) {
		tb.rectsBuf = make([]core.Rect, len(tb.Labels))
	}
	out := tb.rectsBuf[:len(tb.Labels)]
	pad := float32(4)
	gap := float32(6)
	if r.W < 640 && len(tb.Labels) > 5 {
		cols := (len(tb.Labels) + 1) / 2
		gap = 4
		cellW := (r.W - pad*2 - gap*float32(cols-1)) / float32(cols)
		cellH := (r.H - pad*2 - gap) / 2
		for i := range tb.Labels {
			row := i / cols
			col := i % cols
			out[i] = core.Rect{
				X: r.X + pad + float32(col)*(cellW+gap),
				Y: r.Y + pad + float32(row)*(cellH+gap),
				W: cellW,
				H: cellH,
			}
		}
		return out
	}
	x := r.X + pad
	for i, lbl := range tb.Labels {
		tw, _ := render.MeasureText(lbl, core.FontBold, 13, scale)
		maxPerTab := (r.W - pad*2 - gap*float32(len(tb.Labels)-1)) / float32(len(tb.Labels))
		w := tw + 26
		if w < 92 {
			w = 92
		}
		if maxPerTab > 56 && w > maxPerTab {
			w = maxPerTab
		}
		out[i] = core.Rect{X: x, Y: r.Y + pad, W: w, H: r.H - pad*2}
		x += w + gap
	}
	return out
}

func (tb *Tabs) StepAnim(r core.Rect, scale, dt float32) bool {
	rects := tb.tabRects(r, scale)
	if tb.Active < 0 || tb.Active >= len(rects) {
		return false
	}
	tr := rects[tb.Active]
	if !tb.inited {
		tb.indX.Snap(tr.X)
		tb.indW.Snap(tr.W)
		tb.inited = true
		return false
	}
	tb.indX.Target = tr.X
	tb.indW.Target = tr.W
	a := tb.indX.Step(dt)
	b := tb.indW.Step(dt)
	return a || b
}

func (tb *Tabs) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	rects := tb.tabRects(r, in.EffectiveScale())
	newHover := -1
	for i, tr := range rects {
		if tr.Contains(float32(in.MouseX), float32(in.MouseY)) {
			newHover = i
			if in.Clicked && tb.Active != i {
				tb.Active = i
				tb.indX.Target = tr.X
				tb.indW.Target = tr.W
				changed = true
				redraw = true
			}
			break
		}
	}
	if newHover != tb.hoverIdx {
		tb.hoverIdx = newHover
		redraw = true
	}
	return changed, redraw
}

func (tb *Tabs) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	th = core.ResolveTheme(th)
	u.Rect(r.X, r.Y, r.W, r.H, th.TabBarBg, th.TabBarBg, th.TabBarBdr, 12, 1.0)
	rects := tb.tabRects(r, u.Scale)
	if len(rects) == 0 {
		return
	}
	if !tb.inited && tb.Active >= 0 && tb.Active < len(rects) {
		tb.indX.Snap(rects[tb.Active].X)
		tb.indW.Snap(rects[tb.Active].W)
		tb.inited = true
	}

	// Hover background for inactive tabs
	for i, tr := range rects {
		if i != tb.Active && i == tb.hoverIdx {
			u.Rect(tr.X, tr.Y, tr.W, tr.H, th.TabHoverBg, 0, th.Border, 8, 1.0)
		}
	}

	compact := r.W < 640 && len(tb.Labels) > 5
	if compact && tb.Active >= 0 && tb.Active < len(rects) {
		tr := rects[tb.Active]
		u.Rect(tr.X, tr.Y, tr.W, tr.H, th.RowSel1, th.RowSel2, accent, 7, 1.25)
		if tr.W > 24 {
			u.Rect(tr.X+10, tr.Y+tr.H-2.5, tr.W-20, 2, accent, 0, 0, 1, 0)
		}
	} else {
		pillY := r.Y + 4
		pillH := r.H - 8
		u.Rect(tb.indX.Pos, pillY, tb.indW.Pos, pillH, th.RowSel1, th.RowSel2, accent, 8, 1.25)
		if tb.indW.Pos > 30 {
			u.Rect(tb.indX.Pos+14, pillY+pillH-3, tb.indW.Pos-28, 2.5, accent, 0, 0, 1.25, 0)
		}
	}

	fontSz := 13
	if compact {
		fontSz = 10
	}
	for i, tr := range rects {
		if i == tb.Active {
			u.TextCentered(tr.X, tr.Y-1, tr.W, tr.H, core.FontBold, fontSz, th.TextPrimary, tb.Labels[i])
		} else {
			col := th.TextMuted
			if i == tb.hoverIdx {
				col = th.TextPrimary
			}
			u.TextCentered(tr.X, tr.Y, tr.W, tr.H, core.FontSans, fontSz, col, tb.Labels[i])
		}
	}
}
