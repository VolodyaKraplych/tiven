//go:build !android

package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/ui"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

// Reusable multi-step wizard components.

// StepperSidebar

type StepItem struct {
	Label string
}

type StepperSidebar struct {
	BrandTitle    string
	BrandSubtitle string
	HeaderLabel   string
	Steps         []StepItem
	Active        int
	MaxReached    int
	HoverIdx      int
	FooterToggle  *widgets.Toggle
	FooterLabel   string
}

func NewStepperSidebar(title, subtitle string, labels []string, footerLabel string) *StepperSidebar {
	steps := make([]StepItem, len(labels))
	for i, l := range labels {
		steps[i] = StepItem{Label: l}
	}
	return &StepperSidebar{
		BrandTitle:    title,
		BrandSubtitle: subtitle,
		HeaderLabel:   "Steps",
		Steps:         steps,
		HoverIdx:      -1,
		FooterToggle:  widgets.NewToggle("", false),
		FooterLabel:   footerLabel,
	}
}

func (s *StepperSidebar) SetActive(idx int) {
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s.Steps) {
		idx = len(s.Steps) - 1
	}
	s.Active = idx
	if idx > s.MaxReached {
		s.MaxReached = idx
	}
}

func (s *StepperSidebar) Render(c *ui.Context, r ui.Rect) (changed bool, redraw bool) {
	u, th, in, accent := c.Builder, c.Theme, c.Input, c.Accent
	u.Box(r, th.SurfaceSub, th.Border, 10)

	hdr, body := r.CutTop(46, 0)
	render.DrawIcon(u, "layers", hdr.X+14, hdr.Y+14, 20, accent)
	u.Text(hdr.X+42, hdr.Y+12, ui.FontBold, 12, th.TextPrimary, s.BrandTitle)
	u.Text(hdr.X+42, hdr.Y+27, ui.FontSans, 10, th.TextMuted, s.BrandSubtitle)
	u.DividerH(r.X+1, hdr.Y+hdr.H, r.W-2, th.BorderSub)

	var footer ui.Rect
	if s.FooterToggle != nil {
		footer, body = body.CutBottom(44, 0)
	}
	secHdr, listR := body.CutTop(20, 0)
	u.Text(secHdr.X+14, secHdr.Y+6, ui.FontSans, 10, th.TextMuted, s.HeaderLabel)

	tint := ui.WithAlpha(accent, 0x24)
	if th.IsLight {
		tint = ui.WithAlpha(accent, 0x1E)
	}

	newHover := -1
	rowArea := listR.InsetXY(8, 0)
	const rowH = float32(30)
	for i, step := range s.Steps {
		rr, rest := rowArea.CutTop(rowH, 2)
		rowArea = rest
		if rr.Contains(float32(in.MouseX), float32(in.MouseY)) {
			newHover = i
			if in.Clicked {
				s.SetActive(i)
				changed = true
				redraw = true
			}
		}
		isActive := i == s.Active
		isDone := i < s.Active
		if isActive {
			u.Box(rr, tint, 0, 6)
			u.Rect(rr.X, rr.Y+3, 3, rr.H-6, accent, accent, 0, 1.5, 0)
		} else if i == newHover {
			u.Box(rr, th.RowHover1, 0, 6)
		}
		if isDone {
			render.DrawIcon(u, "check", rr.X+10, rr.Y+(rr.H-12)*0.5, 12, th.Success)
		} else {
			numCol := th.TextMuted
			if isActive {
				numCol = accent
			}
			u.Text(rr.X+10, rr.Y+8, ui.FontMono, 11, numCol, fmt.Sprintf("%d", i+1))
		}
		lblFont := ui.FontSans
		lblCol := th.TextMuted
		if isActive {
			lblFont = ui.FontBold
			lblCol = th.TextPrimary
		} else if isDone {
			lblCol = th.TextSecondary
		}
		u.Text(rr.X+30, rr.Y+8, lblFont, 11, lblCol, step.Label)
	}
	if newHover != s.HoverIdx {
		s.HoverIdx = newHover
		redraw = true
	}

	if s.FooterToggle != nil {
		u.DividerH(r.X+1, footer.Y, r.W-2, th.BorderSub)
		_, fh := render.MeasureText("Ag", ui.FontSans, 12, u.Scale)
		u.Text(footer.X+14, footer.Y+(footer.H-fh)*0.5, ui.FontSans, 12, th.TextSecondary, s.FooterLabel)
		tgR, _ := footer.CutRight(40+12, 0)
		tgR = ui.Rect{X: tgR.X, Y: footer.Y + (footer.H-22)*0.5, W: 40, H: 22}
		if ch, rd := s.FooterToggle.Update(tgR, in); ch || rd {
			redraw = true
		}
		if s.FooterToggle.StepAnim(c.DT()) {
			c.RequestFrame()
		}
		s.FooterToggle.Draw(u, th, tgR, accent)
	}
	return changed, redraw
}

// OptionCardList (1-col or 2-col radio cards)

type OptionCardItem struct {
	Title        string
	Subtitle     string
	SubtitleMono bool
	Description  string
	Badge        string
	AccentTag    string
	RightText    string
}

type OptionCardList struct {
	Items    []OptionCardItem
	Selected int
	HoverIdx int
	Cols     int
	RowH     float32
}

func NewOptionCardList(items []OptionCardItem, cols int, rowH float32) *OptionCardList {
	if cols < 1 {
		cols = 1
	}
	if rowH < 36 {
		rowH = 48
	}
	return &OptionCardList{
		Items:    items,
		HoverIdx: -1,
		Cols:     cols,
		RowH:     rowH,
	}
}

func (l *OptionCardList) itemRect(r ui.Rect, idx int) ui.Rect {
	const gap = float32(6)
	col := idx % l.Cols
	row := idx / l.Cols
	colW := (r.W - gap*float32(l.Cols-1)) / float32(l.Cols)
	return ui.Rect{
		X: r.X + float32(col)*(colW+gap),
		Y: r.Y + float32(row)*(l.RowH+gap),
		W: colW,
		H: l.RowH,
	}
}

