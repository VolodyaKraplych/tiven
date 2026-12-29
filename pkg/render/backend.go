//go:build cgo

package render

/*
#cgo linux,!android,amd64 CFLAGS: -O3 -msse2 -ffast-math -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable
#cgo linux,!android,!amd64 CFLAGS: -O3 -ffast-math -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable
#cgo linux,!android LDFLAGS: -lm -ldl -lpthread
#cgo windows,amd64 CFLAGS: -O3 -msse2 -ffast-math -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable
#cgo windows,!amd64 CFLAGS: -O3 -ffast-math -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable
#cgo windows LDFLAGS: -lgdi32 -luser32 -lkernel32 -lshell32 -ldwmapi -lm
#cgo darwin CFLAGS: -O3 -ffast-math -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable
#cgo darwin LDFLAGS: -framework Cocoa -framework CoreGraphics -lm -lpthread
#include "csrc/common/ui_common.h"
#include <stdlib.h>
#include <string.h>

static inline uint64_t ui_measure_text_packed(const char* utf8, int len, int font_id, int px_size) {
    float w = 0.0f, h = 0.0f;
    ui_measure_text(utf8, len, font_id, px_size, &w, &h);
    uint32_t wb = 0, hb = 0;
    memcpy(&wb, &w, 4);
    memcpy(&hb, &h, 4);
    return ((uint64_t)hb << 32) | (uint64_t)wb;
}
*/
import "C"

import (
	"fmt"
	"hash/maphash"
	"math"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/VolodyaKraplych/tiven/internal/unsafeutil"
	"github.com/VolodyaKraplych/tiven/pkg/core"
)

// Backend wraps a native C UIBackend handle (wayland-vk, wayland-egl, wayland-shm, x11-shm, headless, win32-gdi, cocoa).
type Backend struct {
	ptr           *C.UIBackend
	Name          string
	Detail        string
	rawIn         *C.UIInputState
	rawPopupIn    *C.UIInputState
	rawStats      *C.UIFrameStats
	clipBuf       [8192]byte
	dndBuf        [8192]byte
	prevDown      bool
	scaleOverride float32

	// Pre-bound closures so Poll() performs 0 heap allocations per frame.
	clipGetFn func() string
	clipSetFn func(string)
	winActFn  func(core.WindowAction)
	winResFn  func(core.ResizeEdge)
}

var (
	fontMu     sync.Mutex
	fontInited atomic.Bool
)

func ensureFontInit() {
	if fontInited.Load() {
		return
	}
	fontMu.Lock()
	if !fontInited.Load() {
		C.ui_font_init()
		fontInited.Store(true)
	}
	fontMu.Unlock()
}

func FontInit() { ensureFontInit() }
func FontShutdown() {
	fontMu.Lock()
	C.ui_font_shutdown()
	fontInited.Store(false)
	measureWriteMu.Lock()
	for i := range measureCache {
		for w := range 2 {
			sl := &measureCache[i].ways[w]
			cur := sl.seq.Load()
			if cur == 0 {
				continue
			}
			sl.seq.Store(cur + 1)
			sl.hash.Store(0)
			sl.meta.Store(0)
			sl.wh.Store(0)
			sl.seq.Store(cur + 2)
		}
		measureVictim[i] = 0
	}
	measureWriteMu.Unlock()
	for f := range lineHeightCache {
		for p := range lineHeightCache[f] {
			lineHeightCache[f][p].Store(0)
		}
	}
	fontMu.Unlock()
}
func FontInfo() string { ensureFontInit(); return C.GoString(C.ui_font_info()) }
func TextureShutdown() { C.ui_texture_shutdown() }

func TextureCreate(w, h int, rgba []byte) uint32 {
	if w <= 0 || h <= 0 || len(rgba) < w*h*4 {
		return 0
	}
	return uint32(C.ui_texture_create(C.int(w), C.int(h), (*C.uint8_t)(unsafe.Pointer(&rgba[0]))))
}

