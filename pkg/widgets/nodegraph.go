package widgets

import (
	"math"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Interactive node graph editor with wire creation and pan/zoom.

type GraphNode struct {
	Title   string
	Sub     string
	X, Y    float32
	W, H    float32
	HeaderC uint32
	InPins  int
	OutPins int
}

type GraphEdge struct {
	FromNode int
	FromPin  int
	ToNode   int
	ToPin    int
}

type NodeGraphEditor struct {
	Nodes        []GraphNode
	Edges        []GraphEdge
	Selected     int
	PanX, PanY   float32
	Zoom         float32
	dragging     int
	dragOffX     float32
	dragOffY     float32
	panning      bool
	panStartMX   float32
	panStartMY   float32
	panStartX    float32
	panStartY    float32
	wireFromNode int
	wireFromPin  int
	prevDown     bool
	spawnIdx     int
	I18n         *i18n.Bundle
	sb           core.StrBuf
}

func nodePaletteColor(th *core.ThemePalette, idx int) uint32 {
	th = core.ResolveTheme(th)
	return th.SwatchPalette[idx%len(th.SwatchPalette)]
}

var spawnTemplates = [5]GraphNode{
	{Title: "Touch Gesture", Sub: "Android • Pinch", W: 138, H: 66, HeaderC: 0, InPins: 1, OutPins: 2},
	{Title: "SDF Glyph Atlas", Sub: "R8 • 1024x1024", W: 138, H: 66, HeaderC: 0, InPins: 2, OutPins: 1},
	{Title: "Tile Rasterizer", Sub: "64x32 • 4T SIMD", W: 138, H: 66, HeaderC: 0, InPins: 2, OutPins: 2},
	{Title: "Android Surface", Sub: "ANativeWindow", W: 140, H: 66, HeaderC: 0, InPins: 2, OutPins: 1},
	{Title: "Color Pipeline", Sub: "sRGB • Dirty Rect", W: 138, H: 66, HeaderC: 0, InPins: 1, OutPins: 1},
}

func NewNodeGraphEditor() *NodeGraphEditor {
	ng := &NodeGraphEditor{
		Nodes: make([]GraphNode, 0, 24),
		Edges: make([]GraphEdge, 0, 64),
		sb:    core.NewStrBuf(128),
	}
	ng.Reset()
	return ng
}

func (ng *NodeGraphEditor) Reset() {
	ng.Nodes = ng.Nodes[:0]
	ng.Edges = ng.Edges[:0]
	p := core.ResolveTheme(nil)
	ng.Nodes = append(ng.Nodes,
		GraphNode{Title: "Wayland Input", Sub: "wl_seat • IME v3", X: 14, Y: 72, W: 136, H: 66, HeaderC: p.Info, InPins: 0, OutPins: 2},
		GraphNode{Title: "UI Builder", Sub: "0 Allocs/f Cmds", X: 178, Y: 26, W: 138, H: 72, HeaderC: p.SyntaxType, InPins: 2, OutPins: 2},
		GraphNode{Title: "SPIR-V Shader", Sub: "VkPipeline • 4T", X: 178, Y: 134, W: 138, H: 68, HeaderC: p.Accent, InPins: 1, OutPins: 1},
		GraphNode{Title: "Vulkan Present", Sub: "RADV • Dirty 8KB", X: 344, Y: 76, W: 142, H: 70, HeaderC: p.Success, InPins: 2, OutPins: 0},
	)
	ng.Edges = append(ng.Edges,
		GraphEdge{FromNode: 0, FromPin: 0, ToNode: 1, ToPin: 0},
		GraphEdge{FromNode: 0, FromPin: 1, ToNode: 2, ToPin: 0},
		GraphEdge{FromNode: 1, FromPin: 0, ToNode: 3, ToPin: 0},
		GraphEdge{FromNode: 2, FromPin: 0, ToNode: 3, ToPin: 1},
	)
	ng.Selected = 1
	ng.PanX = 0
	ng.PanY = 0
	ng.Zoom = 1.0
	ng.dragging = -1
	ng.panning = false
	ng.wireFromNode = -1
	ng.wireFromPin = -1
	ng.spawnIdx = 0
}

func (ng *NodeGraphEditor) worldToScreen(wx, wy, ox, oy float32) (float32, float32) {
	return ox + ng.PanX + wx*ng.Zoom, oy + ng.PanY + wy*ng.Zoom
}

func (ng *NodeGraphEditor) screenToWorld(sx, sy, ox, oy float32) (float32, float32) {
	return (sx - ox - ng.PanX) / ng.Zoom, (sy - oy - ng.PanY) / ng.Zoom
}

func (ng *NodeGraphEditor) pinWorldPos(n *GraphNode, isOut bool, pinIdx int) (float32, float32) {
	px := n.X
	if isOut {
		px += n.W
	}
	count := n.InPins
	if isOut {
		count = n.OutPins
	}
	if count <= 1 {
		return px, n.Y + 42
	}
	return px, n.Y + 34 + float32(pinIdx)*18
}

func (ng *NodeGraphEditor) pinScreenPos(n *GraphNode, isOut bool, pinIdx int, ox, oy float32) (float32, float32) {
	wx, wy := ng.pinWorldPos(n, isOut, pinIdx)
	return ng.worldToScreen(wx, wy, ox, oy)
}

func (ng *NodeGraphEditor) hitPin(mx, my, ox, oy float32, wantOut bool) (int, int) {
	rad := float32(12.0) * ng.Zoom
	if rad < 10 {
		rad = 10
	}
	if rad > 18 {
		rad = 18
	}
	r2 := rad * rad
	for i := len(ng.Nodes) - 1; i >= 0; i-- {
		n := &ng.Nodes[i]
		cnt := n.InPins
		if wantOut {
			cnt = n.OutPins
		}
		for p := 0; p < cnt; p++ {
			px, py := ng.pinScreenPos(n, wantOut, p, ox, oy)
			dx, dy := mx-px, my-py
			if dx*dx+dy*dy <= r2 {
				return i, p
			}
		}
	}
	return -1, -1
}

func (ng *NodeGraphEditor) addEdge(fromNode, fromPin, toNode, toPin int) bool {
	if fromNode == toNode || fromNode < 0 || toNode < 0 {
		return false
	}
	for i := range ng.Edges {
		e := ng.Edges[i]
		if e.FromNode == fromNode && e.FromPin == fromPin && e.ToNode == toNode && e.ToPin == toPin {
			return false
		}
	}
	if len(ng.Edges) < cap(ng.Edges) {
		ng.Edges = append(ng.Edges, GraphEdge{
			FromNode: fromNode, FromPin: fromPin, ToNode: toNode, ToPin: toPin,
		})
		return true
	}
	return false
}

func (ng *NodeGraphEditor) removeEdgesForPin(nodeIdx, pinIdx int, isOut bool) bool {
	out := ng.Edges[:0]
	removed := false
	for i := range ng.Edges {
		e := ng.Edges[i]
		match := false
		if isOut {
			match = (e.FromNode == nodeIdx && e.FromPin == pinIdx)
		} else {
			match = (e.ToNode == nodeIdx && e.ToPin == pinIdx)
		}
		if match {
			removed = true
		} else {
			out = append(out, e)
		}
	}
	ng.Edges = out
	return removed
}

func drawCubicWire(u *render.UIBuilder, x0, y0, x3, y3 float32, col uint32, thick float32) {
	dx := float32(math.Abs(float64(x3-x0))) * 0.5
	if dx < 32 {
		dx = 32
	}
	x1, y1 := x0+dx, y0
	x2, y2 := x3-dx, y3
	const segs = 16
	px, py := x0, y0
	for i := 1; i <= segs; i++ {
		t := float32(i) / float32(segs)
		u1 := 1.0 - t
		tt := t * t
		uu := u1 * u1
		nx := uu*u1*x0 + 3*uu*t*x1 + 3*u1*tt*x2 + tt*t*x3
		ny := uu*u1*y0 + 3*uu*t*y1 + 3*u1*tt*y2 + tt*t*y3
		u.Line(px, py, nx, ny, thick, col)
		px, py = nx, ny
	}
}

// Draw renders the interactive node graph editor inside r.
func (ng *NodeGraphEditor) Draw(u *render.UIBuilder, th *core.ThemePalette, in *core.InputSnapshot, r core.Rect, accent core.Color) bool {
	if ng == nil || u == nil || in == nil {
		return false
	}
	x, y, w, h := r.X, r.Y, r.W, r.H
	th = core.ResolveTheme(th)
	if ng.Zoom < 0.55 {
		ng.Zoom = 1.0
	}
	changed := false
	mx, my := float32(in.MouseX), float32(in.MouseY)
	canvasRect := core.Rect{X: x, Y: y, W: w, H: h}
	insideCanvas := canvasRect.Contains(mx, my)

	// Toolbar button rects (top-right inside canvas)
	btnAdd := core.Rect{X: x + w - 150, Y: y + 8, W: 66, H: 22}
	btnReset := core.Rect{X: x + w - 78, Y: y + 8, W: 70, H: 22}
	onToolbar := btnAdd.Contains(mx, my) || btnReset.Contains(mx, my)

	// Toolbar click handling
	if in.Clicked && btnAdd.Contains(mx, my) {
		if len(ng.Nodes) < cap(ng.Nodes) {
			tpl := spawnTemplates[ng.spawnIdx%len(spawnTemplates)]
			ng.spawnIdx++
			// Place near center of current viewport with slight stagger
			cx, cy := ng.screenToWorld(x+w*0.5, y+h*0.5, x, y)
			tpl.X = cx - tpl.W*0.5 + float32((ng.spawnIdx%4)*18-27)
			tpl.Y = cy - tpl.H*0.5 + float32((ng.spawnIdx%3)*16-16)
			ng.Nodes = append(ng.Nodes, tpl)
			ng.Selected = len(ng.Nodes) - 1
			changed = true
		}
	} else if in.Clicked && btnReset.Contains(mx, my) {
		ng.Reset()
		changed = true
	}

	// Cursor-anchored smooth Zoom via mouse wheel
	if insideCanvas && in.ScrollY != 0 {
		wx, wy := ng.screenToWorld(mx, my, x, y)
		factor := float32(1.0) + float32(in.ScrollY)*0.12
		if factor < 0.7 {
			factor = 0.7
		}
		ng.Zoom = clampF32(ng.Zoom*factor, 0.55, 1.85)
		ng.PanX = mx - x - wx*ng.Zoom
		ng.PanY = my - y - wy*ng.Zoom
		changed = true
	}

	// Right-click on any port disconnects its edges
	if insideCanvas && in.RightClicked {
		if ni, pi := ng.hitPin(mx, my, x, y, false); ni >= 0 {
			if ng.removeEdgesForPin(ni, pi, false) {
				changed = true
			}
		} else if ni, pi := ng.hitPin(mx, my, x, y, true); ni >= 0 {
			if ng.removeEdgesForPin(ni, pi, true) {
				changed = true
			}
		}
	}

	justPressed := in.MouseDown && !ng.prevDown
	justReleased := !in.MouseDown && ng.prevDown

	// Pointer press priority: 1) Output port -> wire drag, 2) Node -> node drag, 3) Empty canvas -> pan
	if justPressed && insideCanvas && !onToolbar {
		if outN, outP := ng.hitPin(mx, my, x, y, true); outN >= 0 {
			ng.wireFromNode = outN
			ng.wireFromPin = outP
			ng.Selected = outN
			changed = true
		} else {
			hitNode := -1
			wx, wy := ng.screenToWorld(mx, my, x, y)
			for i := len(ng.Nodes) - 1; i >= 0; i-- {
				n := &ng.Nodes[i]
				if wx >= n.X && wx <= n.X+n.W && wy >= n.Y && wy <= n.Y+n.H {
					hitNode = i
					ng.Selected = i
					ng.dragging = i
					ng.dragOffX = wx - n.X
					ng.dragOffY = wy - n.Y
					changed = true
					break
				}
			}
			if hitNode < 0 {
				ng.panning = true
				ng.panStartMX = mx
				ng.panStartMY = my
				ng.panStartX = ng.PanX
				ng.panStartY = ng.PanY
			}
		}
	}

	// Active drag / pan updates
	if in.MouseDown {
		if ng.dragging >= 0 && ng.dragging < len(ng.Nodes) {
			wx, wy := ng.screenToWorld(mx, my, x, y)
			ng.Nodes[ng.dragging].X = wx - ng.dragOffX
			ng.Nodes[ng.dragging].Y = wy - ng.dragOffY
			changed = true
		} else if ng.panning {
			ng.PanX = ng.panStartX + (mx - ng.panStartMX)
			ng.PanY = ng.panStartY + (my - ng.panStartMY)
			changed = true
		}
	}

	// Wire drop completion on release
	if justReleased {
		if ng.wireFromNode >= 0 {
			if toN, toP := ng.hitPin(mx, my, x, y, false); toN >= 0 && toN != ng.wireFromNode {
				if ng.addEdge(ng.wireFromNode, ng.wireFromPin, toN, toP) {
					changed = true
				}
			}
			ng.wireFromNode = -1
			ng.wireFromPin = -1
			changed = true
		}
		ng.dragging = -1
		ng.panning = false
	}
	ng.prevDown = in.MouseDown

	// Hover pin detection for visual snap feedback
	hovInN, hovInP := -1, -1
	hovOutN, hovOutP := -1, -1
	if insideCanvas && !onToolbar {
		hovInN, hovInP = ng.hitPin(mx, my, x, y, false)
		hovOutN, hovOutP = ng.hitPin(mx, my, x, y, true)
	}

	u.Rect(x, y, w, h, th.BgTop, th.BgTop, th.Border, 8, 1)
	u.PushClip(x+1, y+1, w-2, h-2)

	// Infinite panning & zooming dot grid
	step := float32(24.0) * ng.Zoom
	if step < 12 {
		step = 12
	}
	ox := float32(math.Mod(float64(ng.PanX), float64(step)))
	if ox < 0 {
		ox += step
	}
	oy := float32(math.Mod(float64(ng.PanY), float64(step)))
	if oy < 0 {
		oy += step
	}
	dotSz := float32(2.0) * ng.Zoom
	if dotSz < 1.5 {
		dotSz = 1.5
	}
	if dotSz > 3.0 {
		dotSz = 3.0
	}
	for gx := x + ox; gx < x+w-2; gx += step {
		for gy := y + oy; gy < y+h-2; gy += step {
			u.Rect(gx, gy, dotSz, dotSz, th.BorderSub, th.BorderSub, 0, 1, 0)
		}
	}

	// Draw Bezier edges
	wireThick := clampF32(2.0*ng.Zoom, 1.4, 3.2)
	for i := range ng.Edges {
		e := ng.Edges[i]
		if e.FromNode < len(ng.Nodes) && e.ToNode < len(ng.Nodes) {
			x0, y0 := ng.pinScreenPos(&ng.Nodes[e.FromNode], true, e.FromPin, x, y)
			x1, y1 := ng.pinScreenPos(&ng.Nodes[e.ToNode], false, e.ToPin, x, y)
			wireCol := ng.Nodes[e.FromNode].HeaderC
			drawCubicWire(u, x0, y0, x1, y1, wireCol, wireThick)
		}
	}

	// Draw live rubber-band wire while dragging from output port
	if ng.wireFromNode >= 0 && ng.wireFromNode < len(ng.Nodes) {
		x0, y0 := ng.pinScreenPos(&ng.Nodes[ng.wireFromNode], true, ng.wireFromPin, x, y)
		tx, ty := mx, my
		wireCol := ng.Nodes[ng.wireFromNode].HeaderC
		if hovInN >= 0 && hovInN != ng.wireFromNode {
			tx, ty = ng.pinScreenPos(&ng.Nodes[hovInN], false, hovInP, x, y)
			wireCol = th.Success
		}
		drawCubicWire(u, x0, y0, tx, ty, wireCol, wireThick+0.8)
	}

	// Draw nodes
	titlePx := max(int(math.Round(float64(11*ng.Zoom))), 8)
	subPx := max(int(math.Round(float64(10*ng.Zoom))), 7)
	pinR := clampF32(4.2*ng.Zoom, 3.0, 6.5)

	for i := range ng.Nodes {
		n := &ng.Nodes[i]
		nx, ny := ng.worldToScreen(n.X, n.Y, x, y)
		nw, nh := n.W*ng.Zoom, n.H*ng.Zoom
		if nx+nw < x-20 || nx > x+w+20 || ny+nh < y-20 || ny > y+h+20 {
			continue
		}
		bdr := th.Border
		bw := float32(1.2)
		if i == ng.Selected {
			bdr = accent
			bw = 2.0
		}
		rad := clampF32(8*ng.Zoom, 4, 12)
		hdrH := 22 * ng.Zoom
		hdrCol := n.HeaderC
		if hdrCol == 0 {
			hdrCol = nodePaletteColor(th, i)
		}
		// Shadow + Card body
		u.Shadow(nx, ny+2, nw, nh, rad, 8, th.ShadowColor)
		u.Rect(nx, ny, nw, nh, th.Surface, th.Surface, bdr, rad, bw)
		// Colored header bar
		u.Rect(nx+1, ny+1, nw-2, hdrH, hdrCol, hdrCol, 0, rad-1, 0)
		u.Text(nx+8*ng.Zoom, ny+4*ng.Zoom, core.FontBold, titlePx, th.OnStatus, n.Title)
		u.Text(nx+8*ng.Zoom, ny+30*ng.Zoom, core.FontMono, subPx, th.TextSecondary, n.Sub)

		// Input sockets
		for p := 0; p < n.InPins; p++ {
			px, py := ng.pinScreenPos(n, false, p, x, y)
			pr := pinR
			pFill := th.BgTop
			pBdr := accent
			if ng.wireFromNode >= 0 && i != ng.wireFromNode {
				pBdr = th.Success
				if hovInN == i && hovInP == p {
					pr = pinR + 2.0
					pFill = th.Success
				}
			} else if hovInN == i && hovInP == p {
				pr = pinR + 1.5
				pBdr = th.Danger
			}
			u.Rect(px-pr, py-pr, pr*2, pr*2, pFill, pFill, pBdr, pr, 1.6)
		}
		// Output sockets
		for p := 0; p < n.OutPins; p++ {
			px, py := ng.pinScreenPos(n, true, p, x, y)
			pr := pinR
			pBdr := th.KnobBg
			if hovOutN == i && hovOutP == p {
				pr = pinR + 1.8
				pBdr = th.Warning
			}
			u.Rect(px-pr, py-pr, pr*2, pr*2, hdrCol, hdrCol, pBdr, pr, 1.4)
		}
	}

	// Floating top-right toolbar buttons
	loc := i18n.Resolve(ng.I18n)
	addBg := th.Surface
	if btnAdd.Contains(mx, my) {
		addBg = th.RowHover1
	}
	u.Rect(btnAdd.X, btnAdd.Y, btnAdd.W, btnAdd.H, addBg, th.SurfaceBot, accent, 5, 1)
	u.Text(btnAdd.X+10, btnAdd.Y+4, core.FontBold, 11, th.TextPrimary, loc.T("nodegraph.add"))

	rstBg := th.Surface
	if btnReset.Contains(mx, my) {
		rstBg = th.RowHover1
	}
	u.Rect(btnReset.X, btnReset.Y, btnReset.W, btnReset.H, rstBg, th.SurfaceBot, th.Border, 5, 1)
	u.Text(btnReset.X+10, btnReset.Y+4, core.FontSans, 11, th.TextSecondary, loc.T("nodegraph.reset"))

	// Floating bottom HUD status pill
	status := loc.Format(&ng.sb, "nodegraph.status",
		i18n.Int("zoom", int(math.Round(float64(ng.Zoom*100)))),
		i18n.Int("nodes", len(ng.Nodes)),
		i18n.Int("edges", len(ng.Edges)),
	)
	u.Rect(x+8, y+h-26, w-16, 20, core.WithAlpha(th.Sunken, 220), core.WithAlpha(th.Sunken, 220), th.BorderSub, 4, 1)
	u.Text(x+14, y+h-22, core.FontMono, 10, th.TextSecondary, status)

	u.PopClip()
	return changed
}