func (l *OptionCardList) Render(c *ui.Context, r ui.Rect) (changed bool, redraw bool) {
	u, th, in, accent := c.Builder, c.Theme, c.Input, c.Accent
	tint := ui.WithAlpha(accent, 0x22)
	if th.IsLight {
		tint = ui.WithAlpha(accent, 0x1A)
	}
	selBdr := ui.WithAlpha(accent, 0x88)

	newHover := -1
	for i, it := range l.Items {
		ir := l.itemRect(r, i)
		hov := ir.Contains(float32(in.MouseX), float32(in.MouseY))
		if hov {
			newHover = i
			if in.Clicked && l.Selected != i {
				l.Selected = i
				changed = true
				redraw = true
			}
		}
		sel := i == l.Selected
		bg, bdr := th.Surface, th.BorderSub
		if sel {
			bg, bdr = tint, selBdr
		} else if hov {
			bg, bdr = th.RowHover1, th.Border
		}
		u.Box(ir, bg, bdr, 7)
		if sel {
			u.Rect(ir.X+1, ir.Y+4, 3, ir.H-8, accent, accent, 0, 1.5, 0)
		}

		tx, ty := ir.X+14, ir.Y+9
		if it.Subtitle == "" && it.Description == "" {
			ty = ir.Y + (ir.H-14)*0.5
		}
		u.Text(tx, ty, ui.FontBold, 12, th.TextPrimary, it.Title)

		tw, _ := render.MeasureText(it.Title, ui.FontBold, 12, u.Scale)
		curX := tx + tw + 8
		if it.AccentTag != "" {
			u.Text(curX, ty+1, ui.FontMono, 11, accent, it.AccentTag)
			atw, _ := render.MeasureText(it.AccentTag, ui.FontMono, 11, u.Scale)
			curX += atw + 8
		}
		if it.Badge != "" {
			bw, _ := render.MeasureText(it.Badge, ui.FontSans, 10, u.Scale)
			pillW := bw + 12
			px := ir.X + ir.W - pillW - 10
			if it.RightText != "" {
				px = curX
			}
			pillR := ui.Rect{X: px, Y: ty - 1, W: pillW, H: 18}
			u.Box(pillR, th.ChipBg, th.Border, 4)
			u.TextCentered(pillR.X, pillR.Y, pillR.W, pillR.H, ui.FontSans, 10, th.TextMuted, it.Badge)
		}
		if it.RightText != "" {
			rw, _ := render.MeasureText(it.RightText, ui.FontMono, 11, u.Scale)
			rcol := th.TextSecondary
			if sel {
				rcol = accent
			}
			u.Text(ir.X+ir.W-rw-12, ty+1, ui.FontMono, 11, rcol, it.RightText)
		}

		sub := it.Subtitle
		if sub == "" {
			sub = it.Description
		}
		if sub != "" {
			subFont, subCol := ui.FontSans, th.TextMuted
			if it.SubtitleMono {
				subFont = ui.FontMono
				if sel {
					subCol = accent
				}
			}
			u.Text(tx, ty+20, subFont, 11, subCol, sub)
		}
	}
	if newHover != l.HoverIdx {
		l.HoverIdx = newHover
		redraw = true
	}
	return changed, redraw
}

// CalloutBanner

type CalloutKind int

const (
	CalloutInfo CalloutKind = iota
	CalloutSuccess
	CalloutWarning
	CalloutDanger
)

func DrawCalloutBanner(u *render.UIBuilder, th *ui.Theme, r ui.Rect, kind CalloutKind, text string) {
	var fg, bg, bdr uint32
	switch kind {
	case CalloutSuccess:
		fg = 0xFF4ADE80
		bg = ui.WithAlpha(0x22C55E, 0x1F)
		bdr = ui.WithAlpha(0x22C55E, 0x66)
		if th.IsLight {
			fg = 0xFF15803D
			bg = ui.WithAlpha(0x22C55E, 0x1A)
		}
	case CalloutWarning:
		fg = 0xFFFBBF24
		bg = ui.WithAlpha(0xF59E0B, 0x1F)
		bdr = ui.WithAlpha(0xF59E0B, 0x66)
		if th.IsLight {
			fg = 0xFFB45309
			bg = ui.WithAlpha(0xF59E0B, 0x1C)
		}
	case CalloutDanger:
		fg = 0xFFF87171
		bg = ui.WithAlpha(0xEF4444, 0x1F)
		bdr = ui.WithAlpha(0xEF4444, 0x66)
		if th.IsLight {
			fg = 0xFFB91C1C
			bg = ui.WithAlpha(0xEF4444, 0x1A)
		}
	default:
		fg = th.Info
		bg = ui.WithAlpha(th.Info, 0x1F)
		bdr = ui.WithAlpha(th.Info, 0x66)
	}
	u.Box(r, bg, bdr, 7)
	u.Text(r.X+12, r.Y+(r.H-13)*0.5, ui.FontSans, 11, fg, text)
}

// StackedBar (proportional allocation bar)

type BarSegment struct {
	Label      string
	RightLabel string
	Fraction   float32
	Color      uint32
	TextColor  uint32
}

func DrawStackedBar(u *render.UIBuilder, th *ui.Theme, r ui.Rect, title, subtitle string, segs []BarSegment) {
	u.Rect(r.X, r.Y, r.W, r.H, th.Surface, th.SurfaceBot, th.Border, 8, 1.0)
	inner := r.Inset(12)
	hdr, barR := inner.CutTop(18, 4)
	u.Text(hdr.X, hdr.Y-2, ui.FontBold, 12, th.TextPrimary, title)
	if subtitle != "" {
		sw, _ := render.MeasureText(subtitle, ui.FontMono, 10, u.Scale)
		u.Text(hdr.X+hdr.W-sw, hdr.Y-1, ui.FontMono, 10, th.TextMuted, subtitle)
	}
	if barR.H < 24 {
		barR.H = 24
	}
	const gap = float32(4)
	availW := max(barR.W-gap*float32(len(segs)-1), 40)

	x := barR.X
	for i, seg := range segs {
		w := availW * seg.Fraction
		if i == len(segs)-1 {
			w = (barR.X + barR.W) - x
		}
		if w < 24 {
			w = 24
		}
		segR := ui.Rect{X: x, Y: barR.Y, W: w, H: barR.H}
		u.Box(segR, seg.Color, 0, 5)
		tc := seg.TextColor
		if tc == 0 {
			tc = 0xFF090D16
		}
		u.PushClip(segR.X+4, segR.Y, segR.W-8, segR.H)
		if seg.RightLabel != "" && w > 120 {
			u.Text(segR.X+10, segR.Y+(segR.H-12)*0.5, ui.FontBold, 11, tc, seg.Label)
			rw, _ := render.MeasureText(seg.RightLabel, ui.FontMono, 10, u.Scale)
			u.Text(segR.X+segR.W-rw-10, segR.Y+(segR.H-11)*0.5, ui.FontMono, 10, tc, seg.RightLabel)
		} else {
			u.TextCentered(segR.X, segR.Y, segR.W, segR.H, ui.FontBold, 10, tc, seg.Label)
		}
		u.PopClip()
		x += w + gap
	}
}

