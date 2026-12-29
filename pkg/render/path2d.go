package render

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

type pathSeg struct {
	x0, y0 float32
	x1, y1 float32
}

// Path2D is a reusable vector path builder (MoveTo, LineTo, QuadTo, CubicTo, Arc, Close)
// that renders via anti-aliased capsule segments when reused.
type Path2D struct {
	segs   []pathSeg
	curX   float32
	curY   float32
	startX float32
	startY float32
	hasCur bool
}

func (p *Path2D) Reset() {
	p.segs = p.segs[:0]
	p.hasCur = false
}

func (p *Path2D) MoveTo(x, y float32) {
	p.curX, p.curY = x, y
	p.startX, p.startY = x, y
	p.hasCur = true
}

func (p *Path2D) LineTo(x, y float32) {
	if !p.hasCur {
		p.MoveTo(x, y)
		return
	}
	p.segs = append(p.segs, pathSeg{p.curX, p.curY, x, y})
	p.curX, p.curY = x, y
}

func (p *Path2D) QuadTo(cx, cy, x, y float32) {
	if !p.hasCur {
		p.MoveTo(x, y)
		return
	}
	const steps = 10
	x0, y0 := p.curX, p.curY
	px, py := x0, y0
	for i := 1; i <= steps; i++ {
		t := float32(i) / float32(steps)
		u := 1 - t
		nx := u*u*x0 + 2*u*t*cx + t*t*x
		ny := u*u*y0 + 2*u*t*cy + t*t*y
		p.segs = append(p.segs, pathSeg{px, py, nx, ny})
		px, py = nx, ny
	}
	p.curX, p.curY = x, y
}

func (p *Path2D) CubicTo(c1x, c1y, c2x, c2y, x, y float32) {
	if !p.hasCur {
		p.MoveTo(x, y)
		return
	}
	const steps = 14
	x0, y0 := p.curX, p.curY
	px, py := x0, y0
	for i := 1; i <= steps; i++ {
		t := float32(i) / float32(steps)
		u := 1 - t
		uu := u * u
		tt := t * t
		nx := uu*u*x0 + 3*uu*t*c1x + 3*u*tt*c2x + tt*t*x
		ny := uu*u*y0 + 3*uu*t*c1y + 3*u*tt*c2y + tt*t*y
		p.segs = append(p.segs, pathSeg{px, py, nx, ny})
		px, py = nx, ny
	}
	p.curX, p.curY = x, y
}

