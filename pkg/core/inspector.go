package core

// InspectNode is a flattened snapshot of a laid-out FlexNode for the DevTools Layout Inspector.
type InspectNode struct {
	ID       string
	Rect     Rect
	Padding  Edges
	Gap      float32
	FlexGrow float32
	Dir      FlexDirection
	Depth    int
	ChildCnt int
}

// LayoutInspector captures laid-out Flexbox trees into a reusable slice.
type LayoutInspector struct {
	Enabled     bool
	HoveredIdx  int
	SelectedIdx int
	Nodes       []InspectNode
}

func NewLayoutInspector() *LayoutInspector {
	return &LayoutInspector{
		HoveredIdx:  -1,
		SelectedIdx: -1,
		Nodes:       make([]InspectNode, 0, 64),
	}
}

func (li *LayoutInspector) Reset() {
	li.Nodes = li.Nodes[:0]
}

// Add appends a widget rect directly to the inspector list.
func (li *LayoutInspector) Add(id string, r Rect, depth int) {
	if li == nil || !li.Enabled || r.W <= 0.5 || r.H <= 0.5 {
		return
	}
	li.Nodes = append(li.Nodes, InspectNode{
		ID:    id,
		Rect:  r,
		Depth: depth,
	})
}

// Capture walks a laid-out FlexNode tree and appends all nodes with non-zero area.
func (li *LayoutInspector) Capture(root *FlexNode) {
	li.Nodes = li.Nodes[:0]
	if root == nil {
		return
	}
	li.walk(root, 0)
	if li.SelectedIdx >= len(li.Nodes) {
		li.SelectedIdx = -1
	}
	if li.HoveredIdx >= len(li.Nodes) {
		li.HoveredIdx = -1
	}
}

func (li *LayoutInspector) walk(n *FlexNode, depth int) {
	if n == nil {
		return
	}
	if n.Rect.W > 0.5 && n.Rect.H > 0.5 {
		id := n.ID
		if id == "" {
			if len(n.Children) == 0 {
				id = "box"
			} else if n.Dir == FlexRow {
				id = "hstack"
			} else {
				id = "vstack"
			}
		}
		li.Nodes = append(li.Nodes, InspectNode{
			ID:       id,
			Rect:     n.Rect,
			Padding:  n.Padding,
			Gap:      n.Gap,
			FlexGrow: n.FlexGrow,
			Dir:      n.Dir,
			Depth:    depth,
			ChildCnt: len(n.Children),
		})
	}
	for _, ch := range n.Children {
		li.walk(ch, depth+1)
	}
}

// HitTest returns the deepest (most specific) node containing (mx, my), or -1.
func (li *LayoutInspector) HitTest(mx, my float32) int {
	best := -1
	bestDepth := -1
	bestArea := float32(1e18)
	for i := range li.Nodes {
		nd := &li.Nodes[i]
		if nd.Rect.Contains(mx, my) {
			area := nd.Rect.W * nd.Rect.H
			if nd.Depth > bestDepth || (nd.Depth == bestDepth && area < bestArea) {
				best = i
				bestDepth = nd.Depth
				bestArea = area
			}
		}
	}
	li.HoveredIdx = best
	return best
}
