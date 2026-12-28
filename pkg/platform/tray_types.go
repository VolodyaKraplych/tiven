package platform

import "errors"

// ErrUnsupported is returned when a platform integration is unavailable on the current OS/build.
var ErrUnsupported = errors.New("platform: feature unavailable")

// TrayEvent represents an action triggered from the OS system tray menu or icon.
type TrayEvent int

const (
	TrayEvtNone     TrayEvent = 0
	TrayEvtActivate TrayEvent = 1
	TrayEvtPalette  TrayEvent = 2
	TrayEvtTheme    TrayEvent = 3
	TrayEvtToast    TrayEvent = 4
	TrayEvtQuit     TrayEvent = 5
)

// TrayOptions configures a native OS system tray icon.
type TrayOptions struct {
	AppID   string
	Title   string
	Tooltip string
}