func TextureUpdate(texID uint32, w, h int, rgba []byte) bool {
	if texID == 0 || w <= 0 || h <= 0 || len(rgba) < w*h*4 {
		return false
	}
	return C.ui_texture_update(C.uint32_t(texID), C.int(w), C.int(h), (*C.uint8_t)(unsafe.Pointer(&rgba[0]))) != 0
}

func TextureDestroy(texID uint32) {
	if texID != 0 {
		C.ui_texture_destroy(C.uint32_t(texID))
	}
}

func DetectOptimalBackend() (string, string) {
	var reason [256]C.char
	res := C.ui_detect_optimal_backend(0, &reason[0], C.int(len(reason)))
	return C.GoString(res), C.GoString(&reason[0])
}

// Open creates a native rendering backend using opts with zero-value defaults.
func Open(opts OpenOptions) (*Backend, error) {
	ensureFontInit()
	opts = opts.withDefaults()
	name := opts.Backend
	if name == "auto" {
		name, _ = DetectOptimalBackend()
	}
	cn := C.CString(name)
	ct := C.CString(opts.Title)
	defer C.free(unsafe.Pointer(cn))
	defer C.free(unsafe.Pointer(ct))

	var errBuf [256]C.char
	vs := C.int(0)
	if opts.VSync {
		vs = 1
	}
	res := C.int(0)
	if opts.Resizable {
		res = 1
	}
	ptr := C.ui_open(cn, C.int(opts.Width), C.int(opts.Height), ct, C.int(opts.Threads), vs, C.float(opts.ScaleOverride), C.int(opts.Decor), res, &errBuf[0], C.int(len(errBuf)))
	if ptr == nil {
		return nil, fmt.Errorf("render.Open(%s): %s", name, C.GoString(&errBuf[0]))
	}
	if opts.MinWidth > 0 || opts.MinHeight > 0 {
		C.ui_set_min_size(ptr, C.int(opts.MinWidth), C.int(opts.MinHeight))
	}
	if opts.MaxWidth > 0 || opts.MaxHeight > 0 {
		C.ui_set_max_size(ptr, C.int(opts.MaxWidth), C.int(opts.MaxHeight))
	}
	b := &Backend{
		ptr:           ptr,
		Name:          name,
		Detail:        C.GoString(C.ui_backend_detail(ptr)),
		rawIn:         (*C.UIInputState)(C.calloc(1, C.sizeof_UIInputState)),
		rawPopupIn:    (*C.UIInputState)(C.calloc(1, C.sizeof_UIInputState)),
		rawStats:      (*C.UIFrameStats)(C.calloc(1, C.sizeof_UIFrameStats)),
		scaleOverride: opts.ScaleOverride,
	}
	b.clipGetFn = b.ClipboardGet
	b.clipSetFn = b.ClipboardSet
	b.winActFn = b.WindowAction
	b.winResFn = b.WindowResize
	return b, nil
}

func (b *Backend) Close() {
	if b != nil && b.ptr != nil {
		C.ui_close(b.ptr)
		b.ptr = nil
	}
	if b != nil && b.rawIn != nil {
		C.free(unsafe.Pointer(b.rawIn))
		b.rawIn = nil
	}
	if b != nil && b.rawPopupIn != nil {
		C.free(unsafe.Pointer(b.rawPopupIn))
		b.rawPopupIn = nil
	}
	if b != nil && b.rawStats != nil {
		C.free(unsafe.Pointer(b.rawStats))
		b.rawStats = nil
	}
}

func (b *Backend) FrameReady() bool {
	if b == nil || b.ptr == nil {
		return true
	}
	return C.ui_frame_ready(b.ptr) != 0
}

func (b *Backend) SetVSync(on bool) {
	if b != nil && b.ptr != nil {
		v := C.int(0)
		if on {
			v = 1
		}
		C.ui_set_vsync(b.ptr, v)
	}
}

