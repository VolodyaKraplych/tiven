package core

// Point represents a 2D coordinate in logical DIP space.
type Point struct {
	X, Y float32
}

// Rect represents a computed pixel bounding box.
type Rect struct {
	X, Y, W, H float32
}

func (r Rect) Contains(px, py float32) bool {
	return px >= r.X && px <= r.X+r.W && py >= r.Y && py <= r.Y+r.H
}

// Inset returns r shrunk equally on all four sides by pad.
func (r Rect) Inset(pad float32) Rect {
	return r.InsetXY(pad, pad)
}

// InsetXY returns r shrunk horizontally by px and vertically by py.
// If shrinking would invert a dimension, that dimension clamps to 0 at the center.
func (r Rect) InsetXY(px, py float32) Rect {
	nw := r.W - px*2
	nx := r.X + px
	if nw < 0 {
		nx = r.X + r.W*0.5
		nw = 0
	}
	nh := r.H - py*2
	ny := r.Y + py
	if nh < 0 {
		ny = r.Y + r.H*0.5
		nh = 0
	}
	return Rect{X: nx, Y: ny, W: nw, H: nh}
}

// CutTop slices a strip of height h off the top edge of r, leaving gap before rest.
func (r Rect) CutTop(h, gap float32) (top, rest Rect) {
	if h < 0 {
		h = 0
	}
	if gap < 0 {
		gap = 0
	}
	if h > r.H {
		h = r.H
	}
	top = Rect{X: r.X, Y: r.Y, W: r.W, H: h}
	remH := r.H - h - gap
	if remH < 0 {
		return top, Rect{X: r.X, Y: r.Y + r.H, W: r.W, H: 0}
	}
	return top, Rect{X: r.X, Y: r.Y + h + gap, W: r.W, H: remH}
}

// CutBottom slices a strip of height h off the bottom edge of r, leaving gap before rest.
func (r Rect) CutBottom(h, gap float32) (bottom, rest Rect) {
	if h < 0 {
		h = 0
	}
	if gap < 0 {
		gap = 0
	}
	if h > r.H {
		h = r.H
	}
	bottom = Rect{X: r.X, Y: r.Y + r.H - h, W: r.W, H: h}
	remH := r.H - h - gap
	if remH < 0 {
		remH = 0
	}
	return bottom, Rect{X: r.X, Y: r.Y, W: r.W, H: remH}
}

// CutLeft slices a strip of width w off the left edge of r, leaving gap before rest.
func (r Rect) CutLeft(w, gap float32) (left, rest Rect) {
	if w < 0 {
		w = 0
	}
	if gap < 0 {
		gap = 0
	}
	if w > r.W {
		w = r.W
	}
	left = Rect{X: r.X, Y: r.Y, W: w, H: r.H}
	remW := r.W - w - gap
	if remW < 0 {
		return left, Rect{X: r.X + r.W, Y: r.Y, W: 0, H: r.H}
	}
	return left, Rect{X: r.X + w + gap, Y: r.Y, W: remW, H: r.H}
}

// CutRight slices a strip of width w off the right edge of r, leaving gap before rest.
func (r Rect) CutRight(w, gap float32) (right, rest Rect) {
	if w < 0 {
		w = 0
	}
	if gap < 0 {
		gap = 0
	}
	if w > r.W {
		w = r.W
	}
	right = Rect{X: r.X + r.W - w, Y: r.Y, W: w, H: r.H}
	remW := r.W - w - gap
	if remW < 0 {
		remW = 0
	}
	return right, Rect{X: r.X, Y: r.Y, W: remW, H: r.H}
}

// SplitX divides r horizontally into left and right portions using ratio in [0, 1] and gap.
func (r Rect) SplitX(ratio, gap float32) (left, right Rect) {
	if ratio < 0 {
		ratio = 0
	} else if ratio > 1 {
		ratio = 1
	}
	if gap < 0 {
		gap = 0
	}
	avail := r.W - gap
	if avail < 0 {
		avail = 0
		gap = r.W
	}
	lw := avail * ratio
	return Rect{X: r.X, Y: r.Y, W: lw, H: r.H},
		Rect{X: r.X + lw + gap, Y: r.Y, W: avail - lw, H: r.H}
}

// SplitY divides r vertically into top and bottom portions using ratio in [0, 1] and gap.
func (r Rect) SplitY(ratio, gap float32) (top, bottom Rect) {
	if ratio < 0 {
		ratio = 0
	} else if ratio > 1 {
		ratio = 1
	}
	if gap < 0 {
		gap = 0
	}
	avail := r.H - gap
	if avail < 0 {
		avail = 0
		gap = r.H
	}
	th := avail * ratio
	return Rect{X: r.X, Y: r.Y, W: r.W, H: th},
		Rect{X: r.X, Y: r.Y + th + gap, W: r.W, H: avail - th}
}