// SummaryGrid (2-column review card with Edit links)

type SummaryRow struct {
	Key   string
	Value string
	Mono  bool
}

type SummarySection struct {
	Title    string
	EditStep int
	Rows     []SummaryRow
}

func DrawSummaryGrid(u *render.UIBuilder, th *ui.Theme, r ui.Rect, sections []SummarySection, accent uint32, in *ui.Input) (editStep int) {
	editStep = -1
	u.Rect(r.X, r.Y, r.W, r.H, th.Surface, th.SurfaceBot, th.Border, 8, 1.0)
	const cols = 2
	rows := (len(sections) + 1) / 2
	if rows < 1 {
		return -1
	}
	cellW := r.W / float32(cols)
	cellH := r.H / float32(rows)

	u.DividerV(r.X+cellW, r.Y+1, r.H-2, th.BorderSub)
	for row := 1; row < rows; row++ {
		u.DividerH(r.X+1, r.Y+float32(row)*cellH, r.W-2, th.BorderSub)
	}

	for i, sec := range sections {
		col, row := i%cols, i/cols
		cell := ui.Rect{X: r.X + float32(col)*cellW, Y: r.Y + float32(row)*cellH, W: cellW, H: cellH}
		hdr, kvArea := cell.InsetXY(14, 10).CutTop(20, 2)
		u.Text(hdr.X, hdr.Y, ui.FontBold, 12, th.TextPrimary, sec.Title)

		editR, _ := hdr.CutRight(32, 0)
		editR.Y -= 2
		editR.H = 18
		if editR.Contains(float32(in.MouseX), float32(in.MouseY)) {
			u.Box(editR, ui.WithAlpha(accent, 0x22), 0, 4)
			if in.Clicked {
				editStep = sec.EditStep
			}
		}
		u.TextCentered(editR.X, editR.Y, editR.W, editR.H, ui.FontSans, 11, accent, "Edit")

		ry := kvArea.Y
		for _, kv := range sec.Rows {
			u.Text(kvArea.X, ry, ui.FontSans, 11, th.TextMuted, kv.Key)
			vf := ui.FontSans
			if kv.Mono {
				vf = ui.FontMono
			}
			vw, _ := render.MeasureText(kv.Value, vf, 11, u.Scale)
			u.Text(kvArea.X+kvArea.W-vw, ry, vf, 11, th.TextPrimary, kv.Value)
			ry += 18
		}
	}
	return editStep
}

// ExpandableCheckGroup (collapsible checkbox groups)

type CheckGroupItem struct {
	Name        string
	Description string
	SizeLabel   string
	Checked     bool
}

type ExpandableCheckGroup struct {
	Title    string
	Expanded bool
	Items    []CheckGroupItem
}

func (g *ExpandableCheckGroup) SelectedCount() int {
	n := 0
	for _, it := range g.Items {
		if it.Checked {
			n++
		}
	}
	return n
}

func (g *ExpandableCheckGroup) FilteredIndices(query string) []int {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]int, 0, len(g.Items))
	for i, it := range g.Items {
		if q == "" || strings.Contains(strings.ToLower(it.Name), q) || strings.Contains(strings.ToLower(it.Description), q) {
			out = append(out, i)
		}
	}
	return out
}

func (g *ExpandableCheckGroup) Height(query string) float32 {
	const hdrH = float32(36)
	if !g.Expanded {
		return hdrH
	}
	vis := g.FilteredIndices(query)
	if len(vis) == 0 {
		return hdrH
	}
	return hdrH + float32(len(vis))*34 + 10
}

func (g *ExpandableCheckGroup) Render(c *ui.Context, r ui.Rect, query string) (changed bool, redraw bool) {
	u, th, in, accent := c.Builder, c.Theme, c.Input, c.Accent
	hdrR, bodyR := r.CutTop(36, 4)
	if hdrR.Contains(float32(in.MouseX), float32(in.MouseY)) && in.Clicked {
		g.Expanded = !g.Expanded
		changed = true
		redraw = true
	}

	u.Rect(r.X, r.Y, r.W, r.H, th.Surface, th.SurfaceBot, th.Border, 8, 1.0)
	chev := "chevron-right"
	if g.Expanded {
		chev = "chevron-down"
	}
	render.DrawIcon(u, chev, hdrR.X+12, hdrR.Y+11.5, 13, th.TextMuted)
	u.Text(hdrR.X+30, hdrR.Y+11, ui.FontBold, 12, th.TextPrimary, g.Title)

	cntStr := fmt.Sprintf("%d of %d selected", g.SelectedCount(), len(g.Items))
	cw, _ := render.MeasureText(cntStr, ui.FontSans, 10, u.Scale)
	u.Text(hdrR.X+hdrR.W-cw-12, hdrR.Y+12, ui.FontSans, 10, th.TextMuted, cntStr)

	if !g.Expanded {
		return changed, redraw
	}
	vis := g.FilteredIndices(query)
	if len(vis) == 0 {
		return changed, redraw
	}
	u.DividerH(r.X+1, hdrR.Y+hdrR.H, r.W-2, th.BorderSub)

	tint := ui.WithAlpha(accent, 0x20)
	if th.IsLight {
		tint = ui.WithAlpha(accent, 0x18)
	}
	rowsArea := bodyR.InsetXY(8, 0)
	for _, idx := range vis {
		rr, rest := rowsArea.CutTop(30, 4)
		rowsArea = rest
		it := &g.Items[idx]
		hov := rr.Contains(float32(in.MouseX), float32(in.MouseY))
		if hov && in.Clicked {
			it.Checked = !it.Checked
			changed = true
			redraw = true
		}
		if it.Checked {
			u.Box(rr, tint, 0, 5)
		} else if hov {
			u.Box(rr, th.RowHover1, 0, 5)
		}
		box := ui.Rect{X: rr.X + 8, Y: rr.Y + 7, W: 16, H: 16}
		if it.Checked {
			u.Box(box, accent, accent, 4)
			render.DrawIcon(u, "check", box.X+2.5, box.Y+2.5, 11, 0xFF090D16)
		} else {
			u.Box(box, th.SurfaceSub, th.Border, 4)
		}
		u.Text(rr.X+34, rr.Y+8, ui.FontMono, 12, th.TextPrimary, it.Name)
		nw, _ := render.MeasureText(it.Name, ui.FontMono, 12, u.Scale)
		u.Text(rr.X+34+nw+10, rr.Y+9, ui.FontSans, 11, th.TextMuted, it.Description)
		sw, _ := render.MeasureText(it.SizeLabel, ui.FontMono, 11, u.Scale)
		u.Text(rr.X+rr.W-sw-10, rr.Y+9, ui.FontMono, 11, th.TextMuted, it.SizeLabel)
	}
	return changed, redraw
}

