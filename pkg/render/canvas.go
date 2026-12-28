package render

import "github.com/VolodyaKraplych/tiven/pkg/core"

// Vector Canvas Primitives (Anti-Aliased Capsule SDF Lines, Polylines, Beziers)

// Polyline draws a connected sequence of line segments using core.Point.
func (u *UIBuilder) Polyline(pts []core.Point, thickness float32, color core.Color) {
	for i := 1; i < len(pts); i++ {
		u.Line(pts[i-1].X, pts[i-1].Y, pts[i].X, pts[i].Y, thickness, color)
	}
}

// QuadBezier draws a quadratic Bezier curve tessellated into segs line segments.
func (u *UIBuilder) QuadBezier(p0, p1, p2 core.Point, segs int, thickness float32, color core.Color) {
	if segs < 4 {
		segs = 4
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float32(i) / float32(segs)
		mt := 1 - t
		cur := core.Point{
			X: mt*mt*p0.X + 2*mt*t*p1.X + t*t*p2.X,
			Y: mt*mt*p0.Y + 2*mt*t*p1.Y + t*t*p2.Y,
		}
		u.Line(prev.X, prev.Y, cur.X, cur.Y, thickness, color)
		prev = cur
	}
}

// CubicBezier draws a cubic Bezier curve tessellated into segs line segments.
func (u *UIBuilder) CubicBezier(p0, p1, p2, p3 core.Point, segs int, thickness float32, color core.Color) {
	if segs < 6 {
		segs = 6
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float32(i) / float32(segs)
		mt := 1 - t
		mt2 := mt * mt
		t2 := t * t
		cur := core.Point{
			X: mt2*mt*p0.X + 3*mt2*t*p1.X + 3*mt*t2*p2.X + t2*t*p3.X,
			Y: mt2*mt*p0.Y + 3*mt2*t*p1.Y + 3*mt*t2*p2.Y + t2*t*p3.Y,
		}
		u.Line(prev.X, prev.Y, cur.X, cur.Y, thickness, color)
		prev = cur
	}
}
