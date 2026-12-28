package widgets

import (
	"math"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// ChartSeries defines one plotted line series in a LiveChart.
type ChartSeries struct {
	Name   string
	Unit   string
	Color  core.Color
	Values []float32
}

// LiveChart renders a zero-allocation multi-series telemetry chart with Catmull-Rom smoothing
// and an interactive hover crosshair.
type LiveChart struct {
	MaxPoints  int
	Series     []ChartSeries
	Smooth     bool
	hoverIdx   int
	hoverValid bool
	sb         core.StrBuf
	ptsBuf     []core.Point
}

// NewLiveChart creates a pre-seeded dual-series LiveChart.
func NewLiveChart(maxPts int) *LiveChart {
	if maxPts < 16 {
		maxPts = 48
	}
	th := core.ResolveTheme(nil)
	sFrame := make([]float32, maxPts)
	sMem := make([]float32, maxPts)
	for i := 0; i < maxPts; i++ {
		x := float64(i) * 0.25
		sFrame[i] = float32(1.4 + 0.55*math.Sin(x) + 0.22*math.Cos(x*2.3))
		sMem[i] = float32(18.5 + 1.8*math.Sin(x*0.45+0.8) + 0.4*math.Cos(x*1.4))
	}
	return &LiveChart{
		MaxPoints: maxPts,
		Smooth:    true,
		hoverIdx:  -1,
		Series: []ChartSeries{
			{Name: "Frame Time", Unit: "ms", Color: th.Info, Values: sFrame},
			{Name: "VmRSS", Unit: "MB", Color: th.Success, Values: sMem},
		},
	}
}

// HoveredIndex returns the currently hovered sample index, or -1 if none.
func (lc *LiveChart) HoveredIndex() int {
	if lc == nil || !lc.hoverValid {
		return -1
	}
	return lc.hoverIdx
}

// PushAt appends a single value to series index si without heap allocations once warmed up.
func (lc *LiveChart) PushAt(si int, val float32) {
	if lc == nil || si < 0 || si >= len(lc.Series) {
		return
	}
	arr := lc.Series[si].Values
	if lc.MaxPoints > 0 && len(arr) >= lc.MaxPoints {
		copy(arr, arr[1:])
		arr[len(arr)-1] = val
		return
	}
	lc.Series[si].Values = append(arr, val)
}

// PushPair appends one sample each to the first two series (zero allocations).
func (lc *LiveChart) PushPair(frameMs, memMB float32) {
	if frameMs < 0.05 {
		frameMs = 0.05
	}
	if memMB < 1.0 {
		memMB = 1.0
	}
	lc.PushAt(0, frameMs)
	lc.PushAt(1, memMB)
}

// Push appends values to each series in order.
func (lc *LiveChart) Push(values ...float32) {
	if lc == nil {
		return
	}
	for i := 0; i < len(values) && i < len(lc.Series); i++ {
		lc.PushAt(i, values[i])
	}
}

// Update processes pointer hover state for the chart crosshair.
func (lc *LiveChart) Update(r core.Rect, in *core.InputSnapshot) (redraw bool) {
	if lc == nil || in == nil {
		return false
	}
	plot := core.Rect{X: r.X + 42, Y: r.Y + 24, W: r.W - 56, H: r.H - 44}
	mx, my := float32(in.MouseX), float32(in.MouseY)
	if plot.Contains(mx, my) && len(lc.Series) > 0 && len(lc.Series[0].Values) > 1 {
		n := len(lc.Series[0].Values)
		t := (mx - plot.X) / plot.W
		idx := max(int(math.Round(float64(t*float32(n-1)))), 0)
		if idx >= n {
			idx = n - 1
		}
		if !lc.hoverValid || idx != lc.hoverIdx {
			lc.hoverValid = true
			lc.hoverIdx = idx
			return true
		}
		return false
	}
	if lc.hoverValid {
		lc.hoverValid = false
		lc.hoverIdx = -1
		return true
	}
	return false
}

// Draw renders the chart into r with zero heap allocations.
func (lc *LiveChart) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect) {
	if lc == nil || u == nil {
		return
	}
	th = core.ResolveTheme(th)
	u.Box(r, th.SurfaceSub, th.BorderSub, 8)

	plot := core.Rect{X: r.X + 42, Y: r.Y + 24, W: r.W - 56, H: r.H - 44}
	if plot.W < 40 || plot.H < 30 {
		return
	}

	lx := r.X + 12
	for _, s := range lc.Series {
		u.Rect(lx, r.Y+8, 10, 4, s.Color, 0, 0, 2, 0)
		last := float32(0)
		if len(s.Values) > 0 {
			last = s.Values[len(s.Values)-1]
		}
		lbl := lc.sb.Reset().Str(s.Name).Str(": ").Float(float64(last), 1).Byte(' ').Str(s.Unit).StringUnsafe()
		u.Text(lx+14, r.Y+4, core.FontMono, 10, th.TextSecondary, lbl)
		tw, _ := render.MeasureText(lbl, core.FontMono, 10, u.Scale)
		lx += tw + 28
	}

	for g := 0; g <= 4; g++ {
		gy := plot.Y + plot.H*float32(g)/4.0
		u.Line(plot.X, gy, plot.X+plot.W, gy, 1.0, core.WithAlpha(th.BorderSub, 0x88))
	}

	u.PushClip(plot.X-2, plot.Y-4, plot.W+4, plot.H+8)
	for si, s := range lc.Series {
		n := len(s.Values)
		if n < 2 {
			continue
		}
		minV, maxV := s.Values[0], s.Values[0]
		for _, v := range s.Values {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		origMin := minV
		span := maxV - minV
		if span < 0.5 {
			span = 0.5
		}
		minV -= span * 0.12
		maxV += span * 0.12
		if origMin >= 0 && minV < 0 {
			minV = 0
		}
		rangeV := maxV - minV
		if rangeV < 0.01 {
			rangeV = 0.01
			maxV = minV + rangeV
		}

		if si == 0 {
			u.PopClip()
			u.Text(r.X+6, plot.Y-5, core.FontMono, 9, th.TextMuted, lc.sb.Reset().Float(float64(maxV), 1).StringUnsafe())
			u.Text(r.X+6, plot.Y+plot.H*0.5-5, core.FontMono, 9, th.TextMuted, lc.sb.Reset().Float(float64((minV+maxV)*0.5), 1).StringUnsafe())
			u.Text(r.X+6, plot.Y+plot.H-8, core.FontMono, 9, th.TextMuted, lc.sb.Reset().Float(float64(minV), 1).StringUnsafe())
			u.PushClip(plot.X-2, plot.Y-4, plot.W+4, plot.H+8)
		}

		if cap(lc.ptsBuf) < n {
			lc.ptsBuf = make([]core.Point, n)
		}
		pts := lc.ptsBuf[:n]
		clampPlotY := func(y float32) float32 {
			if y < plot.Y {
				return plot.Y
			}
			if y > plot.Y+plot.H {
				return plot.Y + plot.H
			}
			return y
		}
		for i, v := range s.Values {
			tx := plot.X + plot.W*float32(i)/float32(n-1)
			norm := (v - minV) / rangeV
			if norm < 0 {
				norm = 0
			} else if norm > 1 {
				norm = 1
			}
			ty := plot.Y + plot.H*(1.0-norm)
			pts[i] = core.Point{X: tx, Y: ty}
		}

		if lc.Smooth {
			for i := 0; i < n-1; i++ {
				p0 := pts[i]
				if i > 0 {
					p0 = pts[i-1]
				}
				p1 := pts[i]
				p2 := pts[i+1]
				p3 := pts[i+1]
				if i+2 < n {
					p3 = pts[i+2]
				}
				c1 := core.Point{X: p1.X + (p2.X-p0.X)/6.0, Y: clampPlotY(p1.Y + (p2.Y-p0.Y)/6.0)}
				c2 := core.Point{X: p2.X - (p3.X-p1.X)/6.0, Y: clampPlotY(p2.Y - (p3.Y-p1.Y)/6.0)}
				u.CubicBezier(p1, c1, c2, p2, 6, 2.0, s.Color)
			}
		} else {
			u.Polyline(pts, 2.0, s.Color)
		}

		if lc.hoverValid && lc.hoverIdx >= 0 && lc.hoverIdx < n {
			hp := pts[lc.hoverIdx]
			u.Rect(hp.X-4, hp.Y-4, 8, 8, s.Color, 0, th.AccentText, 4, 1.5)
		}
	}

	if lc.hoverValid && len(lc.Series) > 0 && lc.hoverIdx >= 0 && lc.hoverIdx < len(lc.Series[0].Values) {
		n := len(lc.Series[0].Values)
		hx := plot.X + plot.W*float32(lc.hoverIdx)/float32(n-1)
		u.Line(hx, plot.Y, hx, plot.Y+plot.H, 1.0, core.WithAlpha(th.TextMuted, 0xAA))
	}
	u.PopClip()

	if lc.hoverValid && len(lc.Series) >= 2 && lc.hoverIdx < len(lc.Series[0].Values) {
		txt := lc.sb.Reset().Byte('#').Int(lc.hoverIdx+1).Str(" • ").Float(float64(lc.Series[0].Values[lc.hoverIdx]), 2).Str(" ms • ").Float(float64(lc.Series[1].Values[lc.hoverIdx]), 1).Str(" MB").StringUnsafe()
		tw, _ := render.MeasureText(txt, core.FontMono, 10, u.Scale)
		u.Text(plot.X+plot.W-tw, plot.Y+plot.H+4, core.FontMono, 10, th.TextPrimary, txt)
	}
}