func (b *Backend) WaitEvents(timeoutMs int) {
	if b != nil && b.ptr != nil {
		C.ui_wait_events(b.ptr, C.int(timeoutMs))
	}
}

func (b *Backend) WindowAction(action core.WindowAction) {
	if b != nil && b.ptr != nil {
		C.ui_window_action(b.ptr, C.int(action))
	}
}

func (b *Backend) WindowResize(edges core.ResizeEdge) {
	if b != nil && b.ptr != nil {
		C.ui_window_resize(b.ptr, C.int(edges))
	}
}

func (b *Backend) SetCursor(shape core.CursorShape) {
	if b != nil && b.ptr != nil {
		C.ui_set_cursor(b.ptr, C.int(shape))
	}
}

func (b *Backend) SetAppID(appID string) {
	if b == nil || b.ptr == nil || appID == "" {
		return
	}
	cs := C.CString(appID)
	defer C.free(unsafe.Pointer(cs))
	C.ui_set_app_id(b.ptr, cs)
}

func (b *Backend) SetWindowIcon(w, h int, rgba []byte) {
	if b == nil || b.ptr == nil || w <= 0 || h <= 0 || len(rgba) < w*h*4 {
		return
	}
	C.ui_set_window_icon(b.ptr, C.int(w), C.int(h), (*C.uint8_t)(unsafe.Pointer(&rgba[0])))
}

func (b *Backend) SetWindowTitle(title string) {
	if b == nil || b.ptr == nil || title == "" {
		return
	}
	cs := C.CString(title)
	defer C.free(unsafe.Pointer(cs))
	C.ui_set_window_title(b.ptr, cs)
}

func (b *Backend) SetMinSize(minW, minH int) {
	if b == nil || b.ptr == nil {
		return
	}
	C.ui_set_min_size(b.ptr, C.int(minW), C.int(minH))
}

func (b *Backend) SetMaxSize(maxW, maxH int) {
	if b == nil || b.ptr == nil {
		return
	}
	C.ui_set_max_size(b.ptr, C.int(maxW), C.int(maxH))
}

func (b *Backend) SetResizable(resizable bool) {
	if b == nil || b.ptr == nil {
		return
	}
	v := C.int(0)
	if resizable {
		v = 1
	}
	C.ui_set_resizable(b.ptr, v)
}

func (b *Backend) ClipboardSet(s string) {
	if b == nil || b.ptr == nil || len(s) == 0 {
		return
	}
	C.ui_clipboard_set(b.ptr, (*C.char)(unsafe.Pointer(unsafeutil.StringDataPtr(s))), C.int(len(s)))
}

func (b *Backend) ClipboardGet() string {
	if b == nil || b.ptr == nil {
		return ""
	}
	n := int(C.ui_clipboard_get(b.ptr, (*C.char)(unsafe.Pointer(&b.clipBuf[0])), C.int(len(b.clipBuf))))
	if n <= 0 {
		return ""
	}
	return string(b.clipBuf[:n])
}

func (b *Backend) DndTake() string {
	if b == nil || b.ptr == nil {
		return ""
	}
	n := int(C.ui_dnd_take(b.ptr, (*C.char)(unsafe.Pointer(&b.dndBuf[0])), C.int(len(b.dndBuf))))
	if n <= 0 {
		return ""
	}
	return string(b.dndBuf[:n])
}

func (b *Backend) SaveScreenshotPPM(path string) error {
	if b == nil || b.ptr == nil {
		return fmt.Errorf("render: backend closed")
	}
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	if C.ui_save_screenshot_ppm(b.ptr, cp) != 0 {
		return fmt.Errorf("render: failed to write PPM screenshot %q", path)
	}
	return nil
}

