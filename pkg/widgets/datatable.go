package widgets

import (
	"cmp"
	"slices"
	"strings"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Virtualized DataTable Widget (Sorting, Column Resize, Selection, Scroll-Blit)

// TextAlign specifies horizontal alignment inside DataTable columns.
type TextAlign uint8

const (
	AlignLeft TextAlign = iota
	AlignCenter
	AlignRight
)

type TableColumn struct {
	Title     string
	Width     float32
	MinWidth  float32
	Align     TextAlign
	Sortable  bool
	IsBadge   bool
	Monospace bool
}

type TableRow struct {
	ID         int
	Cells      []string
	Numeric    []float64 // optional numeric sort key per column (NaN/0 falls back to text)
	HasNumeric []bool
	BadgeColor uint32
}

type dtColLayout struct {
	x     float32
	w     float32
	align TextAlign
	mono  bool
	badge bool
}

type dtCellCacheEntry struct {
	src    string
	txt    string
	tw     float32
	colW   int
	scaleI int
	fid    core.FontID
	fontSz int
	valid  bool
}

type DataTable struct {
	Columns       []TableColumn
	Rows          []TableRow
	visible       []int // filtered + sorted row indices
	FilterQuery   string
	SortCol       int
	SortAsc       bool
	SelectedID    int
	hoverRow      int
	hoverCol      int
	resizeCol     int // column index whose right border is hovered/dragged (-1 = none)
	draggingCol   int
	dragStartX    float32
	dragStartW    float32
	RowHeight     float32
	HeaderH       float32
	Scroll        *ScrollView
	Reorderable   bool
	OnReorder     func(fromRow, toRow int)
	dragRowStart  int
	dragRowIdx    int
	dropRowTarget int
	dragRowStartY float32
	draggingRow   bool
	cellCache     []dtCellCacheEntry
}

func NewDataTable(cols []TableColumn, rows []TableRow) *DataTable {
	dt := &DataTable{
		Columns:       cols,
		Rows:          rows,
		SortCol:       0,
		SortAsc:       true,
		SelectedID:    1,
		hoverRow:      -1,
		hoverCol:      -1,
		resizeCol:     -1,
		draggingCol:   -1,
		dragRowStart:  -1,
		dragRowIdx:    -1,
		dropRowTarget: -1,
		RowHeight:     34,
		HeaderH:       34,
		Scroll:        NewScrollView(),
	}
	dt.Rebuild()
	return dt
}

func (dt *DataTable) Rebuild() {
	q := strings.ToLower(strings.TrimSpace(dt.FilterQuery))
	dt.visible = dt.visible[:0]
	for i, r := range dt.Rows {
		if q == "" {
			dt.visible = append(dt.visible, i)
			continue
		}
		matched := false
		for _, c := range r.Cells {
			if strings.Contains(strings.ToLower(c), q) {
				matched = true
				break
			}
		}
		if matched {
			dt.visible = append(dt.visible, i)
		}
	}
	if dt.SortCol >= 0 && dt.SortCol < len(dt.Columns) {
		col := dt.SortCol
		asc := dt.SortAsc
		slices.SortStableFunc(dt.visible, func(a, b int) int {
			ra := &dt.Rows[a]
			rb := &dt.Rows[b]
			aNum := col < len(ra.HasNumeric) && col < len(ra.Numeric) && ra.HasNumeric[col]
			bNum := col < len(rb.HasNumeric) && col < len(rb.Numeric) && rb.HasNumeric[col]
			var c int
			switch {
			case aNum && bNum:
				c = cmp.Compare(ra.Numeric[col], rb.Numeric[col])
			case aNum:
				c = -1
			case bNum:
				c = 1
			default:
				va, vb := "", ""
				if col < len(ra.Cells) {
					va = strings.ToLower(ra.Cells[col])
				}
				if col < len(rb.Cells) {
					vb = strings.ToLower(rb.Cells[col])
				}
				c = cmp.Compare(va, vb)
			}
			if !asc {
				return -c
			}
			return c
		})
	}
}

func (dt *DataTable) VisibleCount() int {
	return len(dt.visible)
}

func (dt *DataTable) SelectedRow() *TableRow {
	for i := range dt.Rows {
		if dt.Rows[i].ID == dt.SelectedID {
			return &dt.Rows[i]
		}
	}
	return nil
}

// HoveredRow returns the currently hovered visible row index, or -1 if none.
func (dt *DataTable) HoveredRow() int {
	if dt == nil {
		return -1
	}
	return dt.hoverRow
}

// IsResizingColumn reports whether a column border is hovered or actively dragged.
func (dt *DataTable) IsResizingColumn() bool {
	return dt != nil && (dt.resizeCol >= 0 || dt.draggingCol >= 0)
}

func (dt *DataTable) ensureScroll() *ScrollView {
	if dt.Scroll == nil {
		dt.Scroll = NewScrollView()
	}
	if dt.RowHeight <= 0 {
		dt.RowHeight = 34
	}
	if dt.HeaderH <= 0 {
		dt.HeaderH = 34
	}
	return dt.Scroll
}

func (dt *DataTable) StepAnim(r core.Rect, dtSec float32) bool {
	if dt == nil {
		return false
	}
	dt.ensureScroll()
	bodyH := r.H - dt.HeaderH
	if bodyH < 20 {
		bodyH = 20
	}
	return dt.Scroll.StepAnim(bodyH, dtSec)
}

func (dt *DataTable) Update(r core.Rect, in *core.InputSnapshot, speedMul float32) (changed bool, scrolled bool, redraw bool) {
	if dt == nil || in == nil {
		return false, false, false
	}
	dt.ensureScroll()
	mx, my := float32(in.MouseX), float32(in.MouseY)
	hdrR := core.Rect{X: r.X, Y: r.Y, W: r.W, H: dt.HeaderH}
	bodyR := core.Rect{X: r.X, Y: r.Y + dt.HeaderH, W: r.W, H: r.H - dt.HeaderH}

	// Active column width dragging
	if dt.draggingCol >= 0 {
		if dt.draggingCol >= len(dt.Columns) {
			dt.draggingCol = -1
		} else if in.MouseDown {
			dx := mx - dt.dragStartX
			nw := dt.dragStartW + dx
			minW := dt.Columns[dt.draggingCol].MinWidth
			if minW < 48 {
				minW = 48
			}
			if nw < minW {
				nw = minW
			}
			if nw > 480 {
				nw = 480
			}
			if nw != dt.Columns[dt.draggingCol].Width {
				dt.Columns[dt.draggingCol].Width = nw
				redraw = true
			}
			return false, false, redraw
		} else {
			dt.draggingCol = -1
			redraw = true
		}
	}

	// Header hit-testing: resize handle (6px around divider) vs column sort click
	newResCol := -1
	newHovCol := -1
	if hdrR.Contains(mx, my) {
		cx := r.X
		for i, col := range dt.Columns {
			divX := cx + col.Width
			if mx >= divX-5 && mx <= divX+5 {
				newResCol = i
				break
			}
			if mx >= cx && mx < divX {
				newHovCol = i
			}
			cx = divX
		}
	}
	if newResCol != dt.resizeCol || newHovCol != dt.hoverCol {
		dt.resizeCol = newResCol
		dt.hoverCol = newHovCol
		redraw = true
	}

	if dt.resizeCol >= 0 && in.JustPressed() {
		dt.draggingCol = dt.resizeCol
		dt.dragStartX = mx
		dt.dragStartW = dt.Columns[dt.resizeCol].Width
		return false, false, true
	}

	if dt.hoverCol >= 0 && dt.resizeCol < 0 && in.Clicked && dt.Columns[dt.hoverCol].Sortable {
		if dt.SortCol == dt.hoverCol {
			dt.SortAsc = !dt.SortAsc
		} else {
			dt.SortCol = dt.hoverCol
			dt.SortAsc = true
		}
		dt.Rebuild()
		return true, false, true
	}

	// Virtualized body scroll and row selection
	dt.Scroll.ContentHeight = float32(len(dt.visible))*dt.RowHeight + 6
	if dt.Scroll.Update(bodyR, in, speedMul) {
		scrolled = true
		redraw = true
	}

	if dt.Reorderable && in.JustPressed() && bodyR.Contains(mx, my) && mx < bodyR.X+bodyR.W-dt.Scroll.ScrollbarW-6 {
		localY := my - bodyR.Y + dt.Scroll.OffsetY
		idx := int(localY / dt.RowHeight)
		if idx >= 0 && idx < len(dt.visible) {
			dt.dragRowStart = idx
			dt.dragRowStartY = my
			dt.draggingRow = false
			dt.dropRowTarget = -1
		}
	}
	wasDraggingRow := dt.draggingRow
	if dt.Reorderable && dt.dragRowStart >= 0 {
		if in.MouseDown {
			if !dt.draggingRow && (my-dt.dragRowStartY > 6 || dt.dragRowStartY-my > 6) {
				dt.draggingRow = true
				dt.dragRowIdx = dt.dragRowStart
			}
			if dt.draggingRow && len(dt.visible) > 0 {
				localY := my - bodyR.Y + dt.Scroll.OffsetY
				tgt := max(0, min(int(localY/dt.RowHeight), len(dt.visible)-1))
				if tgt != dt.dropRowTarget {
					dt.dropRowTarget = tgt
					redraw = true
				}
			}
		} else {
			if dt.draggingRow && dt.dragRowIdx >= 0 && dt.dropRowTarget >= 0 &&
				dt.dragRowIdx < len(dt.visible) && dt.dropRowTarget < len(dt.visible) &&
				dt.dragRowIdx != dt.dropRowTarget {
				fromRow := dt.visible[dt.dragRowIdx]
				toRow := dt.visible[dt.dropRowTarget]
				if fromRow != toRow && fromRow >= 0 && toRow >= 0 && fromRow < len(dt.Rows) && toRow < len(dt.Rows) {
					moved := dt.Rows[fromRow]
					if fromRow < toRow {
						copy(dt.Rows[fromRow:toRow], dt.Rows[fromRow+1:toRow+1])
					} else {
						copy(dt.Rows[toRow+1:fromRow+1], dt.Rows[toRow:fromRow])
					}
					dt.Rows[toRow] = moved
					dt.SortCol = -1
					dt.Rebuild()
					if dt.OnReorder != nil {
						dt.OnReorder(fromRow, toRow)
					}
					changed = true
					redraw = true
				}
			}
			dt.dragRowStart = -1
			dt.dragRowIdx = -1
			dt.dropRowTarget = -1
			dt.draggingRow = false
			redraw = true
		}
	}

	clipR := dt.Scroll.ClipRect(bodyR)
	newHovRow := -1
	if in.ScrollY == 0 && !dt.Scroll.IsScrolling() && clipR.Contains(mx, my) {
		localY := my - bodyR.Y + dt.Scroll.OffsetY
		idx := int(localY / dt.RowHeight)
		if idx >= 0 && idx < len(dt.visible) {
			newHovRow = idx
			if in.Clicked && !wasDraggingRow {
				dt.SelectedID = dt.Rows[dt.visible[idx]].ID
				changed = true
				redraw = true
			}
		}
	}
	if newHovRow != dt.hoverRow {
		dt.hoverRow = newHovRow
		redraw = true
	}
	return changed, scrolled, redraw
}

func (dt *DataTable) cellTruncated(rowIdx, colIdx int, val string, fid core.FontID, fontSz int, maxW, scale float32) (string, float32) {
	nCols := len(dt.Columns)
	if nCols == 0 || rowIdx < 0 || colIdx < 0 || colIdx >= nCols {
		t, w, _ := truncateTextMeasured(val, fid, fontSz, maxW, scale)
		return t, w
	}
	need := len(dt.Rows) * nCols
	if cap(dt.cellCache) < need {
		dt.cellCache = make([]dtCellCacheEntry, need)
	} else if len(dt.cellCache) < need {
		dt.cellCache = dt.cellCache[:need]
	}
	idx := rowIdx*nCols + colIdx
	colWi := int(maxW)
	scaleI := int(scale * 100)
	e := &dt.cellCache[idx]
	if e.valid && e.src == val && e.colW == colWi && e.scaleI == scaleI && e.fid == fid && e.fontSz == fontSz {
		return e.txt, e.tw
	}
	t, w, _ := truncateTextMeasured(val, fid, fontSz, maxW, scale)
	e.src = val
	e.txt = t
	e.tw = w
	e.colW = colWi
	e.scaleI = scaleI
	e.fid = fid
	e.fontSz = fontSz
	e.valid = true
	return t, w
}

func (dt *DataTable) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32, allowBlit bool) {
	if dt == nil || u == nil {
		return
	}
	sv := dt.ensureScroll()
	th = core.ResolveTheme(th)
	// Outer frame
	u.Rect(r.X, r.Y, r.W, r.H, th.Surface, th.SurfaceBot, th.Border, 10, 1.25)

	// Header strip
	u.Rect(r.X+1, r.Y+1, r.W-2, dt.HeaderH-1, th.SurfaceHeader, th.SurfaceHeader, 0, 9, 0)
	u.Rect(r.X+1, r.Y+dt.HeaderH-1, r.W-2, 1, th.Border, 0, 0, 0, 0)

	u.PushClip(r.X+1, r.Y+1, r.W-2, dt.HeaderH-1)
	cx := r.X
	hdrTextH := render.LineHeight(core.FontBold, 12, u.Scale)
	var colStack [32]dtColLayout
	nCols := len(dt.Columns)
	cols := colStack[:0]
	if nCols <= len(colStack) {
		cols = colStack[:nCols]
	} else {
		cols = make([]dtColLayout, nCols)
	}
	bodyR := core.Rect{X: r.X + 1, Y: r.Y + dt.HeaderH, W: r.W - 2, H: r.H - dt.HeaderH - 1}
	bxCur := bodyR.X
	for i := range dt.Columns {
		col := &dt.Columns[i]
		cols[i] = dtColLayout{x: bxCur, w: col.Width, align: col.Align, mono: col.Monospace, badge: col.IsBadge}
		bxCur += col.Width
		if i == dt.hoverCol && dt.resizeCol < 0 && col.Sortable {
			u.Rect(cx+1, r.Y+2, col.Width-2, dt.HeaderH-4, th.TabHoverBg, 0, 0, 5, 0)
		}
		fg := th.TextSecondary
		if i == dt.SortCol {
			fg = accent
		} else if i == dt.hoverCol {
			fg = th.TextPrimary
		}
		label, tw, _ := truncateTextMeasured(col.Title, core.FontBold, 12, col.Width-26, u.Scale)
		lx := cx + 10
		switch col.Align {
		case AlignRight:
			lx = cx + col.Width - tw - 22
		case AlignCenter:
			lx = cx + (col.Width-tw)*0.5
		}
		u.Text(lx, r.Y+(dt.HeaderH-hdrTextH)*0.5, core.FontBold, 12, fg, label)

		// Sort arrow indicator
		if i == dt.SortCol {
			ic := "arrow-up"
			if !dt.SortAsc {
				ic = "arrow-down"
			}
			render.DrawIcon(u, ic, cx+col.Width-18, r.Y+(dt.HeaderH-12)*0.5, 12, accent)
		}

		// Column divider handle
		divCol := th.BorderSub
		if i == dt.resizeCol || i == dt.draggingCol {
			divCol = accent
		}
		u.Rect(cx+col.Width-1, r.Y+6, 1.5, dt.HeaderH-12, divCol, 0, 0, 0, 0)
		cx += col.Width
	}
	u.PopClip()

	// Virtualized scrollable body
	sv.Begin(u, bodyR, allowBlit)

	firstIdx := max(int(sv.OffsetY/dt.RowHeight), 0)
	maxVisible := int(bodyR.H/dt.RowHeight) + 2
	lastIdx := min(firstIdx+maxVisible, len(dt.visible))

	cellTextH := render.LineHeight(core.FontSans, 12, u.Scale)
	badgeTextH := render.LineHeight(core.FontMono, 10, u.Scale)
	rowW := bodyR.W - sv.ScrollbarW - 6

	for vi := firstIdx; vi < lastIdx; vi++ {
		rawIdx := dt.visible[vi]
		row := &dt.Rows[rawIdx]
		ry := bodyR.Y + float32(vi)*dt.RowHeight - sv.OffsetY

		isSel := row.ID == dt.SelectedID
		isHov := vi == dt.hoverRow

		var bg uint32
		if isSel {
			bg = th.RowSel1
		} else if isHov {
			bg = th.RowHover1
		} else if vi%2 == 1 {
			bg = th.SurfaceSub
		} else {
			bg = th.Surface
		}
		u.Rect(bodyR.X, ry, rowW, dt.RowHeight, bg, 0, 0, 0, 0)
		u.Rect(bodyR.X, ry+dt.RowHeight-1, rowW, 1, th.BorderSub, 0, 0, 0, 0)
		if isSel {
			u.Rect(bodyR.X, ry+3, 3, dt.RowHeight-6, accent, 0, 0, 1.5, 0)
		}

		for ci := range cols {
			cl := &cols[ci]
			if cl.x >= bodyR.X+rowW {
				break
			}
			val := ""
			if ci < len(row.Cells) {
				val = row.Cells[ci]
			}
			if cl.badge && val != "" {
				bc := row.BadgeColor
				if bc == 0 {
					bc = accent
				}
				bw := cl.w - 16
				if bw > 92 {
					bw = 92
				}
				if bw > 28 {
					bx := cl.x + 8
					by := ry + (dt.RowHeight-20)*0.5
					u.Rect(bx, by, bw, 20, th.ChipBg, 0, bc, 10, 1.0)
					btxt, btw := dt.cellTruncated(rawIdx, ci, val, core.FontMono, 10, bw-10, u.Scale)
					u.Text(bx+(bw-btw)*0.5, by+(20-badgeTextH)*0.5, core.FontMono, 10, bc, btxt)
				}
			} else {
				fid := core.FontSans
				fg := th.TextPrimary
				if cl.mono {
					fid = core.FontMono
					fg = th.TextSecondary
				}
				txt, tw := dt.cellTruncated(rawIdx, ci, val, fid, 12, cl.w-18, u.Scale)
				tx := cl.x + 10
				switch cl.align {
				case AlignRight:
					tx = cl.x + cl.w - tw - 10
				case AlignCenter:
					tx = cl.x + (cl.w-tw)*0.5
				}
				u.Text(tx, ry+(dt.RowHeight-cellTextH)*0.5, fid, 12, fg, txt)
			}
		}
		if dt.draggingRow && dt.dropRowTarget == vi {
			iy := ry
			if dt.dropRowTarget > dt.dragRowIdx {
				iy = ry + dt.RowHeight - 1
			}
			u.Rect(bodyR.X+2, iy, rowW-4, 2, accent, accent, 0, 1, 0)
		}
	}

	sv.End(u, th, bodyR, accent)
}