// VirtualKeyboard (5-row ANSI keymap preview)

type kbKey struct {
	Label string
	Units float32
}

var ansiRows = [][]kbKey{
	{{"`", 1}, {"1", 1}, {"2", 1}, {"3", 1}, {"4", 1}, {"5", 1}, {"6", 1}, {"7", 1}, {"8", 1}, {"9", 1}, {"0", 1}, {"-", 1}, {"=", 1}, {"Bksp", 1.8}},
	{{"Tab", 1.4}, {"Q", 1}, {"W", 1}, {"E", 1}, {"R", 1}, {"T", 1}, {"Y", 1}, {"U", 1}, {"I", 1}, {"O", 1}, {"P", 1}, {"[", 1}, {"]", 1}, {"\\", 1.4}},
	{{"Caps", 1.7}, {"A", 1}, {"S", 1}, {"D", 1}, {"F", 1}, {"G", 1}, {"H", 1}, {"J", 1}, {"K", 1}, {"L", 1}, {";", 1}, {"'", 1}, {"Enter", 2.1}},
	{{"Shift", 2.2}, {"Z", 1}, {"X", 1}, {"C", 1}, {"V", 1}, {"B", 1}, {"N", 1}, {"M", 1}, {",", 1}, {".", 1}, {"/", 1}, {"Shift", 2.6}},
	{{"Ctrl", 1.3}, {"Super", 1.3}, {"Alt", 1.3}, {"Space", 6.2}, {"Alt", 1.3}, {"Fn", 1.3}, {"Ctrl", 2.1}},
}

type VirtualKeyboard struct {
	ActiveKey string
}

func NewVirtualKeyboard() *VirtualKeyboard {
	return &VirtualKeyboard{ActiveKey: "K"}
}

func (vk *VirtualKeyboard) Render(c *ui.Context, r ui.Rect) (redraw bool) {
	u, th, in, accent := c.Builder, c.Theme, c.Input, c.Accent
	if in.TextUTF8 != "" {
		ch := strings.ToUpper(strings.TrimSpace(in.TextUTF8))
		if in.TextUTF8 == " " {
			ch = "Space"
		}
		if ch != "" && ch != vk.ActiveKey {
			vk.ActiveKey = ch
			redraw = true
		}
	} else if in.KeyPressed == ui.KeyBackspace {
		vk.ActiveKey = "Bksp"
		redraw = true
	} else if in.KeyPressed == ui.KeyEnter {
		vk.ActiveKey = "Enter"
		redraw = true
	} else if in.KeyPressed == ui.KeyTab {
		vk.ActiveKey = "Tab"
		redraw = true
	}

	u.Box(r, th.SurfaceSub, th.BorderSub, 8)
	inner := r.Inset(10)
	const gap = float32(5)
	rowH := (inner.H - gap*4) / 5.0
	y := inner.Y
	for _, row := range ansiRows {
		var totalU float32
		for _, k := range row {
			totalU += k.Units
		}
		unitW := (inner.W - gap*float32(len(row)-1)) / totalU
		x := inner.X
		for _, k := range row {
			kw := k.Units * unitW
			kr := ui.Rect{X: x, Y: y, W: kw, H: rowH}
			if in.Clicked && kr.Contains(float32(in.MouseX), float32(in.MouseY)) {
				vk.ActiveKey = k.Label
				redraw = true
			}
			active := strings.EqualFold(vk.ActiveKey, k.Label)
			bg, bdr, tc := th.Surface, th.Border, th.TextSecondary
			if active {
				bg, bdr, tc = accent, accent, th.AccentText
			}
			u.Box(kr, bg, bdr, 4)
			u.TextCentered(kr.X, kr.Y, kr.W, kr.H, ui.FontMono, 10, tc, k.Label)
			x += kw + gap
		}
		y += rowH + gap
	}
	return redraw
}

// VectorWorldMap (Timezone map with vector continents, band & zoom)

type MapCity struct {
	Name   string
	Zone   string
	Offset string
	Time   string
	NormX  float32
	NormY  float32
}

type VectorWorldMap struct {
	Zoom    float32
	polyBuf []ui.Point
}

func NewVectorWorldMap() *VectorWorldMap {
	return &VectorWorldMap{Zoom: 1.0}
}

