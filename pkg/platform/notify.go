//go:build linux && !android && cgo

package platform

/*
#cgo LDFLAGS: -ldl
#include "notify_linux.h"
#include <stdlib.h>
*/
import "C"
import "unsafe"

// SendNotificationAsync dispatches a native Linux desktop notification via org.freedesktop.Notifications
// asynchronously so it never stalls the UI render loop. Calls onDone(id, err) if provided.
func SendNotificationAsync(n Notification, onDone func(id uint32, err error)) {
	go func() {
		id, err := SendNotification(n)
		if onDone != nil {
			onDone(id, err)
		}
	}()
}

// SendNotification sends a native desktop notification synchronously and returns the daemon ID.
func SendNotification(n Notification) (uint32, error) {
	cApp := C.CString(n.AppName)
	cIcon := C.CString(n.Icon)
	cSum := C.CString(n.Summary)
	cBody := C.CString(n.Body)
	defer C.free(unsafe.Pointer(cApp))
	defer C.free(unsafe.Pointer(cIcon))
	defer C.free(unsafe.Pointer(cSum))
	defer C.free(unsafe.Pointer(cBody))

	id := uint32(C.ui_notify_send(
		cApp,
		C.uint32_t(n.ReplacesID),
		cIcon,
		cSum,
		cBody,
		C.int(n.Urgency),
		C.int(n.timeoutMs()),
	))
	if id == 0 {
		return 0, ErrUnsupported
	}
	return id, nil
}