// ExportData returns headers and currently visible rows for CSV export.
func (dt *DataTable) ExportData() ([]string, [][]string) {
	hdr := make([]string, len(dt.Columns))
	for i, c := range dt.Columns {
		hdr[i] = c.Title
	}
	rows := make([][]string, len(dt.visible))
	for i, idx := range dt.visible {
		rows[i] = dt.Rows[idx].Cells
	}
	return hdr, rows
}

// SelectRelative moves row selection up/down by delta within visible rows.
func (dt *DataTable) SelectRelative(delta int, viewH float32) bool {
	if len(dt.visible) == 0 {
		return false
	}
	cur := -1
	for i, idx := range dt.visible {
		if dt.Rows[idx].ID == dt.SelectedID {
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
	if next >= len(dt.visible) {
		next = len(dt.visible) - 1
	}
	newID := dt.Rows[dt.visible[next]].ID
	if newID == dt.SelectedID {
		return false
	}
	dt.SelectedID = newID
	// Keep selected row visible
	sv := dt.ensureScroll()
	rowTop := float32(next) * dt.RowHeight
	rowBot := rowTop + dt.RowHeight
	bodyH := viewH - dt.HeaderH
	if bodyH > dt.RowHeight {
		if rowTop < sv.TargetY {
			sv.TargetY = rowTop
		} else if rowBot > sv.TargetY+bodyH {
			sv.TargetY = rowBot - bodyH
		}
		sv.Clamp(bodyH)
	}
	return true
}
