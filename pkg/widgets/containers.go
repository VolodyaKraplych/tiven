package widgets

import (
	"fmt"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// SplitView Container (Resizable Horizontal / Vertical Panes)

type SplitView struct {
	Vertical   bool
	Ratio      float32 // 0.15 .. 0.85
	MinA       float32
	MinB       float32
	DividerW   float32
	Hovered    bool
	Dragging   bool
	dragOffset float32
}

func NewSplitView(ratio float32, vertical bool) *SplitView {
	return &SplitView{
		Vertical: vertical,
		Ratio:    ratio,
		MinA:     180,
		MinB:     260,
		DividerW: 8,
	}
}

func (sv *SplitView) Compute(r core.Rect) (paneA, divR, paneB core.Rect) {
	if sv.DividerW < 4 {
		sv.DividerW = 8
	}
	if !sv.Vertical {
		avail := r.W - sv.DividerW
		if avail < 20 {
			avail = 20
		}
		wA := avail * sv.Ratio
		if wA < sv.MinA {
			wA = sv.MinA
		}
		if avail-wA < sv.MinB {
			wA = avail - sv.MinB
		}
		if wA < 60 {
			wA = 60
		}
		paneA = core.Rect{X: r.X, Y: r.Y, W: wA, H: r.H}
		divR = core.Rect{X: r.X + wA, Y: r.Y, W: sv.DividerW, H: r.H}
		paneB = core.Rect{X: r.X + wA + sv.DividerW, Y: r.Y, W: avail - wA, H: r.H}
		return
	}
	avail := r.H - sv.DividerW
	if avail < 20 {
		avail = 20
	}
	hA := avail * sv.Ratio
	if hA < sv.MinA {
		hA = sv.MinA
	}
	if avail-hA < sv.MinB {
		hA = avail - sv.MinB
	}
	paneA = core.Rect{X: r.X, Y: r.Y, W: r.W, H: hA}
	divR = core.Rect{X: r.X, Y: r.Y + hA, W: r.W, H: sv.DividerW}
	paneB = core.Rect{X: r.X, Y: r.Y + hA + sv.DividerW, W: r.W, H: avail - hA}
	return
}

func (sv *SplitView) Update(r core.Rect, in *core.InputSnapshot) (redraw bool) {
	_, divR, _ := sv.Compute(r)
	mx, my := float32(in.MouseX), float32(in.MouseY)
	hov := divR.Contains(mx, my)
	if hov != sv.Hovered {
		sv.Hovered = hov
		redraw = true
	}
	if hov && in.JustPressed() {
		sv.Dragging = true
		if !sv.Vertical {
			sv.dragOffset = mx - (divR.X + divR.W*0.5)
		} else {
			sv.dragOffset = my - (divR.Y + divR.H*0.5)
		}
		return true
	}
	if sv.Dragging {
		if in.MouseDown {
			if !sv.Vertical {
				avail := r.W - sv.DividerW
				if avail > 10 {
					nr := (mx - sv.dragOffset - r.X) / avail
					if nr < 0.15 {
						nr = 0.15
					}
					if nr > 0.85 {
						nr = 0.85
					}
					if nr != sv.Ratio {
						sv.Ratio = nr
						redraw = true
					}
				}
			} else {
				avail := r.H - sv.DividerW
				if avail > 10 {
					nr := (my - sv.dragOffset - r.Y) / avail
					if nr < 0.15 {
						nr = 0.15
					}
					if nr > 0.85 {
						nr = 0.85
					}
					if nr != sv.Ratio {
						sv.Ratio = nr
						redraw = true
					}
				}
			}
		} else {
			sv.Dragging = false
			redraw = true
		}
	}
	return redraw
}

func (sv *SplitView) DrawDivider(u *render.UIBuilder, th *core.ThemePalette, divR core.Rect, accent uint32) {
	th = core.ResolveTheme(th)
	col := th.BorderSub
	if sv.Dragging || sv.Hovered {
		col = accent
	}
	if !sv.Vertical {
		cx := divR.X + divR.W*0.5
		u.Rect(cx-1, divR.Y+12, 2, divR.H-24, col, 0, 0, 1, 0)
		// Center grip pill
		u.Rect(cx-2, divR.Y+divR.H*0.5-18, 4, 36, col, 0, 0, 2, 0)
	} else {
		cy := divR.Y + divR.H*0.5
		u.Rect(divR.X+12, cy-1, divR.W-24, 2, col, 0, 0, 1, 0)
		u.Rect(divR.X+divR.W*0.5-18, cy-2, 36, 4, col, 0, 0, 2, 0)
	}
}

// TreeView Widget (Hierarchical Expandable Tree with Indent Guides & Selection)

type TreeNode struct {
	ID       string
	Label    string
	Meta     string
	Icon     string
	Expanded bool
	Children []*TreeNode
}

type flatTreeItem struct {
	node   *TreeNode
	parent *TreeNode
	depth  int
}

type TreeView struct {
	Roots         []*TreeNode
	SelectedID    string
	hoverIdx      int
	RowHeight     float32
	Scroll        *ScrollView
	Reorderable   bool
	OnReorder     func(fromIdx, toIdx int)
	flat          []flatTreeItem
	dragStartIdx  int
	dragIdx       int
	dropTargetIdx int
	dragStartY    float32
	draggingNode  bool
}

func NewTreeView(roots []*TreeNode) *TreeView {
	tv := &TreeView{
		Roots:         roots,
		SelectedID:    "",
		hoverIdx:      -1,
		RowHeight:     28,
		Scroll:        NewScrollView(),
		dragStartIdx:  -1,
		dragIdx:       -1,
		dropTargetIdx: -1,
	}
	tv.Rebuild()
	return tv
}

func (tv *TreeView) Rebuild() {
	tv.flat = tv.flat[:0]
	var walk func(nodes []*TreeNode, parent *TreeNode, depth int)
	walk = func(nodes []*TreeNode, parent *TreeNode, depth int) {
		for _, n := range nodes {
			tv.flat = append(tv.flat, flatTreeItem{node: n, parent: parent, depth: depth})
			if n.Expanded && len(n.Children) > 0 {
				walk(n.Children, n, depth+1)
			}
		}
	}
	walk(tv.Roots, nil, 0)
}

func (tv *TreeView) ensureScroll() *ScrollView {
	if tv.Scroll == nil {
		tv.Scroll = NewScrollView()
	}
	if tv.RowHeight <= 0 {
		tv.RowHeight = 28
	}
	return tv.Scroll
}

// HoveredIndex returns the currently hovered flat row index, or -1 if none.
func (tv *TreeView) HoveredIndex() int {
	if tv == nil {
		return -1
	}
	return tv.hoverIdx
}

func (tv *TreeView) SelectedNode() *TreeNode {
	for _, it := range tv.flat {
		if it.node.ID == tv.SelectedID {
			return it.node
		}
	}
	return nil
}

func (tv *TreeView) StepAnim(r core.Rect, dt float32) bool {
	if tv == nil {
		return false
	}
	return tv.ensureScroll().StepAnim(r.H, dt)
}

func (tv *TreeView) Update(r core.Rect, in *core.InputSnapshot, speedMul float32) (changed bool, redraw bool) {
	if tv == nil || in == nil {
		return false, false
	}
	tv.ensureScroll()
	tv.Scroll.ContentHeight = float32(len(tv.flat))*tv.RowHeight + 8
	if tv.Scroll.Update(r, in, speedMul) {
		redraw = true
	}
	mx, my := float32(in.MouseX), float32(in.MouseY)
	if tv.Reorderable && in.JustPressed() && r.Contains(mx, my) && mx < r.X+r.W-tv.Scroll.ScrollbarW-4 {
		localY := my - (r.Y + 4) + tv.Scroll.OffsetY
		idx := int(localY / tv.RowHeight)
		if idx >= 0 && idx < len(tv.flat) {
			tv.dragStartIdx = idx
			tv.dragStartY = my
			tv.draggingNode = false
			tv.dropTargetIdx = -1
		}
	}
	if tv.Reorderable && tv.dragStartIdx >= 0 {
		if in.MouseDown {
			if !tv.draggingNode && (my-tv.dragStartY > 6 || tv.dragStartY-my > 6) {
				tv.draggingNode = true
				tv.dragIdx = tv.dragStartIdx
			}
			if tv.draggingNode {
				localY := my - (r.Y + 4) + tv.Scroll.OffsetY
				tgt := int(localY / tv.RowHeight)
				tgt = max(0, min(tgt, len(tv.flat)-1))
				if tgt != tv.dropTargetIdx {
					tv.dropTargetIdx = tgt
					redraw = true
				}
			}
		} else {
			if tv.draggingNode && tv.dragIdx >= 0 && tv.dropTargetIdx >= 0 && tv.dragIdx != tv.dropTargetIdx {
				if tv.reorderFlat(tv.dragIdx, tv.dropTargetIdx) {
					changed = true
					redraw = true
				}
			}
			tv.dragStartIdx = -1
			tv.dragIdx = -1
			tv.dropTargetIdx = -1
			tv.draggingNode = false
			redraw = true
		}
	}

	clipR := tv.Scroll.ClipRect(r)
	newHov := -1
	if in.ScrollY == 0 && !tv.Scroll.IsScrolling() && clipR.Contains(mx, my) {
		localY := my - (r.Y + 4) + tv.Scroll.OffsetY
		idx := int(localY / tv.RowHeight)
		if idx >= 0 && idx < len(tv.flat) {
			newHov = idx
			if in.Clicked && !tv.draggingNode {
				it := tv.flat[idx]
				tv.SelectedID = it.node.ID
				if len(it.node.Children) > 0 {
					it.node.Expanded = !it.node.Expanded
					tv.Rebuild()
				}
				changed = true
				redraw = true
			}
		}
	}
	if newHov != tv.hoverIdx {
		tv.hoverIdx = newHov
		redraw = true
	}
	return changed, redraw
}

func (tv *TreeView) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if tv == nil || u == nil {
		return
	}
	tv.ensureScroll()
	th = core.ResolveTheme(th)
	tv.Scroll.Begin(u, r, false)
	_, textH := render.MeasureText("AgЇ", core.FontSans, 12, u.Scale)
	rowW := r.W - tv.Scroll.ScrollbarW - 8

	for i, it := range tv.flat {
		ry := r.Y + 4 + float32(i)*tv.RowHeight - tv.Scroll.OffsetY
		if ry+tv.RowHeight < r.Y || ry > r.Y+r.H {
			continue
		}
		isSel := it.node.ID == tv.SelectedID
		isHov := i == tv.hoverIdx
		if isSel {
			u.Rect(r.X+4, ry+1, rowW, tv.RowHeight-2, th.RowSel1, 0, accent, 6, 1.0)
		} else if isHov {
			u.Rect(r.X+4, ry+1, rowW, tv.RowHeight-2, th.RowHover1, 0, 0, 6, 0)
		}

		// Indent guide lines
		for d := 0; d < it.depth; d++ {
			gx := r.X + 16 + float32(d)*16
			u.Rect(gx, ry, 1, tv.RowHeight, th.BorderSub, 0, 0, 0, 0)
		}

		ix := r.X + 10 + float32(it.depth)*16
		if len(it.node.Children) > 0 {
			chev := "chevron-right"
			if it.node.Expanded {
				chev = "chevron-down"
			}
			render.DrawIcon(u, chev, ix, ry+(tv.RowHeight-12)*0.5, 12, th.TextMuted)
		}
		icName := it.node.Icon
		if icName == "" {
			if len(it.node.Children) > 0 {
				icName = "folder"
			} else {
				icName = "file"
			}
		}
		icCol := th.TextSecondary
		if isSel || len(it.node.Children) > 0 {
			icCol = accent
		}
		render.DrawIcon(u, icName, ix+15, ry+(tv.RowHeight-13)*0.5, 13, icCol)

		lblCol := th.TextSecondary
		fid := core.FontSans
		if isSel {
			lblCol = th.TextPrimary
			fid = core.FontBold
		}
		maxLblW := rowW - (ix + 34 - r.X) - 4
		u.Text(ix+33, ry+(tv.RowHeight-textH)*0.5, fid, 12, lblCol, truncateText(it.node.Label, fid, 12, maxLblW, u.Scale))
		if tv.draggingNode && tv.dropTargetIdx == i {
			iy := ry
			if tv.dropTargetIdx > tv.dragIdx {
				iy = ry + tv.RowHeight - 1
			}
			u.Rect(r.X+6, iy, rowW-4, 2, accent, accent, 0, 1, 0)
		}
	}

	tv.Scroll.End(u, th, r, accent)
}