func (p *Path2D) Arc(cx, cy, r, a0, a1 float32) {
	const steps = 16
	for i := range steps + 1 {
		a := float64(a0) + float64(a1-a0)*float64(i)/float64(steps)
		x := cx + r*float32(math.Cos(a))
		y := cy + r*float32(math.Sin(a))
		if i == 0 && !p.hasCur {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
}

func (p *Path2D) Close() {
	if p.hasCur && (p.curX != p.startX || p.curY != p.startY) {
		p.LineTo(p.startX, p.startY)
	}
}

// Stroke draws all segments of p into u with zero heap allocations.
func (p *Path2D) Stroke(u *UIBuilder, color uint32, width float32) {
	if p == nil || u == nil || len(p.segs) == 0 {
		return
	}
	if width < 0.5 {
		width = 1.5
	}
	s := u.Scale
	col := u.applyOpacity(color)
	bw := width * s
	n := len(p.segs)
	start := len(u.cmds)
	u.cmds = slices.Grow(u.cmds, n)[:start+n]
	dstCmds := u.cmds[start:]
	for i := range n {
		seg := &p.segs[i]
		dstCmds[i] = DrawCmd{
			Kind:    cmdLine,
			X:       seg.x0 * s,
			Y:       seg.y0 * s,
			W:       seg.x1 * s,
			H:       seg.y1 * s,
			Color:   col,
			BorderW: bw,
		}
	}
}

// StrokeScaled draws p mapped from (0..viewBox.X, 0..viewBox.Y) into dst.
func (p *Path2D) StrokeScaled(u *UIBuilder, dst core.Rect, viewBox core.Point, color core.Color, strokeW float32) {
	if p == nil || u == nil || viewBox.X <= 0 || viewBox.Y <= 0 || len(p.segs) == 0 {
		return
	}
	s := u.Scale
	ox := dst.X * s
	oy := dst.Y * s
	sx := (dst.W / viewBox.X) * s
	sy := (dst.H / viewBox.Y) * s
	col := u.applyOpacity(color)
	bw := strokeW * s
	n := len(p.segs)
	start := len(u.cmds)
	u.cmds = slices.Grow(u.cmds, n)[:start+n]
	dstCmds := u.cmds[start:]
	for i := range n {
		seg := &p.segs[i]
		dstCmds[i] = DrawCmd{
			Kind:    cmdLine,
			X:       ox + seg.x0*sx,
			Y:       oy + seg.y0*sy,
			W:       ox + seg.x1*sx,
			H:       oy + seg.y1*sy,
			Color:   col,
			BorderW: bw,
		}
	}
}

// ParseSVGPath parses an SVG path `d` attribute (M/m, L/l, H/h, V/v, Q/q, C/c, Z/z) into a Path2D.
func ParseSVGPath(d string) *Path2D {
	p := &Path2D{}
	toks := p2dTokenizeSVGPath(d)
	i := 0
	var cmd byte
	readF := func() float32 {
		if i >= len(toks) {
			return 0
		}
		v, _ := strconv.ParseFloat(toks[i], 32)
		i++
		return float32(v)
	}
	isCmd := func(s string) bool {
		return len(s) == 1 && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z'))
	}

	for i < len(toks) {
		if isCmd(toks[i]) {
			cmd = toks[i][0]
			i++
			if cmd == 'Z' || cmd == 'z' {
				p.Close()
				continue
			}
		}
		switch cmd {
		case 'M':
			p.MoveTo(readF(), readF())
			cmd = 'L'
		case 'm':
			dx, dy := readF(), readF()
			if p.hasCur {
				p.MoveTo(p.curX+dx, p.curY+dy)
			} else {
				p.MoveTo(dx, dy)
			}
			cmd = 'l'
		case 'L':
			p.LineTo(readF(), readF())
		case 'l':
			p.LineTo(p.curX+readF(), p.curY+readF())
		case 'H':
			p.LineTo(readF(), p.curY)
		case 'h':
			p.LineTo(p.curX+readF(), p.curY)
		case 'V':
			p.LineTo(p.curX, readF())
		case 'v':
			p.LineTo(p.curX, p.curY+readF())
		case 'Q':
			p.QuadTo(readF(), readF(), readF(), readF())
		case 'q':
			cx, cy, x, y := readF(), readF(), readF(), readF()
			p.QuadTo(p.curX+cx, p.curY+cy, p.curX+x, p.curY+y)
		case 'C':
			p.CubicTo(readF(), readF(), readF(), readF(), readF(), readF())
		case 'c':
			c1x, c1y, c2x, c2y, x, y := readF(), readF(), readF(), readF(), readF(), readF()
			p.CubicTo(p.curX+c1x, p.curY+c1y, p.curX+c2x, p.curY+c2y, p.curX+x, p.curY+y)
		default:
			i++
		}
	}
	return p
}

func p2dTokenizeSVGPath(d string) []string {
	var out []string
	i := 0
	n := len(d)
	for i < n {
		c := d[i]
		if c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			out = append(out, d[i:i+1])
			i++
			continue
		}
		start := i
		if c == '-' || c == '+' {
			i++
		}
		hasDot := false
		for i < n {
			ch := d[i]
			if ch >= '0' && ch <= '9' {
				i++
			} else if ch == '.' && !hasDot {
				hasDot = true
				i++
			} else {
				break
			}
		}
		if i > start {
			out = append(out, d[start:i])
		} else {
			i++
		}
	}
	return out
}

type svgIconEntry struct {
	path     *Path2D
	vbW, vbH float32
}

// Pre-compiled SVG icon registry (lock-free snapshot reads, copy-on-write registration).
var (
	svgIconMu        sync.Mutex
	compiledSVGIcons atomic.Pointer[map[string]svgIconEntry]
	hasCustomIcons   atomic.Bool
)

func initSVGIconsLocked() map[string]svgIconEntry {
	if p := compiledSVGIcons.Load(); p != nil {
		return *p
	}
	defs := map[string]string{
		"camera":        "M 3 8 L 7 8 L 9 5 L 15 5 L 17 8 L 21 8 L 21 19 L 3 19 Z M 12 10 Q 15 10 15 13 Q 15 16 12 16 Q 9 16 9 13 Q 9 10 12 10",
		"code":          "M 8 7 L 3 12 L 8 17 M 16 7 L 21 12 L 16 17 M 14 5 L 10 19",
		"sparkles":      "M 12 3 L 14 9 L 20 11 L 14 13 L 12 19 L 10 13 L 4 11 L 10 9 Z M 19 4 L 20 6 L 22 7 L 20 8 L 19 10 L 18 8 L 16 7 L 18 6 Z",
		"layers":        "M 12 3 L 21 8 L 12 13 L 3 8 Z M 3 12.5 L 12 17.5 L 21 12.5 M 3 16.5 L 12 21.5 L 21 16.5",
		"cpu":           "M 7 7 L 17 7 L 17 17 L 7 17 Z M 10 10 L 14 10 L 14 14 L 10 14 Z M 9 3 L 9 7 M 15 3 L 15 7 M 9 17 L 9 21 M 15 17 L 15 21 M 3 9 L 7 9 M 3 15 L 7 15 M 17 9 L 21 9 M 17 15 L 21 15",
		"undo":          "M 9 7 L 4 11 L 9 15 M 4 11 L 15 11 Q 20 11 20 15.5 Q 20 19 15 19 L 11 19",
		"redo":          "M 15 7 L 20 11 L 15 15 M 20 11 L 9 11 Q 4 11 4 15.5 Q 4 19 9 19 L 13 19",
		"copy":          "M 9 9 L 19 9 L 19 20 L 9 20 Z M 5 15 L 5 5 L 15 5",
		"clipboard":     "M 8 5 L 5 5 L 5 20 L 19 20 L 19 5 L 16 5 M 9 3 L 15 3 L 15 7 L 9 7 Z",
		"download":      "M 12 4 L 12 15 M 7 11 L 12 16 L 17 11 M 4 19 L 20 19",
		"upload":        "M 12 15 V 4 M 7.5 8.5 L 12 4 L 16.5 8.5 M 4 19 H 20",
		"terminal":      "M 4 6 L 10 12 L 4 18 M 12 18 L 20 18",
		"rocket":        "M 12 3 Q 18 7 17 14 L 13 18 L 6 11 L 10 7 Q 11 5 12 3 M 6 15 L 4 20 L 9 18",
		"shield":        "M 12 3 L 19 6 L 19 12 Q 19 18 12 21 Q 5 18 5 12 L 5 6 Z",
		"sun":           "M 12 8 L 14.8 9.2 L 16 12 L 14.8 14.8 L 12 16 L 9.2 14.8 L 8 12 L 9.2 9.2 Z M 12 2 V 4.5 M 12 19.5 V 22 M 4.9 4.9 L 6.7 6.7 M 17.3 17.3 L 19.1 19.1 M 2 12 H 4.5 M 19.5 12 H 22 M 4.9 19.1 L 6.7 17.3 M 17.3 6.7 L 19.1 4.9",
		"moon":          "M 20 14.5 C 18.6 15.1 17 15.4 15.3 15.1 C 11.6 14.5 8.8 11.4 8.6 7.7 C 8.5 6.2 8.9 4.7 9.6 3.5 C 5.8 4.4 3.2 8 3.6 12.1 C 4 16.5 7.8 20 12.2 20 C 15.7 20 18.7 17.8 20 14.5 Z",
		"search":        "M 10.5 4 C 14.1 4 17 6.9 17 10.5 C 17 14.1 14.1 17 10.5 17 C 6.9 17 4 14.1 4 10.5 C 4 6.9 6.9 4 10.5 4 Z M 15.3 15.3 L 20.5 20.5",
		"zap":           "M 13 2 L 4 13.5 H 11.5 L 10.5 22 L 20 10.5 H 12.5 Z",
		"trash":         "M 4 6 H 20 M 9 6 V 4 H 15 V 6 M 6 6 L 7 20 H 17 L 18 6 M 10 10 V 16 M 14 10 V 16",
		"list":          "M 8 6 H 20 M 8 12 H 20 M 8 18 H 20 M 4 6 H 4.2 M 4 12 H 4.2 M 4 18 H 4.2",
		"sliders":       "M 4 7 H 10 M 14 7 H 20 M 12 5 V 9 M 4 12 H 14 M 18 12 H 20 M 16 10 V 14 M 4 17 H 7 M 11 17 H 20 M 9 15 V 19",
		"edit":          "M 4 20 L 5.5 14.5 L 16 4 L 20 8 L 9.5 18.5 Z M 13.5 6.5 L 17.5 10.5",
		"check":         "M 4.5 12.5 L 9.5 17.5 L 19.5 6.5",
		"minus":         "M 5 12 H 19",
		"plus":          "M 12 5 V 19 M 5 12 H 19",
		"x":             "M 6 6 L 18 18 M 18 6 L 6 18",
		"eye":           "M 2 12 C 4.5 7 8 5 12 5 C 16 5 19.5 7 22 12 C 19.5 17 16 19 12 19 C 8 19 4.5 17 2 12 Z M 12 9 C 13.7 9 15 10.3 15 12 C 15 13.7 13.7 15 12 15 C 10.3 15 9 13.7 9 12 C 9 10.3 10.3 9 12 9 Z",
		"eye-off":       "M 3 3 L 21 21 M 10.5 5.2 C 11 5.1 11.5 5 12 5 C 16 5 19.5 7 22 12 C 21.2 13.6 20.1 15 18.8 16.1 M 6.2 7.2 C 4.4 8.4 3 10 2 12 C 4.5 17 8 19 12 19 C 13.7 19 15.3 18.6 16.7 17.8",
		"alert":         "M 12 3 L 21 19 H 3 Z M 12 9.5 V 13.5 M 12 16.5 V 16.8",
		"folder":        "M 3 7 C 3 5.9 3.9 5 5 5 H 9.5 L 11.5 7.5 H 19 C 20.1 7.5 21 8.4 21 9.5 V 18 C 21 19.1 20.1 20 19 20 H 5 C 3.9 20 3 19.1 3 18 Z",
		"file":          "M 6 3 H 14 L 19 8 V 21 H 6 Z M 14 3 V 8 H 19",
		"arrow-up":      "M 12 19 V 5 M 6 11 L 12 5 L 18 11",
		"arrow-down":    "M 12 5 V 19 M 6 13 L 12 19 L 18 13",
		"chevron-right": "M 9 6 L 15 12 L 9 18",
		"chevron-down":  "M 6 9 L 12 15 L 18 9",
	}
	m := make(map[string]svgIconEntry, len(defs))
	for k, v := range defs {
		m[k] = svgIconEntry{path: ParseSVGPath(v), vbW: 24, vbH: 24}
	}
	compiledSVGIcons.Store(&m)
	return m
}

func loadSVGIcons() map[string]svgIconEntry {
	if p := compiledSVGIcons.Load(); p != nil {
		return *p
	}
	svgIconMu.Lock()
	m := initSVGIconsLocked()
	svgIconMu.Unlock()
	return m
}

// DrawSVGIcon draws a pre-compiled vector SVG icon at (x, y).
func DrawSVGIcon(u *UIBuilder, name string, x, y, size float32, color uint32) {
	if !hasCustomIcons.Load() {
		sw := size * 0.085
		if sw < 1.3 {
			sw = 1.3
		}
		sc := size / 24.0
		switch name {
		case "check":
			s := u.Scale
			ox, oy := x*s, y*s
			k := sc * s
			col := u.applyOpacity(color)
			bw := sw * s
			u.cmds = append(u.cmds,
				DrawCmd{Kind: cmdLine, X: ox + 4.5*k, Y: oy + 12.5*k, W: ox + 9.5*k, H: oy + 17.5*k, Color: col, BorderW: bw},
				DrawCmd{Kind: cmdLine, X: ox + 9.5*k, Y: oy + 17.5*k, W: ox + 19.5*k, H: oy + 6.5*k, Color: col, BorderW: bw},
			)
			return
		case "minus":
			s := u.Scale
			ox, oy := x*s, y*s
			k := sc * s
			u.cmds = append(u.cmds, DrawCmd{Kind: cmdLine, X: ox + 5*k, Y: oy + 12*k, W: ox + 19*k, H: oy + 12*k, Color: u.applyOpacity(color), BorderW: sw * s})
			return
		case "arrow-up":
			s := u.Scale
			ox, oy := x*s, y*s
			k := sc * s
			col := u.applyOpacity(color)
			bw := sw * s
			u.cmds = append(u.cmds,
				DrawCmd{Kind: cmdLine, X: ox + 12*k, Y: oy + 19*k, W: ox + 12*k, H: oy + 5*k, Color: col, BorderW: bw},
				DrawCmd{Kind: cmdLine, X: ox + 6*k, Y: oy + 11*k, W: ox + 12*k, H: oy + 5*k, Color: col, BorderW: bw},
				DrawCmd{Kind: cmdLine, X: ox + 12*k, Y: oy + 5*k, W: ox + 18*k, H: oy + 11*k, Color: col, BorderW: bw},
			)
			return
		case "arrow-down":
			s := u.Scale
			ox, oy := x*s, y*s
			k := sc * s
			col := u.applyOpacity(color)
			bw := sw * s
			u.cmds = append(u.cmds,
				DrawCmd{Kind: cmdLine, X: ox + 12*k, Y: oy + 5*k, W: ox + 12*k, H: oy + 19*k, Color: col, BorderW: bw},
				DrawCmd{Kind: cmdLine, X: ox + 6*k, Y: oy + 13*k, W: ox + 12*k, H: oy + 19*k, Color: col, BorderW: bw},
				DrawCmd{Kind: cmdLine, X: ox + 12*k, Y: oy + 19*k, W: ox + 18*k, H: oy + 13*k, Color: col, BorderW: bw},
			)
			return
		}
	}
	icons := loadSVGIcons()
	e, ok := icons[name]
	if !ok {
		e, ok = icons[strings.ToLower(name)]
	}
	if !ok || e.path == nil {
		return
	}
	sw := size * 0.085
	if sw < 1.3 {
		sw = 1.3
	}
	e.path.StrokeScaled(u, core.Rect{X: x, Y: y, W: size, H: size}, core.Point{X: e.vbW, Y: e.vbH}, color, sw)
}

var svgPathCache = make(map[string]*Path2D, 32)

// DrawSVGPath draws an SVG `d` path string, caching the parsed path after first use.
func DrawSVGPath(u *UIBuilder, d string, dst core.Rect, viewBox core.Point, color core.Color, strokeW float32) {
	p := svgPathCache[d]
	if p == nil {
		p = ParseSVGPath(d)
		svgPathCache[d] = p
	}
	p.StrokeScaled(u, dst, viewBox, color, strokeW)
}

// BuiltinSVGIconNames returns all registered vector SVG icon names.
func BuiltinSVGIconNames() []string {
	icons := loadSVGIcons()
	names := make([]string, 0, len(icons))
	for k := range icons {
		names = append(names, k)
	}
	return names
}