// Poll fills out in-place with zero heap allocations when no text is typed.
// PrevDown and ScaleOverride are tracked internally by Backend.
func (b *Backend) Poll(out *core.InputSnapshot) {
	if b == nil || b.ptr == nil {
		return
	}
	C.ui_poll(b.ptr, b.rawIn)
	raw := b.rawIn

	sc := float32(raw.scale)
	if b.scaleOverride > 0.1 {
		sc = b.scaleOverride
	}
	if sc <= 0.1 {
		sc = 1.0
	}

	txt := ""
	if raw.text_len > 0 {
		n := min(int(raw.text_len), 32)
		txt = C.GoStringN(&raw.text_utf8[0], C.int(n))
	}
	preedit := ""
	if raw.preedit_len > 0 {
		n := min(int(raw.preedit_len), 128)
		preedit = C.GoStringN(&raw.preedit_utf8[0], C.int(n))
	}

	down := raw.mouse_down != 0
	prev := b.prevDown
	b.prevDown = down

	out.MouseX = int(raw.mouse_x)
	out.MouseY = int(raw.mouse_y)
	out.MouseDown = down
	out.PrevDown = prev
	out.Clicked = raw.clicked != 0
	out.RightClicked = raw.right_clicked != 0
	out.IsCSD = raw.is_csd != 0
	out.IsMaximized = raw.is_maximized != 0
	out.ScrollY = int(raw.scroll_y)
	out.KeyPressed = core.Key(raw.key_pressed)
	out.Mods = core.ModMask(raw.mods)
	out.TextUTF8 = txt
	out.PreeditUTF8 = preedit
	out.Width = int(raw.width)
	out.Height = int(raw.height)
	out.Scale = sc
	out.Resized = raw.resized != 0
	out.ShouldClose = raw.should_close != 0
	out.DndActive = raw.dnd_active != 0
	out.DndX = int(raw.dnd_x)
	out.DndY = int(raw.dnd_y)
	out.DndDropped = raw.dnd_dropped != 0
	out.ClipboardGet = b.clipGetFn
	out.ClipboardSet = b.clipSetFn
	out.WindowAction = b.winActFn
	out.WindowResize = b.winResFn
}

// Render submits the UIBuilder command list to C with zero heap allocations.
func (b *Backend) Render(u *UIBuilder) FrameStats {
	if b == nil || b.ptr == nil || len(u.cmds) == 0 {
		return FrameStats{}
	}
	var cPtr *C.DrawCmd
	cPtr = (*C.DrawCmd)(unsafe.Pointer(&u.cmds[0]))
	var tPtr *C.uint8_t
	if len(u.textBuf) > 0 {
		tPtr = (*C.uint8_t)(unsafe.Pointer(&u.textBuf[0]))
	}
	st := b.rawStats
	C.ui_render(b.ptr, cPtr, C.int(len(u.cmds)), tPtr, C.int(len(u.textBuf)), st)
	return FrameStats{
		RenderMs:        float64(st.render_ms),
		PresentMs:       float64(st.present_ms),
		DirtyTiles:      int(st.dirty_tiles),
		TotalTiles:      int(st.total_tiles),
		ScrollBlitSaved: int(st.scroll_saved_tiles),
		DirtyX:          int(st.dirty_x),
		DirtyY:          int(st.dirty_y),
		DirtyW:          int(st.dirty_w),
		DirtyH:          int(st.dirty_h),
	}
}

// 2-way set-associative atomic-seqlock text measurement cache (0 heap allocs on miss/collision).
type measureSlot struct {
	seq  atomic.Uint64
	hash atomic.Uint64
	meta atomic.Uint64 // (1<<63) | (uint64(length)<<16) | (uint64(physPx)<<8) | uint64(fontID&0xFF)
	wh   atomic.Uint64 // (uint64(math.Float32bits(h))<<32) | uint64(math.Float32bits(w))
}

type measureSet struct {
	ways [2]measureSlot
}

var (
	measureCache    [2048]measureSet // 4096 entries; 64 B per set (1 cache line)
	measureWriteMu  sync.Mutex
	measureVictim   [2048]uint8 // guarded by measureWriteMu
	lineHeightCache [3][97]atomic.Uint32
	measureHashSeed = maphash.MakeSeed()
)

