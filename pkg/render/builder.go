package render

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
)

const (
	cmdRect       CmdKind = 0
	cmdText       CmdKind = 1
	cmdClipPush   CmdKind = 2
	cmdClipPop    CmdKind = 3
	cmdScrollBlit CmdKind = 4
	cmdImage      CmdKind = 5
	cmdLine       CmdKind = 6
	cmdTextSDF    CmdKind = 7
	cmdShadow     CmdKind = 8
	cmdGlass      CmdKind = 9
)

const maxOpacityDepth = 8

// UIBuilder records pointer-free DrawCmds and UTF-8 text into reusable slices (0-alloc per frame).
type UIBuilder struct {
	Scale        float32
	cmds         []DrawCmd
	textBuf      []byte
	opacityStack [maxOpacityDepth]float32
	opacityDepth int
	opacity      float32
}

func NewUIBuilder(scale float32) *UIBuilder {
	if scale <= 0.1 {
		scale = 1.0
	}
	return &UIBuilder{
		Scale:   scale,
		cmds:    make([]DrawCmd, 0, 512),
		textBuf: make([]byte, 0, 8192),
		opacity: 1.0,
	}
}

func (u *UIBuilder) Reset(scale float32) {
	if scale <= 0.1 {
		scale = 1.0
	}
	u.Scale = scale
	u.cmds = u.cmds[:0]
	u.textBuf = u.textBuf[:0]
	u.opacityDepth = 0
	u.opacity = 1.0
}

// PushOpacity multiplies the active alpha multiplier by alpha (clamped to [0, 1]) using a fixed 8-deep stack.
func (u *UIBuilder) PushOpacity(alpha float32) {
	if alpha < 0 {
		alpha = 0
	} else if alpha > 1 {
		alpha = 1
	}
	if u.opacityDepth == 0 && u.opacity == 0 {
		u.opacity = 1.0
	}
	if u.opacityDepth < maxOpacityDepth {
		u.opacityStack[u.opacityDepth] = u.opacity
	}
	u.opacity *= alpha
	u.opacityDepth++
}

// PopOpacity restores the previous opacity multiplier pushed by PushOpacity.
func (u *UIBuilder) PopOpacity() {
	if u.opacityDepth <= 0 {
		return
	}
	u.opacityDepth--
	if u.opacityDepth < maxOpacityDepth {
		u.opacity = u.opacityStack[u.opacityDepth]
	}
	if u.opacityDepth == 0 {
		u.opacity = 1.0
	}
}

// Opacity returns the active opacity multiplier in [0, 1].
func (u *UIBuilder) Opacity() float32 {
	if u.opacityDepth == 0 {
		return 1.0
	}
	return u.opacity
}

func (u *UIBuilder) applyOpacity(col uint32) uint32 {
	if u.opacityDepth == 0 || col == 0 {
		return col
	}
	a := (col >> 24) & 0xFF
	if a == 0 {
		return col
	}
	na := uint32(float32(a)*u.opacity + 0.5)
	if na > 255 {
		na = 255
	}
	return (na << 24) | (col & 0x00FFFFFF)
}

func (u *UIBuilder) CmdCount() int {
	return len(u.cmds)
}

// Cmds returns the recorded DrawCmd slice for inspection, streaming, or recording.
func (u *UIBuilder) Cmds() []DrawCmd {
	return u.cmds
}

// LoadRaw replaces the builder command and text buffers with raw data.
func (u *UIBuilder) LoadRaw(scale float32, cmds []DrawCmd, text []byte) {
	if scale <= 0.1 {
		scale = 1.0
	}
	u.Scale = scale
	u.cmds = append(u.cmds[:0], cmds...)
	u.textBuf = append(u.textBuf[:0], text...)
}

// TextBuf returns the recorded UTF-8 text buffer slice for inspection or tests.
func (u *UIBuilder) TextBuf() []byte {
	return u.textBuf
}

func clampScaledPx(pxSize int, scale float32, maxPx float32) float32 {
	var physPx float32
	if scale == 1.0 {
		physPx = float32(pxSize)
	} else {
		v := float32(pxSize) * scale
		if v > 0 {
			physPx = float32(int(v + 0.5))
		} else {
			physPx = float32(int(v - 0.5))
		}
	}
	if physPx < 8 {
		return 8
	}
	if physPx > maxPx {
		return maxPx
	}
	return physPx
}

func (u *UIBuilder) Rect(x, y, w, h float32, c1, c2, border uint32, radius, borderW float32) {
	if u.Scale == 1.0 && u.opacityDepth == 0 {
		u.cmds = append(u.cmds, DrawCmd{
			Kind:        cmdRect,
			X:           x,
			Y:           y,
			W:           w,
			H:           h,
			Color:       c1,
			Color2:      c2,
			BorderColor: border,
			Radius:      radius,
			BorderW:     borderW,
		})
		return
	}
	u.rectSlow(x, y, w, h, c1, c2, border, radius, borderW)
}