var worldContinents = [][]ui.Point{
	{{X: 0.12, Y: 0.26}, {X: 0.26, Y: 0.23}, {X: 0.31, Y: 0.34}, {X: 0.23, Y: 0.48}, {X: 0.16, Y: 0.44}, {X: 0.12, Y: 0.26}},
	{{X: 0.24, Y: 0.53}, {X: 0.31, Y: 0.56}, {X: 0.33, Y: 0.70}, {X: 0.28, Y: 0.84}, {X: 0.24, Y: 0.72}, {X: 0.24, Y: 0.53}},
	{{X: 0.46, Y: 0.26}, {X: 0.57, Y: 0.24}, {X: 0.59, Y: 0.37}, {X: 0.48, Y: 0.39}, {X: 0.46, Y: 0.26}},
	{{X: 0.46, Y: 0.44}, {X: 0.57, Y: 0.44}, {X: 0.61, Y: 0.59}, {X: 0.55, Y: 0.77}, {X: 0.49, Y: 0.65}, {X: 0.46, Y: 0.44}},
	{{X: 0.58, Y: 0.23}, {X: 0.83, Y: 0.26}, {X: 0.85, Y: 0.44}, {X: 0.72, Y: 0.51}, {X: 0.59, Y: 0.42}, {X: 0.58, Y: 0.23}},
	{{X: 0.76, Y: 0.65}, {X: 0.86, Y: 0.66}, {X: 0.87, Y: 0.78}, {X: 0.78, Y: 0.77}, {X: 0.76, Y: 0.65}},
}

func (m *VectorWorldMap) Draw(u *render.UIBuilder, th *ui.Theme, r ui.Rect, city MapCity, accent uint32) {
	u.Box(r, th.SurfaceSub, th.BorderSub, 8)
	inner := r.Inset(2)
	u.PushClip(inner.X, inner.Y, inner.W, inner.H)

	cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
	toPt := func(nx, ny float32) ui.Point {
		if m.Zoom <= 1.01 {
			return ui.Point{X: r.X + nx*r.W, Y: r.Y + ny*r.H}
		}
		return ui.Point{X: (nx-city.NormX)*r.W*m.Zoom + cx, Y: (ny-city.NormY)*r.H*m.Zoom + cy}
	}

	gridCol := ui.WithAlpha(th.BorderSub, 0x66)
	for i := 1; i < 6; i++ {
		gx := r.X + r.W*float32(i)/6.0
		u.Line(gx, r.Y, gx, r.Y+r.H, 1.0, gridCol)
	}
	for i := 1; i < 4; i++ {
		gy := r.Y + r.H*float32(i)/4.0
		u.Line(r.X, gy, r.X+r.W, gy, 1.0, gridCol)
	}

	pin := toPt(city.NormX, city.NormY)
	bandW := float32(28) * m.Zoom
	u.FillRect(ui.Rect{X: pin.X - bandW*0.5, Y: inner.Y, W: bandW, H: inner.H}, ui.WithAlpha(accent, 0x22))
	u.Line(pin.X, r.Y+4, pin.X, r.Y+r.H-4, 1.0, ui.WithAlpha(accent, 0x77))

	contCol := uint32(0xFF475569)
	if th.IsLight {
		contCol = 0xFF94A3B8
	}
	for _, poly := range worldContinents {
		if cap(m.polyBuf) < len(poly) {
			m.polyBuf = make([]ui.Point, len(poly))
		}
		pts := m.polyBuf[:len(poly)]
		for i, p := range poly {
			pts[i] = toPt(p.X, p.Y)
		}
		u.Polyline(pts, 1.75, contCol)
	}

	u.Box(ui.Rect{X: pin.X - 7, Y: pin.Y - 7, W: 14, H: 14}, ui.WithAlpha(accent, 0x33), 0, 7)
	u.Rect(pin.X-4, pin.Y-4, 8, 8, accent, accent, th.KnobBg, 4, 1.25)

	bw, _ := render.MeasureText(city.Name, ui.FontBold, 10, u.Scale)
	pillW := bw + 14
	px := pin.X + 10
	if px+pillW > r.X+r.W-6 {
		px = pin.X - pillW - 10
	}
	py := float32(math.Max(float64(r.Y+6), float64(pin.Y-10)))
	pillR := ui.Rect{X: px, Y: py, W: pillW, H: 18}
	u.Box(pillR, th.Surface, accent, 4)
	u.TextCentered(pillR.X, pillR.Y, pillR.W, pillR.H, ui.FontBold, 10, th.TextPrimary, city.Name)
	u.PopClip()
}

// Single-pass Interactive 8-Step Setup Wizard

type WizardDemo struct {
	Sidebar       *StepperSidebar
	LocaleList    *OptionCardList
	TimezoneList  *OptionCardList
	MapCities     []MapCity
	WorldMap      *VectorWorldMap
	KeyboardList  *OptionCardList
	VirtualKB     *VirtualKeyboard
	KBTestInput   *ui.TextInput
	EnvList       *OptionCardList
	StorageMode   *ui.SegmentedControl
	DiskList      *OptionCardList
	PkgSearch     *ui.TextInput
	PkgGroups     []*ExpandableCheckGroup
	ReviewConfirm *ui.Checkbox
	ReviewDone    bool
	PkgScroll     *ui.ScrollView
	OnApply       func()
}