func lookupMeasure(set *measureSet, hval, meta uint64) (float32, float32, bool) {
	for i := range 2 {
		sl := &set.ways[i]
		s1 := sl.seq.Load()
		if s1 == 0 || s1&1 != 0 {
			continue
		}
		if sl.hash.Load() == hval && sl.meta.Load() == meta {
			wh := sl.wh.Load()
			if sl.seq.Load() == s1 {
				return math.Float32frombits(uint32(wh)), math.Float32frombits(uint32(wh >> 32)), true
			}
		}
	}
	return 0, 0, false
}

func storeMeasure(setIdx, hval, meta, packed uint64) {
	measureWriteMu.Lock()
	set := &measureCache[setIdx]
	way := -1
	for i := range 2 {
		if set.ways[i].hash.Load() == hval && set.ways[i].meta.Load() == meta {
			way = i
			break
		}
	}
	if way < 0 {
		for i := range 2 {
			if set.ways[i].meta.Load() == 0 {
				way = i
				break
			}
		}
	}
	if way < 0 {
		way = int(measureVictim[setIdx] & 1)
		measureVictim[setIdx] ^= 1
	}
	sl := &set.ways[way]
	cur := sl.seq.Load()
	sl.seq.Store(cur + 1)
	sl.hash.Store(hval)
	sl.meta.Store(meta)
	sl.wh.Store(packed)
	sl.seq.Store(cur + 2)
	measureWriteMu.Unlock()
}