func (tv *TreeView) reorderFlat(fromIdx, toIdx int) bool {
	if fromIdx < 0 || toIdx < 0 || fromIdx >= len(tv.flat) || toIdx >= len(tv.flat) || fromIdx == toIdx {
		return false
	}
	src := tv.flat[fromIdx]
	dst := tv.flat[toIdx]
	if src.parent != dst.parent {
		return false
	}
	var list []*TreeNode
	if src.parent == nil {
		list = tv.Roots
	} else {
		list = src.parent.Children
	}
	sPos, dPos := -1, -1
	for i, n := range list {
		if n == src.node {
			sPos = i
		}
		if n == dst.node {
			dPos = i
		}
	}
	if sPos < 0 || dPos < 0 || sPos == dPos {
		return false
	}
	moved := list[sPos]
	if sPos < dPos {
		copy(list[sPos:dPos], list[sPos+1:dPos+1])
	} else {
		copy(list[dPos+1:sPos+1], list[dPos:sPos])
	}
	list[dPos] = moved
	tv.Rebuild()
	if tv.OnReorder != nil {
		tv.OnReorder(fromIdx, toIdx)
	}
	return true
}

// Accordion Widget (core.Spring-Animated Collapsible Sections)

type AccordionSection struct {
	Title    string
	Subtitle string
	Expanded bool
	ContentH float32
	anim     core.Spring
	inited   bool
}

