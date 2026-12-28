package widgets

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// DrawInspectorOverlay renders a DevTools-style bounding-box overlay over the main window
// with 0 heap allocations per frame (uses core.StrBuf).
func DrawInspectorOverlay(u *render.UIBuilder, th *core.ThemePalette, insp *core.LayoutInspector, fw, fh float32, in *core.InputSnapshot, sb *core.StrBuf) {
	if insp == nil || !insp.Enabled || len(insp.Nodes) == 0 {
		return
	}
	th = core.ResolveTheme(th)

	// Subtle wireframe for all captured Flexbox nodes
	for i := range insp.Nodes {
		nd := &insp.Nodes[i]
		r := nd.Rect
		bCol := th.InspectorBounds
		if nd.ChildCnt > 0 {
			bCol = th.InspectorFlex
		}
		u.Rect(r.X, r.Y, r.W, r.H, th.Transparent, th.Transparent, bCol, 2, 1.0)
	}

	// Highlight active (selected or hovered) node with content and padding guides
	activeIdx := insp.HoveredIdx
	if activeIdx < 0 {
		activeIdx = insp.SelectedIdx
	}
	if activeIdx < 0 || activeIdx >= len(insp.Nodes) {
		return
	}
	nd := &insp.Nodes[activeIdx]
	r := nd.Rect

	// Padding overlay
	p := nd.Padding
	if p.Top > 0 {
		u.Rect(r.X, r.Y, r.W, p.Top, th.InspectorPadding, th.InspectorPadding, 0, 0, 0)
	}
	if p.Bottom > 0 {
		u.Rect(r.X, r.Y+r.H-p.Bottom, r.W, p.Bottom, th.InspectorPadding, th.InspectorPadding, 0, 0, 0)
	}
	if p.Left > 0 {
		u.Rect(r.X, r.Y+p.Top, p.Left, r.H-p.Top-p.Bottom, th.InspectorPadding, th.InspectorPadding, 0, 0, 0)
	}
	if p.Right > 0 {
		u.Rect(r.X+r.W-p.Right, r.Y+p.Top, p.Right, r.H-p.Top-p.Bottom, th.InspectorPadding, th.InspectorPadding, 0, 0, 0)
	}

	// Content box highlight
	cx := r.X + p.Left
	cy := r.Y + p.Top
	cw := r.W - p.Left - p.Right
	ch := r.H - p.Top - p.Bottom
	if cw > 0 && ch > 0 {
		u.Rect(cx, cy, cw, ch, th.InspectorHighlightBg, th.InspectorHighlightBg, th.Accent, 3, 1.75)
	} else {
		u.Rect(r.X, r.Y, r.W, r.H, th.InspectorHighlightBg, th.InspectorHighlightBg, th.Accent, 3, 1.75)
	}

	// Crosshair guide lines to window edges
	guide := core.WithAlpha(th.Accent, 85)
	u.Line(0, r.Y, fw, r.Y, 1.0, guide)
	u.Line(r.X, 0, r.X, fh, 1.0, guide)

	// Floating DevTools HUD badge
	dirStr := "col"
	if nd.Dir == core.FlexRow {
		dirStr = "row"
	}
	label := sb.Reset().
		Str(nd.ID).Str("  ").
		Int(int(r.W)).Byte('x').Int(int(r.H)).
		Str(" @ (").Int(int(r.X)).Byte(',').Int(int(r.Y)).Str(")  ").
		Str(dirStr).Str(" grow=").Float32(nd.FlexGrow, 1).
		Str(" gap=").Int(int(nd.Gap)).
		StringUnsafe()

	sc := in.EffectiveScale()
	tw, _ := render.MeasureText(label, core.FontMono, 11, sc)
	bw := tw + 18
	bh := float32(24)
	bx := r.X
	by := r.Y - bh - 6
	if by < 6 {
		by = r.Y + r.H + 6
	}
	if by+bh > fh-6 {
		by = 8
	}
	if bx+bw > fw-8 {
		bx = fw - bw - 8
	}
	if bx < 8 {
		bx = 8
	}

	u.Rect(bx, by, bw, bh, th.InspectorBadgeBg, th.InspectorBadgeBg, th.Accent, 6, 1.0)
	u.Text(bx+9, by+5, core.FontMono, 11, th.Accent, label)
}
