package widgets

import (
	"math"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// HSV color picker widget.

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type ColorPicker struct {
	Hue      float32 // 0..360
	Sat      float32 // 0..1
	Val      float32 // 0..1
	Alpha    float32 // 0..1
	dragging int     // 0=none, 1=sv, 2=hue, 3=alpha
	sb       core.StrBuf
}

func NewColorPicker(argb uint32) *ColorPicker {
	cp := &ColorPicker{Alpha: 1.0}
	cp.SetARGB(argb)
	return cp
}

func (cp *ColorPicker) SetARGB(c uint32) {
	a := float32((c>>24)&0xFF) / 255.0
	r := float32((c>>16)&0xFF) / 255.0
	g := float32((c>>8)&0xFF) / 255.0
	b := float32(c&0xFF) / 255.0
	maxC := r
	if g > maxC {
		maxC = g
	}
	if b > maxC {
		maxC = b
	}
	minC := r
	if g < minC {
		minC = g
	}
	if b < minC {
		minC = b
	}
	d := maxC - minC
	var h float32
	if d > 0.0001 {
		switch maxC {
		case r:
			h = 60.0 * float32(math.Mod(float64((g-b)/d), 6.0))
			if h < 0 {
				h += 360.0
			}
		case g:
			h = 60.0 * ((b-r)/d + 2.0)
		default:
			h = 60.0 * ((r-g)/d + 4.0)
		}
	}
	var s float32
	if maxC > 0.0001 {
		s = d / maxC
	}
	cp.Hue = h
	cp.Sat = s
	cp.Val = maxC
	if a <= 0.01 {
		a = 1.0
	}
	cp.Alpha = a
}

func hsvToARGB(h, s, v, a float32) uint32 {
	for h < 0 {
		h += 360
	}
	for h >= 360 {
		h -= 360
	}
	c := v * s
	x := c * (1.0 - float32(math.Abs(math.Mod(float64(h/60.0), 2.0)-1.0)))
	m := v - c
	var r1, g1, b1 float32
	switch {
	case h < 60:
		r1, g1, b1 = c, x, 0
	case h < 120:
		r1, g1, b1 = x, c, 0
	case h < 180:
		r1, g1, b1 = 0, c, x
	case h < 240:
		r1, g1, b1 = 0, x, c
	case h < 300:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	ri := uint32(clampF32((r1+m)*255.0+0.5, 0, 255))
	gi := uint32(clampF32((g1+m)*255.0+0.5, 0, 255))
	bi := uint32(clampF32((b1+m)*255.0+0.5, 0, 255))
	ai := uint32(clampF32(a*255.0+0.5, 0, 255))
	return (ai << 24) | (ri << 16) | (gi << 8) | bi
}

func (cp *ColorPicker) ARGB() uint32 {
	return hsvToARGB(cp.Hue, cp.Sat, cp.Val, cp.Alpha)
}

func (cp *ColorPicker) OpaqueARGB() uint32 {
	return hsvToARGB(cp.Hue, cp.Sat, cp.Val, 1.0)
}

// Draw renders the HSV ColorPicker inside r and returns true if color changed.
func (cp *ColorPicker) Draw(u *render.UIBuilder, th *core.ThemePalette, in *core.InputSnapshot, r core.Rect) bool {
	if cp == nil || u == nil || in == nil {
		return false
	}
	x, y, w, h := r.X, r.Y, r.W, r.H
	th = core.ResolveTheme(th)
	presetSwatches := th.SwatchPalette
	changed := false

	svH := h - 102
	if svH < 90 {
		svH = 90
	}
	svRect := core.Rect{X: x, Y: y, W: w, H: svH}
	hueRect := core.Rect{X: x, Y: y + svH + 10, W: w, H: 16}
	alphaRect := core.Rect{X: x, Y: y + svH + 34, W: w, H: 16}

	mx, my := float32(in.MouseX), float32(in.MouseY)
	if !in.MouseDown {
		cp.dragging = 0
	} else {
		if cp.dragging == 0 {
			if svRect.Contains(mx, my) {
				cp.dragging = 1
			} else if hueRect.Contains(mx, my) {
				cp.dragging = 2
			} else if alphaRect.Contains(mx, my) {
				cp.dragging = 3
			}
		}
		switch cp.dragging {
		case 1:
			cp.Sat = clampF32((mx-svRect.X)/svRect.W, 0, 1)
			cp.Val = 1.0 - clampF32((my-svRect.Y)/svRect.H, 0, 1)
			changed = true
		case 2:
			cp.Hue = clampF32((mx-hueRect.X)/hueRect.W, 0, 0.999) * 360.0
			changed = true
		case 3:
			cp.Alpha = clampF32((mx-alphaRect.X)/alphaRect.W, 0, 1)
			changed = true
		}
	}

	// 2D saturation-value grid (12x8 cells)
	const cols, rows = 12, 8
	cw := svRect.W / cols
	ch := svRect.H / rows
	u.PushClip(svRect.X, svRect.Y, svRect.W, svRect.H)
	for r := range rows {
		vTop := 1.0 - float32(r)/float32(rows)
		vBot := 1.0 - float32(r+1)/float32(rows)
		for c := range cols {
			sMid := (float32(c) + 0.5) / float32(cols)
			cTop := hsvToARGB(cp.Hue, sMid, vTop, 1.0)
			cBot := hsvToARGB(cp.Hue, sMid, vBot, 1.0)
			u.Rect(svRect.X+float32(c)*cw, svRect.Y+float32(r)*ch, cw+0.8, ch+0.8, cTop, cBot, 0, 0, 0)
		}
	}
	u.PopClip()
	u.Rect(svRect.X, svRect.Y, svRect.W, svRect.H, 0, 0, th.Border, 6, 1)

	// SV crosshair handle
	hx := svRect.X + cp.Sat*svRect.W
	hy := svRect.Y + (1.0-cp.Val)*svRect.H
	u.Rect(hx-6, hy-6, 12, 12, cp.OpaqueARGB(), cp.OpaqueARGB(), th.KnobBg, 6, 2)

	// Hue rainbow bar (18 segments)
	const hueSegs = 18
	segW := hueRect.W / hueSegs
	u.PushClip(hueRect.X, hueRect.Y, hueRect.W, hueRect.H)
	for i := range hueSegs {
		hc := hsvToARGB(float32(i)*360.0/hueSegs, 1, 1, 1)
		u.Rect(hueRect.X+float32(i)*segW, hueRect.Y, segW+0.8, hueRect.H, hc, hc, 0, 0, 0)
	}
	u.PopClip()
	u.Rect(hueRect.X, hueRect.Y, hueRect.W, hueRect.H, 0, 0, th.Border, 6, 1)
	hueX := hueRect.X + (cp.Hue/360.0)*hueRect.W
	u.Rect(hueX-4, hueRect.Y-2, 8, hueRect.H+4, th.KnobBg, th.KnobBg, th.KnobBorder, 4, 1.5)

	// Alpha bar
	u.Rect(alphaRect.X, alphaRect.Y, alphaRect.W, alphaRect.H, th.SurfaceSub, th.SurfaceSub, th.Border, 6, 1)
	fillW := alphaRect.W * cp.Alpha
	if fillW > 2 {
		u.Rect(alphaRect.X, alphaRect.Y, fillW, alphaRect.H, cp.OpaqueARGB(), cp.OpaqueARGB(), 0, 6, 0)
	}
	alX := alphaRect.X + cp.Alpha*alphaRect.W
	u.Rect(alX-4, alphaRect.Y-2, 8, alphaRect.H+4, th.KnobBg, th.KnobBg, th.KnobBorder, 4, 1.5)

	// Bottom row: preview swatch, hex value, and preset swatches
	rowY := alphaRect.Y + 26
	col := cp.OpaqueARGB()
	u.Rect(x, rowY, 28, 28, col, col, th.Border, 6, 1)

	cp.sb.Reset()
	cp.sb.Byte('#')
	hexDigits := "0123456789ABCDEF"
	for shift := 20; shift >= 0; shift -= 4 {
		cp.sb.Byte(hexDigits[(col>>uint(shift))&0xF])
	}
	cp.sb.Str("  A:")
	cp.sb.Int(int(cp.Alpha*100 + 0.5))
	cp.sb.Byte('%')
	u.Text(x+36, rowY+6, core.FontMono, 12, th.TextPrimary, cp.sb.StringUnsafe())

	// Preset swatches aligned right
	swX := x + w - float32(len(presetSwatches))*24 + 4
	for i := range len(presetSwatches) {
		sr := core.Rect{X: swX + float32(i)*24, Y: rowY + 4, W: 20, H: 20}
		sc := presetSwatches[i]
		bdr := th.Border
		if sr.Contains(mx, my) {
			bdr = th.TextPrimary
			if in.Clicked {
				cp.SetARGB(sc)
				changed = true
			}
		}
		u.Rect(sr.X, sr.Y, sr.W, sr.H, sc, sc, bdr, 5, 1.2)
	}
	return changed
}
