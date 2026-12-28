//go:build !linux || android || !cgo

package platform

// Cross-platform stubs for non-Linux / CGO-disabled builds.

// Tray is a no-op stub handle when native tray integration is unavailable.
type Tray struct{}

func OpenTray(opts TrayOptions) (*Tray, error)    { return nil, ErrUnsupported }
func (t *Tray) Close() error                      { return nil }
func (t *Tray) Active() bool                      { return false }
func (t *Tray) PollEvent() TrayEvent              { return TrayEvtNone }
func (t *Tray) Status() string                    { return "native Win32/macOS mode" }
func (t *Tray) SetTooltip(title, subtitle string) {}
func (t *Tray) SetStatus(status string)           {}

func SendNotification(n Notification) (uint32, error) {
	return 0, ErrUnsupported
}

func SendNotificationAsync(n Notification, onDone func(id uint32, err error)) {
	if onDone != nil {
		go onDone(0, ErrUnsupported)
	}
}