func (u *UIBuilder) rectSlow(x, y, w, h float32, c1, c2, border uint32, radius, borderW float32) {
	s := u.Scale
	if u.opacityDepth != 0 {
		c1 = u.applyOpacity(c1)
		c2 = u.applyOpacity(c2)
		border = u.applyOpacity(border)
	}
	u.cmds = append(u.cmds, DrawCmd{
		Kind:        cmdRect,
		X:           x * s,
		Y:           y * s,
		W:           w * s,
		H:           h * s,
		Color:       c1,
		Color2:      c2,
		BorderColor: border,
		Radius:      radius * s,
		BorderW:     borderW * s,
	})
}

// FillRect draws a solid, unbordered, square-cornered rectangle.
func (u *UIBuilder) FillRect(r core.Rect, color uint32) {
	u.Rect(r.X, r.Y, r.W, r.H, color, color, 0, 0, 0)
}

// Box draws a rounded rectangle with an optional 1 DIP border when border != 0.
func (u *UIBuilder) Box(r core.Rect, fill, border uint32, radius float32) {
	var bw float32
	if border != 0 {
		bw = 1.0
	}
	u.Rect(r.X, r.Y, r.W, r.H, fill, fill, border, radius, bw)
}

// DividerH draws a 1 DIP horizontal rule at (x, y) spanning width w.
func (u *UIBuilder) DividerH(x, y, w float32, color uint32) {
	u.Rect(x, y, w, 1, color, color, 0, 0, 0)
}

// DividerV draws a 1 DIP vertical rule at (x, y) spanning height h.
func (u *UIBuilder) DividerV(x, y, h float32, color uint32) {
	u.Rect(x, y, 1, h, color, color, 0, 0, 0)
}

func (u *UIBuilder) Text(x, y float32, fontID core.FontID, pxSize int, color core.Color, s string) {
	if len(s) == 0 {
		return
	}
	if u.Scale == 1.0 && u.opacityDepth == 0 {
		if pxSize < 8 {
			pxSize = 8
		} else if pxSize > 96 {
			pxSize = 96
		}
		off := uint32(len(u.textBuf))
		u.textBuf = append(u.textBuf, s...)
		u.cmds = append(u.cmds, DrawCmd{
			Kind:        cmdText,
			X:           x,
			Y:           y,
			W:           float32(pxSize),
			H:           float32(fontID),
			Color:       color,
			Color2:      off,
			BorderColor: uint32(len(s)),
		})
		return
	}
	u.textSlow(x, y, fontID, pxSize, color, s)
}

func (u *UIBuilder) textSlow(x, y float32, fontID core.FontID, pxSize int, color core.Color, s string) {
	physPx := clampScaledPx(pxSize, u.Scale, 96)
	off := uint32(len(u.textBuf))
	u.textBuf = append(u.textBuf, s...)
	if u.opacityDepth != 0 {
		color = u.applyOpacity(color)
	}
	u.cmds = append(u.cmds, DrawCmd{
		Kind:        cmdText,
		X:           x * u.Scale,
		Y:           y * u.Scale,
		W:           physPx,
		H:           float32(fontID),
		Color:       color,
		Color2:      off,
		BorderColor: uint32(len(s)),
	})
}

func (u *UIBuilder) TextBytes(x, y float32, fontID core.FontID, pxSize int, color core.Color, b []byte) {
	if len(b) == 0 {
		return
	}
	if u.Scale == 1.0 && u.opacityDepth == 0 {
		if pxSize < 8 {
			pxSize = 8
		} else if pxSize > 96 {
			pxSize = 96
		}
		off := uint32(len(u.textBuf))
		u.textBuf = append(u.textBuf, b...)
		u.cmds = append(u.cmds, DrawCmd{
			Kind:        cmdText,
			X:           x,
			Y:           y,
			W:           float32(pxSize),
			H:           float32(fontID),
			Color:       color,
			Color2:      off,
			BorderColor: uint32(len(b)),
		})
		return
	}
	u.textBytesSlow(x, y, fontID, pxSize, color, b)
}

func (u *UIBuilder) textBytesSlow(x, y float32, fontID core.FontID, pxSize int, color core.Color, b []byte) {
	physPx := clampScaledPx(pxSize, u.Scale, 96)
	off := uint32(len(u.textBuf))
	u.textBuf = append(u.textBuf, b...)
	if u.opacityDepth != 0 {
		color = u.applyOpacity(color)
	}
	u.cmds = append(u.cmds, DrawCmd{
		Kind:        cmdText,
		X:           x * u.Scale,
		Y:           y * u.Scale,
		W:           physPx,
		H:           float32(fontID),
		Color:       color,
		Color2:      off,
		BorderColor: uint32(len(b)),
	})
}

func (u *UIBuilder) TextCentered(rx, ry, rw, rh float32, fontID core.FontID, pxSize int, color core.Color, s string) {
	tw, th := MeasureText(s, fontID, pxSize, u.Scale)
	u.Text(rx+(rw-tw)*0.5, ry+(rh-th)*0.5, fontID, pxSize, color, s)
}