type Accordion struct {
	Sections []*AccordionSection
	hoverIdx int
	HeaderH  float32
	Gap      float32
	hdrBuf   []core.Rect
	bodyBuf  []core.Rect
}

func NewAccordion(secs ...*AccordionSection) *Accordion {
	for _, s := range secs {
		initV := float32(0)
		if s.Expanded {
			initV = 1
		}
		s.anim = core.NewSpring(initV, 320, 28)
		s.inited = true
	}
	return &Accordion{
		Sections: secs,
		hoverIdx: -1,
		HeaderH:  34,
		Gap:      8,
	}
}

func (ac *Accordion) StepAnim(dt float32) bool {
	active := false
	for _, s := range ac.Sections {
		if !s.inited {
			v := float32(0)
			if s.Expanded {
				v = 1
			}
			s.anim = core.NewSpring(v, 320, 28)
			s.inited = true
		}
		if s.Expanded {
			s.anim.Target = 1
		} else {
			s.anim.Target = 0
		}
		if s.anim.Step(dt) {
			active = true
		}
	}
	return active
}

func (ac *Accordion) SectionRects(r core.Rect) (hdrRects, bodyRects []core.Rect) {
	n := len(ac.Sections)
	if cap(ac.hdrBuf) < n {
		ac.hdrBuf = make([]core.Rect, n)
	} else {
		ac.hdrBuf = ac.hdrBuf[:n]
	}
	if cap(ac.bodyBuf) < n {
		ac.bodyBuf = make([]core.Rect, n)
	} else {
		ac.bodyBuf = ac.bodyBuf[:n]
	}
	hdrRects = ac.hdrBuf
	bodyRects = ac.bodyBuf
	y := r.Y
	for i, s := range ac.Sections {
		hdrRects[i] = core.Rect{X: r.X, Y: y, W: r.W, H: ac.HeaderH}
		y += ac.HeaderH
		t := s.anim.Pos
		if !s.inited {
			if s.Expanded {
				t = 1
			} else {
				t = 0
			}
		}
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		bh := s.ContentH * t
		bodyRects[i] = core.Rect{X: r.X, Y: y, W: r.W, H: bh}
		y += bh + ac.Gap
	}
	return
}