func scaledPx(pxSize int, scale float32, maxPx int) int {
	var physPx int
	if scale == 1.0 {
		physPx = pxSize
	} else {
		v := float32(pxSize) * scale
		if v > 0 {
			physPx = int(v + 0.5)
		} else {
			physPx = int(v - 0.5)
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

// LineHeight returns the cached logical DIP line height for "AgЇ" with zero heap allocations.
func LineHeight(fontID core.FontID, pxSize int, scale float32) float32 {
	if scale <= 0.1 {
		scale = 1.0
	}
	f := int(fontID)
	if f < 0 || f > 2 {
		f = 0
	}
	physPx := scaledPx(pxSize, scale, 96)
	bits := lineHeightCache[f][physPx].Load()
	if bits != 0 {
		h := math.Float32frombits(bits)
		if scale == 1.0 {
			return h
		}
		return h / scale
	}
	ensureFontInit()
	_, h := MeasureText("AgЇ", core.FontID(f), physPx, 1.0)
	lineHeightCache[f][physPx].Store(math.Float32bits(h))
	if scale == 1.0 {
		return h
	}
	return h / scale
}

// MeasureText returns logical DIP width and height with ZERO heap allocations on cache hits.
func MeasureText(s string, fontID core.FontID, pxSize int, scale float32) (float32, float32) {
	ensureFontInit()
	if scale <= 0.1 {
		scale = 1.0
	}
	n := len(s)
	if n == 0 {
		return 0, float32(pxSize)
	}
	physPx := scaledPx(pxSize, scale, 96)
	hval := maphash.String(measureHashSeed, s)
	meta := (uint64(1) << 63) | (uint64(n) << 16) | (uint64(physPx) << 8) | uint64(fontID&0xFF)
	setIdx := (hval ^ uint64(int(fontID)*31+physPx*131)) & 2047
	if w, h, ok := lookupMeasure(&measureCache[setIdx], hval, meta); ok {
		if scale == 1.0 {
			return w, h
		}
		return w / scale, h / scale
	}
	packed := uint64(C.ui_measure_text_packed((*C.char)(unsafe.Pointer(unsafeutil.StringDataPtr(s))), C.int(n), C.int(fontID), C.int(physPx)))
	w := math.Float32frombits(uint32(packed))
	h := math.Float32frombits(uint32(packed >> 32))
	storeMeasure(setIdx, hval, meta, packed)
	if scale == 1.0 {
		return w, h
	}
	return w / scale, h / scale
}

// MeasureTextBytes measures a byte slice with ZERO heap allocations on cache hits.
func MeasureTextBytes(b []byte, fontID core.FontID, pxSize int, scale float32) (float32, float32) {
	ensureFontInit()
	if scale <= 0.1 {
		scale = 1.0
	}
	n := len(b)
	if n == 0 {
		return 0, float32(pxSize)
	}
	physPx := scaledPx(pxSize, scale, 96)
	hval := maphash.Bytes(measureHashSeed, b)
	meta := (uint64(1) << 63) | (uint64(n) << 16) | (uint64(physPx) << 8) | uint64(fontID&0xFF)
	setIdx := (hval ^ uint64(int(fontID)*31+physPx*131)) & 2047
	if w, h, ok := lookupMeasure(&measureCache[setIdx], hval, meta); ok {
		if scale == 1.0 {
			return w, h
		}
		return w / scale, h / scale
	}
	packed := uint64(C.ui_measure_text_packed((*C.char)(unsafe.Pointer(&b[0])), C.int(n), C.int(fontID), C.int(physPx)))
	w := math.Float32frombits(uint32(packed))
	h := math.Float32frombits(uint32(packed >> 32))
	storeMeasure(setIdx, hval, meta, packed)
	if scale == 1.0 {
		return w, h
	}
	return w / scale, h / scale
}

// Native Wayland xdg_popup (OS Popover Extending Outside Main Window)

func (b *Backend) PopupOpen(anchor core.Rect, popupW, popupH int) bool {
	if b == nil || b.ptr == nil {
		return false
	}
	return C.ui_popup_open(b.ptr, C.int(anchor.X), C.int(anchor.Y), C.int(anchor.W), C.int(anchor.H), C.int(popupW), C.int(popupH)) != 0
}

func (b *Backend) PopupClose() {
	if b != nil && b.ptr != nil {
		C.ui_popup_close(b.ptr)
	}
}

func (b *Backend) PopupIsOpen() bool {
	if b == nil || b.ptr == nil {
		return false
	}
	return C.ui_popup_is_open(b.ptr) != 0
}

func (b *Backend) PopupPoll(out *core.InputSnapshot) {
	if b == nil || b.ptr == nil || out == nil {
		return
	}
	raw := b.rawPopupIn
	if raw == nil {
		return
	}
	C.ui_popup_poll(b.ptr, raw)
	sc := float32(raw.scale)
	if sc <= 0.1 {
		sc = 1.0
	}
	out.MouseX = int(raw.mouse_x)
	out.MouseY = int(raw.mouse_y)
	out.MouseDown = raw.mouse_down != 0
	out.Clicked = raw.clicked != 0
	out.RightClicked = raw.right_clicked != 0
	out.Width = int(raw.width)
	out.Height = int(raw.height)
	out.Scale = sc
	out.ShouldClose = raw.should_close != 0
}

func (b *Backend) PopupRender(u *UIBuilder) {
	if b == nil || b.ptr == nil || len(u.cmds) == 0 {
		return
	}
	cPtr := (*C.DrawCmd)(unsafe.Pointer(&u.cmds[0]))
	var tPtr *C.uint8_t
	if len(u.textBuf) > 0 {
		tPtr = (*C.uint8_t)(unsafe.Pointer(&u.textBuf[0]))
	}
	C.ui_popup_render(b.ptr, cPtr, C.int(len(u.cmds)), tPtr, C.int(len(u.textBuf)))
}

func (b *Backend) SetIMEActive(active bool, caret core.Rect) {
	if b == nil || b.ptr == nil {
		return
	}
	act := C.int(0)
	if active {
		act = 1
	}
	C.ui_ime_set_active(b.ptr, act, C.int(caret.X), C.int(caret.Y), C.int(caret.W), C.int(caret.H))
}
