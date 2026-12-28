//go:build linux && !android && cgo

package platform

/*
#cgo LDFLAGS: -ldl
#include "tray_linux.h"
#include <stdlib.h>
*/
import "C"
import (
	"sync"
	"unsafe"
)

// Tray owns a native Linux StatusNotifierItem system tray registration.
type Tray struct {
	mu     sync.Mutex
	closed bool
}

// OpenTray registers a native OS system tray icon. Call Close() when done.
func OpenTray(opts TrayOptions) (*Tray, error) {
	ca := C.CString(opts.AppID)
	ct := C.CString(opts.Title)
	cp := C.CString(opts.Tooltip)
	defer C.free(unsafe.Pointer(ca))
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cp))
	if C.tray_linux_init(ca, ct, cp) == 0 {
		return nil, ErrUnsupported
	}
	return &Tray{}, nil
}

// Close unregisters the tray icon. Calling Close multiple times is safe.
func (t *Tray) Close() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	t.closed = true
	C.tray_linux_shutdown()
	return nil
}

// Active reports whether the tray registration is currently live.
func (t *Tray) Active() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		return false
	}
	return C.tray_linux_is_active() != 0
}

// PollEvent returns the next pending tray event without blocking.
func (t *Tray) PollEvent() TrayEvent {
	if t == nil {
		return TrayEvtNone
	}
	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		return TrayEvtNone
	}
	switch C.tray_linux_poll_event() {
	case C.TRAY_EVT_ACTIVATE:
		return TrayEvtActivate
	case C.TRAY_EVT_PALETTE:
		return TrayEvtPalette
	case C.TRAY_EVT_THEME:
		return TrayEvtTheme
	case C.TRAY_EVT_TOAST:
		return TrayEvtToast
	case C.TRAY_EVT_QUIT:
		return TrayEvtQuit
	default:
		return TrayEvtNone
	}
}

// Status returns a short diagnostic description of the tray backend state.
func (t *Tray) Status() string {
	if t == nil {
		return "inactive"
	}
	return C.GoString(C.tray_linux_status())
}

// SetTooltip pushes a live tooltip/title update to the OS tray (NewToolTip + NewTitle).
func (t *Tray) SetTooltip(title, subtitle string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		return
	}
	ct := C.CString(title)
	cs := C.CString(subtitle)
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cs))
	C.tray_set_tooltip(ct, cs)
}

// SetStatus emits org.kde.StatusNotifierItem.NewStatus ("Active", "NeedsAttention", "Passive").
func (t *Tray) SetStatus(status string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		return
	}
	cs := C.CString(status)
	defer C.free(unsafe.Pointer(cs))
	C.tray_set_status(cs)
}