func (u *UIBuilder) TextCenteredBytes(rx, ry, rw, rh float32, fontID core.FontID, pxSize int, color core.Color, b []byte) {
	tw, th := MeasureTextBytes(b, fontID, pxSize, u.Scale)
	u.TextBytes(rx+(rw-tw)*0.5, ry+(rh-th)*0.5, fontID, pxSize, color, b)
}

func (u *UIBuilder) PushClip(x, y, w, h float32) {
	s := u.Scale
	u.cmds = append(u.cmds, DrawCmd{
		Kind: cmdClipPush,
		X:    x * s,
		Y:    y * s,
		W:    w * s,
		H:    h * s,
	})
}

func (u *UIBuilder) PopClip() {
	u.cmds = append(u.cmds, DrawCmd{Kind: cmdClipPop})
}

func (u *UIBuilder) ScrollBlit(x, y, w, h, deltaY float32) {
	s := u.Scale
	u.cmds = append(u.cmds, DrawCmd{
		Kind:   cmdScrollBlit,
		X:      x * s,
		Y:      y * s,
		W:      w * s,
		H:      h * s,
		Radius: deltaY * s,
	})
}

func (u *UIBuilder) Image(x, y, w, h float32, texID uint32, tint uint32, radius float32) {
	if texID == 0 {
		return
	}
	if tint == 0 {
		tint = 0xFFFFFFFF
	}
	s := u.Scale
	u.cmds = append(u.cmds, DrawCmd{
		Kind:   cmdImage,
		X:      x * s,
		Y:      y * s,
		W:      w * s,
		H:      h * s,
		Color:  u.applyOpacity(tint),
		Color2: texID,
		Radius: radius * s,
	})
}

func (u *UIBuilder) Line(x0, y0, x1, y1, thickness float32, color uint32) {
	if u.Scale == 1.0 && u.opacityDepth == 0 {
		u.cmds = append(u.cmds, DrawCmd{
			Kind:    cmdLine,
			X:       x0,
			Y:       y0,
			W:       x1,
			H:       y1,
			Color:   color,
			BorderW: thickness,
		})
		return
	}
	u.lineSlow(x0, y0, x1, y1, thickness, color)
}

func (u *UIBuilder) lineSlow(x0, y0, x1, y1, thickness float32, color uint32) {
	s := u.Scale
	if u.opacityDepth != 0 {
		color = u.applyOpacity(color)
	}
	u.cmds = append(u.cmds, DrawCmd{
		Kind:    cmdLine,
		X:       x0 * s,
		Y:       y0 * s,
		W:       x1 * s,
		H:       y1 * s,
		Color:   color,
		BorderW: thickness * s,
	})
}

// TextSDF emits a GPU Signed-Distance-Field text command (resolution-independent smooth scaling in GLES3).
func (u *UIBuilder) TextSDF(x, y float32, fontID core.FontID, pxSize int, color core.Color, s string) {
	if len(s) == 0 {
		return
	}
	physPx := clampScaledPx(pxSize, u.Scale, 144)
	off := uint32(len(u.textBuf))
	u.textBuf = append(u.textBuf, s...)
	if u.opacityDepth != 0 {
		color = u.applyOpacity(color)
	}
	u.cmds = append(u.cmds, DrawCmd{
		Kind:        cmdTextSDF,
		X:           x * u.Scale,
		Y:           y * u.Scale,
		W:           physPx,
		H:           float32(fontID),
		Color:       color,
		Color2:      off,
		BorderColor: uint32(len(s)),
	})
}

// Shadow draws a single-pass analytical soft SDF drop shadow around the caster box (x,y,w,h).
func (u *UIBuilder) Shadow(x, y, w, h, radius, blur float32, color uint32) {
	if blur < 1 {
		blur = 1
	}
	s := u.Scale
	u.cmds = append(u.cmds, DrawCmd{
		Kind:    cmdShadow,
		X:       x * s,
		Y:       y * s,
		W:       w * s,
		H:       h * s,
		Color:   u.applyOpacity(color),
		Radius:  radius * s,
		BorderW: blur * s,
	})
}

// Glass draws a translucent rounded panel with a top highlight and border.
func (u *UIBuilder) Glass(x, y, w, h float32, tint, sheen, border uint32, radius, borderW float32) {
	s := u.Scale
	if u.opacityDepth != 0 {
		tint = u.applyOpacity(tint)
		sheen = u.applyOpacity(sheen)
		border = u.applyOpacity(border)
	}
	u.cmds = append(u.cmds, DrawCmd{
		Kind:        cmdGlass,
		X:           x * s,
		Y:           y * s,
		W:           w * s,
		H:           h * s,
		Color:       tint,
		Color2:      sheen,
		BorderColor: border,
		Radius:      radius * s,
		BorderW:     borderW * s,
	})
}
