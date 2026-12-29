//go:build cgo

package render

/*
#cgo CFLAGS: -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable
#cgo LDFLAGS: -lm
#include "csrc/wayland/wl_state.h"
*/
import "C"

type wlStateSnapshot struct {
	geomW, geomH  int
	width, height int
	minW, minH    int
	maxW, maxH    int
	resizable     bool
	savedNormalW  int
	savedNormalH  int
	isMaximized   bool
	isFullscreen  bool
	isTiled       bool
	isCSD         bool
	contentTop    int
	physW, physH  int
}

type wlStateHarness struct {
	st C.WlWindowState
}

func newWlStateHarness(w, h, minW, minH, decorMode int, scaleOverride float32) *wlStateHarness {
	hnd := &wlStateHarness{}
	C.wl_state_init(&hnd.st, C.int(w), C.int(h), C.int(minW), C.int(minH), C.int(decorMode), C.float(scaleOverride))
	return hnd
}

func (h *wlStateHarness) configure(w, ht int32, states ...uint32) wlStateSnapshot {
	var stPtr *C.uint32_t
	var cStates []C.uint32_t
	if len(states) > 0 {
		cStates = make([]C.uint32_t, len(states))
		for i, s := range states {
			cStates[i] = C.uint32_t(s)
		}
		stPtr = &cStates[0]
	}
	C.wl_state_on_toplevel_configure(&h.st, C.int32_t(w), C.int32_t(ht), stPtr, C.size_t(len(states)))
	var gw, gh C.int
	C.wl_state_on_surface_configure(&h.st, &gw, &gh)
	return h.snap(int(gw), int(gh))
}

func (h *wlStateHarness) setDecor(mode uint32) wlStateSnapshot {
	C.wl_state_on_decor_configure(&h.st, C.uint32_t(mode))
	return h.snap(int(h.st.width), int(h.st.height))
}

func (h *wlStateHarness) setScale(scale120 uint32, scale float32) {
	h.st.scale120 = C.uint32_t(scale120)
	h.st.scale = C.float(scale)
}

func (h *wlStateHarness) setMaxSize(maxW, maxH int) {
	C.wl_state_set_max_size(&h.st, C.int(maxW), C.int(maxH))
}

func (h *wlStateHarness) setResizable(resizable bool) {
	v := C.int(0)
	if resizable {
		v = 1
	}
	C.wl_state_set_resizable(&h.st, v)
}

func (h *wlStateHarness) snap(gw, gh int) wlStateSnapshot {
	var pw, ph C.int
	C.wl_state_phys_dims(&h.st, &pw, &ph)
	return wlStateSnapshot{
		geomW:        gw,
		geomH:        gh,
		width:        int(h.st.width),
		height:       int(h.st.height),
		minW:         int(h.st.min_w),
		minH:         int(h.st.min_h),
		maxW:         int(h.st.max_w),
		maxH:         int(h.st.max_h),
		resizable:    h.st.resizable != 0,
		savedNormalW: int(h.st.saved_normal_w),
		savedNormalH: int(h.st.saved_normal_h),
		isMaximized:  h.st.is_maximized != 0,
		isFullscreen: h.st.is_fullscreen != 0,
		isTiled:      h.st.is_tiled != 0,
		isCSD:        h.st.is_csd != 0,
		contentTop:   int(C.wl_state_content_top(&h.st, 36)),
		physW:        int(pw),
		physH:        int(ph),
	}
}