func NewWizardDemo() *WizardDemo {
	steps := []string{
		"Welcome", "Locale", "Timezone", "Keyboard",
		"Environment", "Storage", "Packages", "Review",
	}
	cities := []MapCity{
		{Name: "Kyiv", Zone: "Europe/Kyiv", Offset: "UTC+02:00 (EET)", Time: "12:30", NormX: 0.56, NormY: 0.31},
		{Name: "London", Zone: "Europe/London", Offset: "UTC+00:00 (GMT)", Time: "10:30", NormX: 0.48, NormY: 0.29},
		{Name: "Berlin", Zone: "Europe/Berlin", Offset: "UTC+01:00 (CET)", Time: "11:30", NormX: 0.52, NormY: 0.30},
		{Name: "New York", Zone: "America/New_York", Offset: "UTC-05:00 (EST)", Time: "05:30", NormX: 0.25, NormY: 0.36},
		{Name: "Tokyo", Zone: "Asia/Tokyo", Offset: "UTC+09:00 (JST)", Time: "19:30", NormX: 0.83, NormY: 0.39},
	}
	tzItems := make([]OptionCardItem, len(cities))
	for i, c := range cities {
		tzItems[i] = OptionCardItem{
			Title:        c.Name,
			Subtitle:     c.Zone,
			SubtitleMono: true,
			RightText:    c.Time,
		}
	}

	kbTest := ui.NewTextInput("Type here to test key highlights...", 12)
	kbTest.SetValue("The quick brown fox jumps over the lazy dog.")

	w := &WizardDemo{
		Sidebar: NewStepperSidebar("AppKit Setup", "Configuration Wizard", steps, "Developer mode"),
		LocaleList: NewOptionCardList([]OptionCardItem{
			{Title: "English (United States)", Subtitle: "en_US.UTF-8", SubtitleMono: true, Badge: "Default"},
			{Title: "Українська", Subtitle: "uk_UA.UTF-8", SubtitleMono: true},
			{Title: "Deutsch", Subtitle: "de_DE.UTF-8", SubtitleMono: true},
			{Title: "Français", Subtitle: "fr_FR.UTF-8", SubtitleMono: true},
			{Title: "Polski", Subtitle: "pl_PL.UTF-8", SubtitleMono: true},
			{Title: "Español", Subtitle: "es_ES.UTF-8", SubtitleMono: true},
		}, 2, 46),
		TimezoneList: NewOptionCardList(tzItems, 1, 44),
		MapCities:    cities,
		WorldMap:     NewVectorWorldMap(),
		KeyboardList: NewOptionCardList([]OptionCardItem{
			{Title: "English (US)", Subtitle: "us / qwerty", SubtitleMono: true},
			{Title: "Ukrainian", Subtitle: "ua / winkeys", SubtitleMono: true},
			{Title: "German", Subtitle: "de / qwertz", SubtitleMono: true},
			{Title: "Polish", Subtitle: "pl / programmers", SubtitleMono: true},
		}, 1, 50),
		VirtualKB:   NewVirtualKeyboard(),
		KBTestInput: kbTest,
		EnvList: NewOptionCardList([]OptionCardItem{
			{Title: "Plasma Workspace", Description: "Rich Wayland desktop with tiling & HiDPI", Badge: "Popular"},
			{Title: "GNOME Shell", Description: "Clean, distraction-free workflow"},
			{Title: "Niri Compositor", Description: "Scrollable-tiling Wayland compositor"},
			{Title: "Minimal CLI", Description: "Headless base environment"},
		}, 1, 50),
		StorageMode: widgets.NewSegmentedControl([]string{"Guided", "Free Space", "Alongside", "Manual"}, 0),
		DiskList: NewOptionCardList([]OptionCardItem{
			{Title: "NVMe Drive", AccentTag: "/dev/nvme0n1", Badge: "NVMe", Description: "High-speed PCIe Gen4 SSD", RightText: "931.5 GiB"},
			{Title: "SATA SSD", AccentTag: "/dev/sda", Badge: "SATA", Description: "Secondary solid-state drive", RightText: "447.1 GiB"},
			{Title: "USB Flash", AccentTag: "/dev/sdb", Badge: "Removable", Description: "External flash volume", RightText: "29.8 GiB"},
		}, 1, 46),
		PkgSearch: ui.NewTextInput("Search modules by name or description...", 12),
		PkgGroups: []*ExpandableCheckGroup{
			{
				Title:    "Web & Communication",
				Expanded: true,
				Items: []CheckGroupItem{
					{Name: "firefox", Description: "Open-source web browser", SizeLabel: "248 MiB", Checked: true},
					{Name: "chromium", Description: "Fast web browser runtime", SizeLabel: "312 MiB", Checked: false},
				},
			},
			{
				Title:    "System & Dev Utilities",
				Expanded: true,
				Items: []CheckGroupItem{
					{Name: "btop", Description: "Resource monitor for CPU, RAM, disks", SizeLabel: "4.2 MiB", Checked: true},
					{Name: "flatpak", Description: "Sandboxed desktop app runtime", SizeLabel: "42 MiB", Checked: true},
					{Name: "base-devel", Description: "Compiler toolchain & build tools", SizeLabel: "186 MiB", Checked: true},
				},
			},
			{
				Title:    "Productivity Suite",
				Expanded: false,
				Items: []CheckGroupItem{
					{Name: "libreoffice", Description: "Full office document suite", SizeLabel: "420 MiB", Checked: false},
					{Name: "obsidian", Description: "Local Markdown knowledge base", SizeLabel: "118 MiB", Checked: false},
				},
			},
		},
		ReviewConfirm: ui.NewCheckbox("I confirm the configuration and target layout", false),
		PkgScroll:     ui.NewScrollView(),
	}
	w.Sidebar.SetActive(1)
	return w
}

func (w *WizardDemo) SetStep(idx int) {
	w.Sidebar.SetActive(idx)
}

func (w *WizardDemo) TotalSelectedPackages() int {
	n := 0
	for _, g := range w.PkgGroups {
		n += g.SelectedCount()
	}
	return n
}

var wizardStepHeaders = []struct{ h, sub string }{
	{"Welcome to AppKit", "Step-by-step wizard showcasing StepperSidebar, OptionCards, StackedBar, Map & Keyboard."},
	{"Language and locale", "Choose the interface language and default system locale."},
	{"Select timezone", "Choose a region from the list or zoom into the vector world map."},
	{"Keyboard layout", "Select a layout and press keys (or click keys) to test live highlights."},
	{"Workspace environment", "Pick your preferred desktop compositor and base profile."},
	{"Target storage layout", "Select partitioning strategy, target volume, and preview allocation."},
	{"Optional packages", "Filter and toggle collapsible module groups with live selection counts."},
	{"Review configuration", "Verify all selections before applying changes; click Edit to jump back."},
}

