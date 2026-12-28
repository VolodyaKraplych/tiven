//go:build android && cgo

package render

/*
#cgo android,arm64 CFLAGS: -O3 -march=armv8-a+simd -ffast-math -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable
#cgo android,!arm64 CFLAGS: -O3 -ffast-math -Wall -Wextra -Wno-unused-parameter -Wno-unused-variable
#cgo android LDFLAGS: -lEGL -lGLESv3 -landroid -llog -lm -ldl
#include <android/native_window.h>
#include "csrc/common/ui_common.h"

typedef struct AndroidBackend AndroidBackend;
AndroidBackend* android_backend_attach(ANativeWindow* win, float density, int threads);
int             android_backend_set_gpu(AndroidBackend* a, int want_gpu);
int             android_backend_is_gpu(AndroidBackend* a);
double          android_backend_last_frame_ms(AndroidBackend* a);
void            android_backend_touch(AndroidBackend* a, int action, float px, float py, int scroll_delta);
void            android_backend_key(AndroidBackend* a, int key_code, uint32_t unicode_ch);
void            android_backend_text_utf8(AndroidBackend* a, const char* utf8, int len);
void            android_backend_set_insets(AndroidBackend* a, int top_px, int bottom_px, int ime_px);
void            android_backend_get_insets_dp(AndroidBackend* a, float* top_dp, float* bottom_dp, float* ime_dp);
void            android_backend_poll(AndroidBackend* a, UIInputState* out);
void            android_backend_render(AndroidBackend* a, const DrawCmd* cmds, int cmd_count,
                                       const uint8_t* text_buf, int text_len, UIFrameStats* out_stats);
void            android_backend_close(AndroidBackend* a);
const char*     android_backend_detail(AndroidBackend* a);
*/
import "C"
import (
	"unsafe"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

type AndroidSurface struct {
	ptr *C.AndroidBackend
}

func AttachAndroidWindow(nativeWindow unsafe.Pointer, density float32, threads int) *AndroidSurface {
	p := C.android_backend_attach((*C.ANativeWindow)(nativeWindow), C.float(density), C.int(threads))
	if p == nil {
		return nil
	}
	return &AndroidSurface{ptr: p}
}

func (a *AndroidSurface) SetGPU(wantGPU bool) bool {
	if a == nil || a.ptr == nil {
		return false
	}
	v := C.int(0)
	if wantGPU {
		v = 1
	}
	return C.android_backend_set_gpu(a.ptr, v) != 0
}

func (a *AndroidSurface) IsGPU() bool {
	if a == nil || a.ptr == nil {
		return false
	}
	return C.android_backend_is_gpu(a.ptr) != 0
}

func (a *AndroidSurface) LastFrameMs() float64 {
	if a == nil || a.ptr == nil {
		return 0
	}
	return float64(C.android_backend_last_frame_ms(a.ptr))
}

func (a *AndroidSurface) Touch(action int, px, py float32, scrollDelta int) {
	if a == nil || a.ptr == nil {
		return
	}
	C.android_backend_touch(a.ptr, C.int(action), C.float(px), C.float(py), C.int(scrollDelta))
}

func (a *AndroidSurface) Key(keyCode int, ch uint32) {
	if a == nil || a.ptr == nil {
		return
	}
	C.android_backend_key(a.ptr, C.int(keyCode), C.uint32_t(ch))
}

func (a *AndroidSurface) TextUTF8(ptr unsafe.Pointer, length int) {
	if a == nil || a.ptr == nil || ptr == nil || length <= 0 {
		return
	}
	C.android_backend_text_utf8(a.ptr, (*C.char)(ptr), C.int(length))
}

func (a *AndroidSurface) SetInsets(topPx, bottomPx, imePx int) {
	if a == nil || a.ptr == nil {
		return
	}
	C.android_backend_set_insets(a.ptr, C.int(topPx), C.int(bottomPx), C.int(imePx))
}

func (a *AndroidSurface) InsetsDp() (top, bottom, ime float32) {
	if a == nil || a.ptr == nil {
		return 0, 0, 0
	}
	var t, b, im C.float
	C.android_backend_get_insets_dp(a.ptr, &t, &b, &im)
	return float32(t), float32(b), float32(im)
}

func (a *AndroidSurface) Poll() core.InputSnapshot {
	var st C.UIInputState
	if a != nil && a.ptr != nil {
		C.android_backend_poll(a.ptr, &st)
	}
	txt := ""
	if st.text_len > 0 {
		txt = C.GoStringN(&st.text_utf8[0], st.text_len)
	}
	return core.InputSnapshot{
		KeyPressed:   core.Key(st.key_pressed),
		Mods:         core.ModMask(st.mods),
		TextUTF8:     txt,
		MouseX:       int(st.mouse_x),
		MouseY:       int(st.mouse_y),
		MouseDown:    st.mouse_down != 0,
		Clicked:      st.clicked != 0,
		RightClicked: st.right_clicked != 0,
		ScrollY:      int(st.scroll_y),
		Width:        int(st.width),
		Height:       int(st.height),
		Scale:        float32(st.scale),
		Resized:      st.resized != 0,
		ShouldClose:  st.should_close != 0,
	}
}

func (a *AndroidSurface) Render(u *UIBuilder) {
	if a == nil || a.ptr == nil || u == nil {
		return
	}
	var cmdsPtr *C.DrawCmd
	if len(u.cmds) > 0 {
		cmdsPtr = (*C.DrawCmd)(unsafe.Pointer(&u.cmds[0]))
	}
	var txtPtr *C.uint8_t
	if len(u.textBuf) > 0 {
		txtPtr = (*C.uint8_t)(unsafe.Pointer(&u.textBuf[0]))
	}
	var stats C.UIFrameStats
	C.android_backend_render(a.ptr, cmdsPtr, C.int(len(u.cmds)), txtPtr, C.int(len(u.textBuf)), &stats)
}

func (a *AndroidSurface) Detail() string {
	if a == nil || a.ptr == nil {
		return ""
	}
	return C.GoString(C.android_backend_detail(a.ptr))
}

func (a *AndroidSurface) Close() {
	if a != nil && a.ptr != nil {
		C.android_backend_close(a.ptr)
		a.ptr = nil
	}
}
