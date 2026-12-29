//go:build !cgo

package render

import (
	"errors"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

// Backend is a stub handle used when CGO is disabled (for example in pure-Go checks and IDE views).
type Backend struct {
	Name   string
	Detail string
}

func FontInit()                                              {}
func FontShutdown()                                          {}
func FontInfo() string                                       { return "cgo disabled" }
func TextureShutdown()                                       {}
func TextureCreate(w, h int, rgba []byte) uint32             { return 0 }
func TextureUpdate(texID uint32, w, h int, rgba []byte) bool { return false }
func TextureDestroy(texID uint32)                            {}

func DetectOptimalBackend() (string, string) {
	return "headless", "cgo disabled"
}

func Open(opts OpenOptions) (*Backend, error) {
	return nil, errors.New("render.Open: cgo disabled")
}

func (b *Backend) Close()                                      {}
func (b *Backend) FrameReady() bool                            { return true }
func (b *Backend) SetVSync(on bool)                            {}
func (b *Backend) WaitEvents(timeoutMs int)                    {}
func (b *Backend) WindowAction(action core.WindowAction)       {}
func (b *Backend) WindowResize(edges core.ResizeEdge)          {}
func (b *Backend) SetCursor(shape core.CursorShape)            {}
func (b *Backend) SetAppID(appID string)                       {}
func (b *Backend) SetWindowIcon(w, h int, rgba []byte)         {}
func (b *Backend) SetWindowTitle(title string)                 {}
func (b *Backend) SetMinSize(minW, minH int)                   {}
func (b *Backend) SetMaxSize(maxW, maxH int)                   {}
func (b *Backend) SetResizable(resizable bool)                 {}
func (b *Backend) ClipboardSet(s string)                       {}
func (b *Backend) ClipboardGet() string                        { return "" }
func (b *Backend) DndTake() string                             { return "" }
func (b *Backend) SaveScreenshotPPM(path string) error         { return errors.New("cgo disabled") }
func (b *Backend) Poll(out *core.InputSnapshot)                {}
func (b *Backend) Render(u *UIBuilder) FrameStats              { return FrameStats{} }
func (b *Backend) PopupOpen(anchor core.Rect, pw, ph int) bool { return false }
func (b *Backend) PopupClose()                                 {}
func (b *Backend) PopupIsOpen() bool                           { return false }
func (b *Backend) PopupPoll(out *core.InputSnapshot)           {}
func (b *Backend) PopupRender(u *UIBuilder)                    {}
func (b *Backend) SetIMEActive(active bool, caret core.Rect)   {}

func LineHeight(fontID core.FontID, pxSize int, scale float32) float32 {
	if pxSize <= 0 {
		return 14
	}
	return float32(pxSize)
}

func MeasureText(s string, fontID core.FontID, pxSize int, scale float32) (float32, float32) {
	if len(s) == 0 {
		return 0, float32(pxSize)
	}
	return float32(len(s)) * float32(pxSize) * 0.6, float32(pxSize)
}

func MeasureTextBytes(b []byte, fontID core.FontID, pxSize int, scale float32) (float32, float32) {
	if len(b) == 0 {
		return 0, float32(pxSize)
	}
	return float32(len(b)) * float32(pxSize) * 0.6, float32(pxSize)
}