// Render updates and draws the entire wizard in a single layout pass with zero duplicated coordinates.
func (w *WizardDemo) Render(c *ui.Context, r ui.Rect) {
	u, th, in, accent := c.Builder, c.Theme, c.Input, c.Accent
	sideR, mainR := r.CutLeft(204, 10)

	if ch, rd := w.Sidebar.Render(c, sideR); ch || rd {
		c.RequestFrame()
	}

	u.Rect(mainR.X, mainR.Y, mainR.W, mainR.H, th.Surface, th.SurfaceBot, th.Border, 10, 1.0)
	hdrR, bodyWithFoot := mainR.CutTop(60, 0)
	footR, clipR := bodyWithFoot.CutBottom(50, 0)
	contentR := clipR.InsetXY(16, 2)

	step := w.Sidebar.Active
	if step > 0 {
		u.Text(hdrR.X+16, hdrR.Y+14, ui.FontBold, 16, th.TextPrimary, wizardStepHeaders[step].h)
		u.Text(hdrR.X+16, hdrR.Y+36, ui.FontSans, 11, th.TextMuted, wizardStepHeaders[step].sub)
	}

	clipInner := clipR.InsetXY(14, 0)
	u.PushClip(clipInner.X, clipInner.Y, clipInner.W, clipInner.H)

	switch step {
	case 0:
		w.renderWelcome(c, contentR)
	case 1:
		w.renderLocale(c, contentR)
	case 2:
		w.renderTimezone(c, contentR)
	case 3:
		w.renderKeyboard(c, contentR)
	case 4:
		if _, rd := w.EnvList.Render(c, contentR); rd {
			c.RequestFrame()
		}
	case 5:
		w.renderStorage(c, contentR)
	case 6:
		w.renderPackages(c, contentR)
	case 7:
		w.renderReview(c, contentR)
	}
	u.PopClip()

	u.DividerH(footR.X+1, footR.Y, footR.W-2, th.BorderSub)
	btnBar := footR.InsetXY(16, 10)
	backR, btnBar := btnBar.CutLeft(84, 0)
	nextR, _ := btnBar.CutRight(88, 0)
	if c.ButtonOpt(backR, "Back", ui.ButtonOptions{Disabled: step == 0}) && step > 0 {
		w.SetStep(step - 1)
		w.ReviewDone = false
		c.RequestFrame()
	}
	nextLbl := "Next"
	nextOpts := ui.ButtonOptions{Variant: ui.ButtonPrimary}
	if step == len(w.Sidebar.Steps)-1 {
		nextLbl = "Apply"
		nextOpts = ui.ButtonOptions{Variant: ui.ButtonSuccess, Disabled: !w.ReviewConfirm.Checked}
	}
	if c.ButtonOpt(nextR, nextLbl, nextOpts) {
		if step < len(w.Sidebar.Steps)-1 {
			w.SetStep(step + 1)
			c.RequestFrame()
		} else if w.ReviewConfirm.Checked {
			w.ReviewDone = true
			if w.OnApply != nil {
				w.OnApply()
			}
			c.RequestFrame()
		}
	}
	_ = accent
	_ = in
}

func (w *WizardDemo) renderWelcome(c *ui.Context, contentR ui.Rect) {
	u, th, accent := c.Builder, c.Theme, c.Accent
	render.DrawIcon(u, "layers", contentR.X+(contentR.W-44)*0.5, contentR.Y+30, 44, accent)
	u.TextCentered(contentR.X, contentR.Y+84, contentR.W, 24, ui.FontBold, 18, th.TextPrimary, "Welcome to AppKit Setup")
	u.TextCentered(contentR.X, contentR.Y+110, contentR.W, 20, ui.FontSans, 12, th.TextMuted, "Configure locale, timezone, keyboard, storage, and packages.")
	startR := ui.Rect{X: contentR.X + (contentR.W-150)*0.5, Y: contentR.Y + 148, W: 150, H: 34}
	if c.PrimaryButton(startR, "Start Setup") {
		w.Sidebar.SetActive(1)
		c.RequestFrame()
	}
}

func (w *WizardDemo) renderLocale(c *ui.Context, contentR ui.Rect) {
	lblR, listR := contentR.CutTop(18, 0)
	c.Builder.Text(lblR.X, lblR.Y, ui.FontBold, 11, c.Theme.TextSecondary, "Recommended locales")
	if _, rd := w.LocaleList.Render(c, listR); rd {
		c.RequestFrame()
	}
}

func (w *WizardDemo) renderTimezone(c *ui.Context, contentR ui.Rect) {
	u, th, accent := c.Builder, c.Theme, c.Accent
	tzR, rightR := contentR.CutLeft(220, 12)
	if _, rd := w.TimezoneList.Render(c, tzR); rd {
		c.RequestFrame()
	}
	city := w.MapCities[w.TimezoneList.Selected]

	summaryR, rest := rightR.CutTop(50, 12)
	u.Box(summaryR, th.SurfaceSub, th.BorderSub, 8)
	u.Text(summaryR.X+12, summaryR.Y+8, ui.FontSans, 10, th.TextMuted, "Selected timezone")
	u.Text(summaryR.X+12, summaryR.Y+24, ui.FontBold, 13, th.TextPrimary, city.Zone)
	ow, _ := render.MeasureText(city.Offset, ui.FontMono, 11, u.Scale)
	u.Text(summaryR.X+summaryR.W-ow-12, summaryR.Y+25, ui.FontMono, 11, accent, city.Offset)

	mapHdr, mapR := rest.CutTop(24, 6)
	u.Text(mapHdr.X, mapHdr.Y+4, ui.FontBold, 12, th.TextPrimary, fmt.Sprintf("World map (%.1fx)", w.WorldMap.Zoom))
	zOutR, mapHdrRest := mapHdr.CutRight(60, 6)
	zInR, _ := mapHdrRest.CutRight(60, 0)
	if c.Button(zInR, "Zoom +") && w.WorldMap.Zoom < 1.8 {
		w.WorldMap.Zoom += 0.2
		c.RequestFrame()
	}
	if c.Button(zOutR, "Zoom -") && w.WorldMap.Zoom > 0.8 {
		w.WorldMap.Zoom -= 0.2
		c.RequestFrame()
	}
	_, mapArea := mapR.CutTop(0, 0)
	mapArea.H = max(mapArea.H-4, 40)
	w.WorldMap.Draw(u, th, mapArea, city, accent)
}

func (w *WizardDemo) renderKeyboard(c *ui.Context, contentR ui.Rect) {
	kbListR, rightR := contentR.CutLeft(200, 12)
	if _, rd := w.KeyboardList.Render(c, kbListR); rd {
		c.RequestFrame()
	}
	kbR, rest := rightR.CutTop(168, 14)
	if w.VirtualKB.Render(c, kbR) {
		c.RequestFrame()
	}
	lblR, rest := rest.CutTop(20, 0)
	c.Builder.Text(lblR.X, lblR.Y, ui.FontSans, 11, c.Theme.TextMuted, "Type here to test live key highlights")
	inR, _ := rest.CutTop(32, 0)
	if _, rd := w.KBTestInput.Update(inR, c.Input); rd {
		c.RequestFrame()
	}
	w.KBTestInput.Draw(c.Builder, c.Theme, inR, c.Accent)
}