type FlexDirection int

const (
	FlexRow FlexDirection = iota
	FlexColumn
)

type JustifyContent int

const (
	JustifyStart JustifyContent = iota
	JustifyCenter
	JustifyEnd
	JustifySpaceBetween
)

type AlignItems int

const (
	AlignStretch AlignItems = iota
	AlignStart
	AlignCenter
	AlignEnd
)

type Edges struct {
	Top, Right, Bottom, Left float32
}

func PadAll(v float32) Edges           { return Edges{v, v, v, v} }
func PadXY(x, y float32) Edges         { return Edges{y, x, y, x} }
func PadTRBL(t, r, b, l float32) Edges { return Edges{t, r, b, l} }

type FlexNode struct {
	ID       string
	Dir      FlexDirection
	Justify  JustifyContent
	Align    AlignItems
	Width    float32 // 0 = auto
	Height   float32 // 0 = auto
	MinW     float32
	MinH     float32
	MaxW     float32
	MaxH     float32
	FlexGrow float32
	Gap      float32
	Padding  Edges
	Children []*FlexNode

	Rect  Rect
	intrW float32
	intrH float32
}

// FlexArena provides zero-allocation Flexbox node pooling across frames.
type FlexArena struct {
	nodes []FlexNode
	used  int
}

func NewFlexArena(capHint int) *FlexArena {
	if capHint < 64 {
		capHint = 64
	}
	return &FlexArena{nodes: make([]FlexNode, capHint)}
}

func (a *FlexArena) Reset() {
	a.used = 0
}

func (a *FlexArena) alloc(n FlexNode) *FlexNode {
	if a.used >= len(a.nodes) {
		a.nodes = append(a.nodes, make([]FlexNode, len(a.nodes)+32)...)
	}
	dst := &a.nodes[a.used]
	a.used++
	prevChildren := dst.Children[:0]
	*dst = n
	dst.Children = prevChildren
	return dst
}

func (a *FlexArena) Row(gap float32, pad Edges) *FlexNode {
	return a.alloc(FlexNode{Dir: FlexRow, Align: AlignStretch, Gap: gap, Padding: pad})
}

func (a *FlexArena) Col(gap float32, pad Edges) *FlexNode {
	return a.alloc(FlexNode{Dir: FlexColumn, Align: AlignStretch, Gap: gap, Padding: pad})
}

func (a *FlexArena) Box(w, h, grow float32) *FlexNode {
	return a.alloc(FlexNode{Width: w, Height: h, FlexGrow: grow})
}

// Standalone constructors (convenience for one-off layouts)
func Row(gap float32, pad Edges) *FlexNode {
	return &FlexNode{Dir: FlexRow, Align: AlignStretch, Gap: gap, Padding: pad}
}

func Col(gap float32, pad Edges) *FlexNode {
	return &FlexNode{Dir: FlexColumn, Align: AlignStretch, Gap: gap, Padding: pad}
}

func Box(w, h, grow float32) *FlexNode {
	return &FlexNode{Width: w, Height: h, FlexGrow: grow}
}

func (n *FlexNode) WithSize(w, h float32) *FlexNode {
	n.Width, n.Height = w, h
	return n
}

func (n *FlexNode) WithGrow(g float32) *FlexNode {
	n.FlexGrow = g
	return n
}

func (n *FlexNode) WithAlign(a AlignItems) *FlexNode {
	n.Align = a
	return n
}

func (n *FlexNode) WithJustify(j JustifyContent) *FlexNode {
	n.Justify = j
	return n
}

func (n *FlexNode) WithMin(minW, minH float32) *FlexNode {
	n.MinW, n.MinH = minW, minH
	return n
}

func (n *FlexNode) Add(children ...*FlexNode) *FlexNode {
	n.Children = append(n.Children, children...)
	return n
}

func clampDim(v, mn, mx float32) float32 {
	if mn > 0 && v < mn {
		v = mn
	}
	if mx > 0 && v > mx {
		v = mx
	}
	return v
}

// Layout computes the 2-pass Flexbox layout starting at (x, y) with available (w, h).
func (n *FlexNode) Layout(x, y, w, h float32) {
	n.measure()
	n.arrange(x, y, w, h)
}

