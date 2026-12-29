package render

import (
	"runtime"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

// OpenOptions configures a native window/backend opened via render.Open.
// Zero values receive sensible defaults (auto backend, 900x600, "tiven", up to 8 threads, DecorAuto).
type OpenOptions struct {
	Backend       string
	Width         int
	Height        int
	MinWidth      int
	MinHeight     int
	MaxWidth      int
	MaxHeight     int
	Title         string
	Threads       int
	VSync         bool
	Resizable     bool
	ScaleOverride float32
	Decor         core.DecorMode
}

// DefaultOpenOptions returns OpenOptions with recommended interactive defaults.
func DefaultOpenOptions() OpenOptions {
	return OpenOptions{
		Backend:   "auto",
		Width:     900,
		Height:    600,
		Title:     "tiven",
		Threads:   min(runtime.NumCPU(), 8),
		VSync:     true,
		Resizable: true,
		Decor:     core.DecorAuto,
	}
}

func (o OpenOptions) withDefaults() OpenOptions {
	if o.Backend == "" {
		o.Backend = "auto"
	}
	if o.Width <= 0 {
		o.Width = 900
	}
	if o.Height <= 0 {
		o.Height = 600
	}
	if o.Title == "" {
		o.Title = "tiven"
	}
	if o.Threads <= 0 {
		o.Threads = min(runtime.NumCPU(), 8)
	}
	return o
}

// CmdKind identifies a DrawCmd operation matching UI_CMD_* in csrc/common/ui_common.h.
type CmdKind int32

const (
	CmdRect       CmdKind = 0
	CmdText       CmdKind = 1
	CmdClipPush   CmdKind = 2
	CmdClipPop    CmdKind = 3
	CmdScrollBlit CmdKind = 4
	CmdImage      CmdKind = 5
	CmdLine       CmdKind = 6
	CmdTextSDF    CmdKind = 7
	CmdShadow     CmdKind = 8
	CmdGlass      CmdKind = 9
)

// String returns a static human-readable label for k.
func (k CmdKind) String() string {
	switch k {
	case CmdRect:
		return "RECT"
	case CmdText:
		return "TEXT"
	case CmdClipPush:
		return "CLIP_PUSH"
	case CmdClipPop:
		return "CLIP_POP"
	case CmdScrollBlit:
		return "SCROLL_BLIT"
	case CmdImage:
		return "IMAGE"
	case CmdLine:
		return "LINE"
	case CmdTextSDF:
		return "TEXT_SDF"
	case CmdShadow:
		return "SHADOW"
	case CmdGlass:
		return "GLASS"
	default:
		return "UNKNOWN"
	}
}

// DrawCmd mirrors C DrawCmd in ui_common.h (strictly 40 bytes, pointer-free "noscan" struct).
type DrawCmd struct {
	Kind        CmdKind
	X, Y, W, H  float32
	Color       uint32
	Color2      uint32
	BorderColor uint32
	Radius      float32
	BorderW     float32
}

// FrameStats holds per-frame render & present timings returned by the native backend.
type FrameStats struct {
	RenderMs        float64
	PresentMs       float64
	DirtyTiles      int
	TotalTiles      int
	ScrollBlitSaved int
	DirtyX          int
	DirtyY          int
	DirtyW          int
	DirtyH          int
}
