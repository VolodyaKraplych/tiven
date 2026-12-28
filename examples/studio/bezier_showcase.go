package main

import (
	"math"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// drawBezierShowcase renders interactive vector Bezier curves & geometric primitives for the Studio demo.
func drawBezierShowcase(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32, phase float32) {
	th = core.ResolveTheme(th)
	u.Box(r, th.SurfaceSub, th.BorderSub, 8)
	u.PushClip(r.X+2, r.Y+2, r.W-4, r.H-4)

	pad := float32(22)
	p0 := core.Point{X: r.X + pad, Y: r.Y + r.H - 16}
	p3 := core.Point{X: r.X + r.W - pad, Y: r.Y + 34}
	off := float32(math.Sin(float64(phase))) * 10.0
	c1 := core.Point{X: r.X + r.W*0.32, Y: r.Y + 34 + off}
	c2 := core.Point{X: r.X + r.W*0.68, Y: r.Y + r.H - 14 - off}

	guideCol := (th.TextMuted & 0x00FFFFFF) | 0x88000000
	u.Line(p0.X, p0.Y, c1.X, c1.Y, 1.0, guideCol)
	u.Line(p3.X, p3.Y, c2.X, c2.Y, 1.0, guideCol)

	u.CubicBezier(p0, c1, c2, p3, 28, 2.75, accent)
	qMid := core.Point{X: r.X + r.W*0.5, Y: r.Y + r.H*0.5 - 8 - off*0.5}
	u.QuadBezier(core.Point{X: r.X + pad, Y: r.Y + 34}, qMid, core.Point{X: r.X + r.W - pad, Y: r.Y + r.H - 16}, 20, 2.0, 0xFFF59E0B)

	for _, pt := range [2]core.Point{p0, p3} {
		u.Rect(pt.X-4, pt.Y-4, 8, 8, accent, 0, 0xFFFFFFFF, 4, 1.25)
	}
	for _, pt := range [2]core.Point{c1, c2} {
		u.Rect(pt.X-3.5, pt.Y-3.5, 7, 7, 0xFF34D399, 0, 0xFFFFFFFF, 3.5, 1.0)
	}

	u.Text(r.X+12, r.Y+6, core.FontMono, 10, th.TextMuted, "Cubic and quadratic Bezier curves")
	u.PopClip()
}