func (ac *Accordion) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	hdrs, _ := ac.SectionRects(r)
	mx, my := float32(in.MouseX), float32(in.MouseY)
	newHov := -1
	for i, hr := range hdrs {
		if hr.Contains(mx, my) {
			newHov = i
			break
		}
	}
	if newHov != ac.hoverIdx {
		ac.hoverIdx = newHov
		redraw = true
	}
	if newHov >= 0 && in.Clicked {
		ac.Sections[newHov].Expanded = !ac.Sections[newHov].Expanded
		return true, true
	}
	return false, redraw
}

func (ac *Accordion) DrawShell(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) (bodyRects []core.Rect) {
	th = core.ResolveTheme(th)
	hdrs, bodies := ac.SectionRects(r)
	_, textH := render.MeasureText("AgЇ", core.FontBold, 12, u.Scale)

	for i, s := range ac.Sections {
		hr := hdrs[i]
		br := bodies[i]
		totalH := hr.H + br.H
		bdr := th.Border
		if i == ac.hoverIdx {
			bdr = accent
		}
		u.Rect(hr.X, hr.Y, hr.W, totalH, th.Surface, th.SurfaceBot, bdr, 9, 1.0)
		hdrBg := th.SurfaceHeader
		if i == ac.hoverIdx {
			hdrBg = th.TabHoverBg
		}
		u.Rect(hr.X+1, hr.Y+1, hr.W-2, hr.H-2, hdrBg, hdrBg, 0, 8, 0)

		chev := "chevron-right"
		if s.Expanded {
			chev = "chevron-down"
		}
		render.DrawIcon(u, chev, hr.X+10, hr.Y+(hr.H-13)*0.5, 13, accent)
		u.Text(hr.X+28, hr.Y+(hr.H-textH)*0.5, core.FontBold, 12, th.TextPrimary, s.Title)
		if s.Subtitle != "" {
			sw, _ := render.MeasureText(s.Subtitle, core.FontMono, 10, u.Scale)
			u.Text(hr.X+hr.W-sw-12, hr.Y+(hr.H-12)*0.5, core.FontMono, 10, th.TextMuted, s.Subtitle)
		}
	}
	return bodies
}

