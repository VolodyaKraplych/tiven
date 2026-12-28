//go:build !linux || android || !cgo

package platform

func A11yInit(appName string) bool        { return false }
func A11yShutdown()                       {}
func A11yIsActive() bool                  { return false }
func A11yAnnounceFocus(role, name string) {}
func A11yStatus() string                  { return "native Win32/macOS mode" }