func (n *FlexNode) measure() {
	for _, ch := range n.Children {
		ch.measure()
	}
	if len(n.Children) == 0 {
		n.intrW = clampDim(n.Width, n.MinW, n.MaxW)
		n.intrH = clampDim(n.Height, n.MinH, n.MaxH)
		return
	}
	var sumMain, maxCross float32
	totalGap := n.Gap * float32(len(n.Children)-1)
	if n.Dir == FlexRow {
		for _, ch := range n.Children {
			sumMain += ch.intrW
			if ch.intrH > maxCross {
				maxCross = ch.intrH
			}
		}
		w := sumMain + totalGap + n.Padding.Left + n.Padding.Right
		h := maxCross + n.Padding.Top + n.Padding.Bottom
		if n.Width > 0 {
			w = n.Width
		}
		if n.Height > 0 {
			h = n.Height
		}
		n.intrW = clampDim(w, n.MinW, n.MaxW)
		n.intrH = clampDim(h, n.MinH, n.MaxH)
	} else {
		for _, ch := range n.Children {
			sumMain += ch.intrH
			if ch.intrW > maxCross {
				maxCross = ch.intrW
			}
		}
		w := maxCross + n.Padding.Left + n.Padding.Right
		h := sumMain + totalGap + n.Padding.Top + n.Padding.Bottom
		if n.Width > 0 {
			w = n.Width
		}
		if n.Height > 0 {
			h = n.Height
		}
		n.intrW = clampDim(w, n.MinW, n.MaxW)
		n.intrH = clampDim(h, n.MinH, n.MaxH)
	}
}

func (n *FlexNode) arrange(x, y, w, h float32) {
	n.Rect = Rect{X: x, Y: y, W: w, H: h}
	count := len(n.Children)
	if count == 0 {
		return
	}

	innerX := x + n.Padding.Left
	innerY := y + n.Padding.Top
	innerW := w - n.Padding.Left - n.Padding.Right
	innerH := h - n.Padding.Top - n.Padding.Bottom
	if innerW < 0 {
		innerW = 0
	}
	if innerH < 0 {
		innerH = 0
	}

	isRow := n.Dir == FlexRow
	availMain := innerH
	availCross := innerW
	if isRow {
		availMain = innerW
		availCross = innerH
	}

	totalGap := n.Gap * float32(count-1)
	var fixedSum, growSum float32
	for _, ch := range n.Children {
		if ch.FlexGrow > 0 {
			growSum += ch.FlexGrow
		} else {
			if isRow {
				fixedSum += ch.intrW
			} else {
				fixedSum += ch.intrH
			}
		}
	}

	freeMain := availMain - fixedSum - totalGap
	if freeMain < 0 {
		freeMain = 0
	}

	// Stack buffer avoids allocation for <= 32 children.
	var stackSizes [32]float32
	var mainSizes []float32
	if count <= len(stackSizes) {
		mainSizes = stackSizes[:count]
	} else {
		mainSizes = make([]float32, count)
	}

	var usedMain float32
	for i, ch := range n.Children {
		var sz float32
		if ch.FlexGrow > 0 && growSum > 0 {
			sz = freeMain * (ch.FlexGrow / growSum)
		} else if isRow {
			sz = ch.intrW
		} else {
			sz = ch.intrH
		}
		if isRow {
			sz = clampDim(sz, ch.MinW, ch.MaxW)
		} else {
			sz = clampDim(sz, ch.MinH, ch.MaxH)
		}
		mainSizes[i] = sz
		usedMain += sz
	}

	rem := availMain - usedMain - totalGap
	if rem < 0 {
		rem = 0
	}
	cursor := float32(0)
	stepGap := n.Gap
	switch n.Justify {
	case JustifyCenter:
		cursor = rem * 0.5
	case JustifyEnd:
		cursor = rem
	case JustifySpaceBetween:
		if count > 1 {
			stepGap = n.Gap + rem/float32(count-1)
		}
	}

	for i, ch := range n.Children {
		ms := mainSizes[i]
		var cs float32
		if isRow {
			if ch.Height > 0 {
				cs = ch.Height
			} else if n.Align == AlignStretch {
				cs = availCross
			} else {
				cs = ch.intrH
			}
			cs = clampDim(cs, ch.MinH, ch.MaxH)
		} else {
			if ch.Width > 0 {
				cs = ch.Width
			} else if n.Align == AlignStretch {
				cs = availCross
			} else {
				cs = ch.intrW
			}
			cs = clampDim(cs, ch.MinW, ch.MaxW)
		}

		crossOff := float32(0)
		switch n.Align {
		case AlignCenter:
			crossOff = (availCross - cs) * 0.5
		case AlignEnd:
			crossOff = availCross - cs
		}

		if isRow {
			ch.arrange(innerX+cursor, innerY+crossOff, ms, cs)
		} else {
			ch.arrange(innerX+crossOff, innerY+cursor, cs, ms)
		}
		cursor += ms + stepGap
	}
}