func formatNodeSummary(n *TreeNode) string {
	return formatNodeSummaryI18n(n, nil)
}

func formatNodeSummaryI18n(n *TreeNode, b *i18n.Bundle) string {
	if n == nil {
		return i18n.Resolve(b).T("tree.select_prompt")
	}
	return fmt.Sprintf("%s: %s", n.Label, n.Meta)
}

// SelectRelative moves selection up/down by delta in the flattened visible tree.
func (tv *TreeView) SelectRelative(delta int, viewH float32) bool {
	if len(tv.flat) == 0 {
		return false
	}
	cur := -1
	for i, it := range tv.flat {
		if it.node.ID == tv.SelectedID {
			cur = i
			break
		}
	}
	next := cur + delta
	if cur < 0 {
		next = 0
	}
	if next < 0 {
		next = 0
	}
	if next >= len(tv.flat) {
		next = len(tv.flat) - 1
	}
	newID := tv.flat[next].node.ID
	if newID == tv.SelectedID {
		return false
	}
	tv.SelectedID = newID
	sv := tv.ensureScroll()
	rowTop := float32(next) * tv.RowHeight
	rowBot := rowTop + tv.RowHeight
	if viewH > tv.RowHeight {
		if rowTop < sv.TargetY {
			sv.TargetY = rowTop
		} else if rowBot > sv.TargetY+viewH {
			sv.TargetY = rowBot - viewH
		}
		sv.Clamp(viewH)
	}
	return true
}

// ToggleSelected expands or collapses the currently selected node if it has children.
func (tv *TreeView) ToggleSelected() bool {
	n := tv.SelectedNode()
	if n == nil || len(n.Children) == 0 {
		return false
	}
	n.Expanded = !n.Expanded
	tv.Rebuild()
	return true
}

// ExpandSelected sets the expansion state of the currently selected node if it has children.
func (tv *TreeView) ExpandSelected(expand bool) bool {
	n := tv.SelectedNode()
	if n == nil || len(n.Children) == 0 || n.Expanded == expand {
		return false
	}
	n.Expanded = expand
	tv.Rebuild()
	return true
}
