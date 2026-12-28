//go:build linux && !android && cgo

package platform

/*
#cgo LDFLAGS: -ldl
#include "a11y_linux.h"
#include <stdlib.h>
*/
import "C"
import "unsafe"

func A11yInit(appName string) bool {
	cs := C.CString(appName)
	defer C.free(unsafe.Pointer(cs))
	return C.a11y_init(cs) != 0
}

func A11yShutdown() {
	C.a11y_shutdown()
}

func A11yIsActive() bool {
	return C.a11y_is_active() != 0
}

func A11yStatus() string {
	return C.GoString(C.a11y_status())
}

func A11yAnnounceFocus(role, name string) {
	if !A11yIsActive() {
		return
	}
	cr := C.CString(role)
	cn := C.CString(name)
	defer C.free(unsafe.Pointer(cr))
	defer C.free(unsafe.Pointer(cn))
	C.a11y_announce_focus(cr, cn)
}
