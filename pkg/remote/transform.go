package remote

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// ViewportTransform maps a streamed host DrawCmd buffer (in host physical pixels)
// into a letterboxed fit rectangle inside a client screen (in client physical pixels).
type ViewportTransform struct {
	Scale    float32
	OffX     float32
	OffY     float32
	DstW     float32
	DstH     float32
	SrcScale float32
}

// ComputeFitTransform computes an aspect-preserving fit transform that centers a
// remote frame inside dst (both in physical pixels).
func ComputeFitTransform(src FrameInfo, dst core.Rect) ViewportTransform {
	remoteScale := src.Scale
	if remoteScale < 0.1 {
		remoteScale = 1.0
	}
	srcPhysW := float32(src.Width) * remoteScale
	srcPhysH := float32(src.Height) * remoteScale
	if srcPhysW < 1 || srcPhysH < 1 || dst.W < 1 || dst.H < 1 {
		return ViewportTransform{
			Scale:    1.0,
			OffX:     dst.X,
			OffY:     dst.Y,
			DstW:     dst.W,
			DstH:     dst.H,
			SrcScale: remoteScale,
		}
	}
	fitX := dst.W / srcPhysW
	fitY := dst.H / srcPhysH
	var fit, dstW, dstH float32
	if fitX <= fitY {
		fit = fitX
		dstW = dst.W
		dstH = min(srcPhysH*fit, dst.H)
	} else {
		fit = fitY
		dstW = min(srcPhysW*fit, dst.W)
		dstH = dst.H
	}
	offX := dst.X + (dst.W-dstW)*0.5
	offY := dst.Y + (dst.H-dstH)*0.5
	if offX == 0 {
		offX = 0
	}
	if offY == 0 {
		offY = 0
	}
	return ViewportTransform{
		Scale:    fit,
		OffX:     offX,
		OffY:     offY,
		DstW:     dstW,
		DstH:     dstH,
		SrcScale: remoteScale,
	}
}

// TransformCmds writes a full-screen background clear, clip rect, and scaled copy of src into *dst.
// Reuses *dst slice capacity (0 allocations after warmup).
func (vt ViewportTransform) TransformCmds(dst *[]render.DrawCmd, src []render.DrawCmd, screenW, screenH float32, bgColor uint32) {
	need := len(src) + 3
	if cap(*dst) < need {
		*dst = make([]render.DrawCmd, 0, need)
	}
	out := (*dst)[:0]
	out = append(out,
		render.DrawCmd{
			Kind:   render.CmdRect,
			X:      0,
			Y:      0,
			W:      screenW,
			H:      screenH,
			Color:  bgColor,
			Color2: bgColor,
		},
		render.DrawCmd{
			Kind: render.CmdClipPush,
			X:    vt.OffX,
			Y:    vt.OffY,
			W:    vt.DstW,
			H:    vt.DstH,
		},
	)

	s := vt.Scale
	ox := vt.OffX
	oy := vt.OffY
	for _, c := range src {
		switch c.Kind {
		case render.CmdRect, render.CmdShadow, render.CmdGlass, render.CmdImage, render.CmdClipPush, render.CmdScrollBlit:
			c.X = ox + c.X*s
			c.Y = oy + c.Y*s
			c.W *= s
			c.H *= s
			c.Radius *= s
			c.BorderW *= s
		case render.CmdLine:
			c.X = ox + c.X*s
			c.Y = oy + c.Y*s
			c.W = ox + c.W*s
			c.H = oy + c.H*s
			c.Radius = max(c.Radius*s, 0.75)
		case render.CmdText, render.CmdTextSDF:
			c.X = ox + c.X*s
			c.Y = oy + c.Y*s
			// H carries fontID for text commands and must not be scaled.
			c.W = min(max(c.W*s, 8), 96)
		case render.CmdClipPop:
			// Preserve verbatim.
		}
		out = append(out, c)
	}
	out = append(out, render.DrawCmd{Kind: render.CmdClipPop})
	*dst = out
}

// InverseTouch maps client physical coordinates back to host logical coordinates.
func (vt ViewportTransform) InverseTouch(physX, physY float32) (hostX, hostY int32, inside bool) {
	if vt.Scale <= 0 || vt.SrcScale <= 0 || vt.DstW <= 0 || vt.DstH <= 0 {
		return 0, 0, false
	}
	if physX < vt.OffX || physX > vt.OffX+vt.DstW || physY < vt.OffY || physY > vt.OffY+vt.DstH {
		return 0, 0, false
	}
	inv := 1.0 / (vt.Scale * vt.SrcScale)
	return int32((physX - vt.OffX) * inv), int32((physY - vt.OffY) * inv), true
}