func (w *WizardDemo) renderStorage(c *ui.Context, contentR ui.Rect) {
	segRow, rest := contentR.CutTop(30, 8)
	segR, _ := segRow.CutLeft(360, 0)
	if _, rd := w.StorageMode.Update(segR, c.Input); rd {
		c.RequestFrame()
	}
	if w.StorageMode.StepAnim(segR, c.DT()) {
		c.RequestFrame()
	}
	w.StorageMode.Draw(c.Builder, c.Theme, segR, c.Accent)

	bannerR, rest := rest.CutTop(30, 10)
	DrawCalloutBanner(c.Builder, c.Theme, bannerR, CalloutWarning,
		"Guided mode creates a clean GPT layout on the selected target volume.")

	diskR, rest := rest.CutTop(158, 8)
	if _, rd := w.DiskList.Render(c, diskR); rd {
		c.RequestFrame()
	}
	barR, _ := rest.CutTop(76, 0)
	disk := w.DiskList.Items[w.DiskList.Selected]
	DrawStackedBar(c.Builder, c.Theme, barR,
		"Volume layout", fmt.Sprintf("%s · %s", disk.AccentTag, disk.RightText),
		[]BarSegment{
			{Label: "EFI · 512M", Fraction: 0.14, Color: c.Theme.Info},
			{Label: "Swap · 8G", Fraction: 0.18, Color: c.Theme.Warning},
			{Label: "Root (/) · Btrfs", RightLabel: disk.RightText, Fraction: 0.68, Color: c.Theme.Success},
		})
}

func (w *WizardDemo) renderPackages(c *ui.Context, contentR ui.Rect) {
	topR, listR := contentR.CutTop(30, 8)
	expAllR, topRest := topR.CutRight(88, 6)
	colAllR, sr := topRest.CutRight(88, 8)

	if _, rd := w.PkgSearch.Update(sr, c.Input); rd {
		c.RequestFrame()
	}
	w.PkgSearch.Draw(c.Builder, c.Theme, sr, c.Accent)
	if c.Button(colAllR, "Collapse all") {
		for _, g := range w.PkgGroups {
			g.Expanded = false
		}
		c.RequestFrame()
	}
	if c.Button(expAllR, "Expand all") {
		for _, g := range w.PkgGroups {
			g.Expanded = true
		}
		c.RequestFrame()
	}

	query := w.PkgSearch.Value()
	var totalH float32
	for _, g := range w.PkgGroups {
		totalH += g.Height(query) + 8
	}
	w.PkgScroll.ContentHeight = totalH + 6
	if w.PkgScroll.Update(listR, c.Input, 1.0) {
		c.RequestFrame()
	}
	if w.PkgScroll.StepAnim(listR.H, c.DT()) {
		c.RequestFrame()
	}
	w.PkgScroll.Begin(c.Builder, listR, false)
	gy := listR.Y - w.PkgScroll.OffsetY
	groupW := listR.W - w.PkgScroll.ScrollbarW - 6
	for _, g := range w.PkgGroups {
		gh := g.Height(query)
		if gy+gh >= listR.Y && gy <= listR.Y+listR.H {
			if _, rd := g.Render(c, ui.Rect{X: listR.X, Y: gy, W: groupW, H: gh}, query); rd {
				c.RequestFrame()
			}
		}
		gy += gh + 8
	}
	w.PkgScroll.End(c.Builder, c.Theme, listR, c.Accent)
}

func (w *WizardDemo) renderReview(c *ui.Context, contentR ui.Rect) {
	bannerR, rest := contentR.CutTop(30, 8)
	bannerText := "Configuration validated. Ready to apply the settings below."
	if w.ReviewDone {
		bannerText = "Setup applied cleanly! All selected modules are ready."
	}
	DrawCalloutBanner(c.Builder, c.Theme, bannerR, CalloutSuccess, bannerText)

	cbR, gridR := rest.CutBottom(24, 12)
	loc := w.LocaleList.Items[w.LocaleList.Selected]
	city := w.MapCities[w.TimezoneList.Selected]
	kb := w.KeyboardList.Items[w.KeyboardList.Selected]
	env := w.EnvList.Items[w.EnvList.Selected]
	disk := w.DiskList.Items[w.DiskList.Selected]

	sections := []SummarySection{
		{
			Title: "Localization", EditStep: 1,
			Rows: []SummaryRow{
				{Key: "Locale", Value: loc.Subtitle, Mono: true},
				{Key: "Timezone", Value: city.Zone, Mono: true},
				{Key: "Keyboard", Value: kb.Title},
			},
		},
		{
			Title: "Storage", EditStep: 5,
			Rows: []SummaryRow{
				{Key: "Target", Value: disk.AccentTag, Mono: true},
				{Key: "Capacity", Value: disk.RightText, Mono: true},
				{Key: "Mode", Value: w.StorageMode.Options[w.StorageMode.Selected]},
			},
		},
		{
			Title: "Environment", EditStep: 4,
			Rows: []SummaryRow{
				{Key: "Profile", Value: env.Title},
				{Key: "Display", Value: "Wayland Native"},
				{Key: "Dev Mode", Value: fmt.Sprintf("%v", w.Sidebar.FooterToggle.On), Mono: true},
			},
		},
		{
			Title: "Packages", EditStep: 6,
			Rows: []SummaryRow{
				{Key: "Selected", Value: fmt.Sprintf("%d modules", w.TotalSelectedPackages())},
				{Key: "Groups", Value: fmt.Sprintf("%d categories", len(w.PkgGroups))},
			},
		},
	}
	if jump := DrawSummaryGrid(c.Builder, c.Theme, gridR, sections, c.Accent, c.Input); jump >= 0 {
		w.Sidebar.SetActive(jump)
		c.RequestFrame()
	}
	cbR, _ = cbR.CutLeft(340, 0)
	if _, rd := w.ReviewConfirm.Update(cbR, c.Input); rd {
		c.RequestFrame()
	}
	w.ReviewConfirm.Draw(c.Builder, c.Theme, cbR, c.Accent)
}
