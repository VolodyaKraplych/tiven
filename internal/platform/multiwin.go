package platform

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// DialogOptions configures a secondary native window opened by MultiWindowManager.
type DialogOptions struct {
	ID             string
	Title          string
	MainBackend    string
	Width          int
	Height         int
	Threads        int
	VSync          bool
	FixedSize      bool
	ScaleOverride  float32
	Decor          core.DecorMode
	OnUpdate       func(w *SecondaryWindow, in *core.InputSnapshot) (redraw bool)
	OnDraw         func(w *SecondaryWindow, u *render.UIBuilder, in *core.InputSnapshot)
	OnCloseRequest func() bool
	OnClose        func(w *SecondaryWindow)
}

// SecondaryWindow represents an independent native OS window (popover, inspector, or dialog)
// managed alongside the main window in the same event loop.
type SecondaryWindow struct {
	ID             string
	Title          string
	Backend        *render.Backend
	Builder        *render.UIBuilder
	Input          core.InputSnapshot
	Width          int
	Height         int
	Open           bool
	OnUpdate       func(w *SecondaryWindow, in *core.InputSnapshot) (redraw bool)
	OnDraw         func(w *SecondaryWindow, u *render.UIBuilder, in *core.InputSnapshot)
	OnCloseRequest func() bool
	OnClose        func(w *SecondaryWindow)
}

// MultiWindowManager coordinates any number of secondary native Wayland/X11 windows
// without blocking the main window's frame pacing.
type MultiWindowManager struct {
	Windows []*SecondaryWindow
}

func NewMultiWindowManager() *MultiWindowManager {
	return &MultiWindowManager{}
}

// OpenDialog opens a lightweight native secondary window (prefers wayland-shm / x11-shm
// for ~2 MB RAM and <15 ms startup, or headless when MainBackend == "headless").
func (m *MultiWindowManager) OpenDialog(opts DialogOptions) (*SecondaryWindow, error) {
	for _, existing := range m.Windows {
		if existing.ID == opts.ID && existing.Open {
			return existing, nil
		}
	}

	bname := "wayland-shm"
	switch opts.MainBackend {
	case "x11-shm", "headless", "win32-gdi", "win32", "cocoa", "macos":
		bname = opts.MainBackend
	}
	threads := opts.Threads
	if threads <= 0 {
		threads = 2
	}
	b, err := render.Open(render.OpenOptions{
		Backend:       bname,
		Width:         opts.Width,
		Height:        opts.Height,
		Title:         opts.Title,
		Threads:       threads,
		VSync:         opts.VSync,
		Resizable:     !opts.FixedSize,
		ScaleOverride: opts.ScaleOverride,
		Decor:         opts.Decor,
	})
	if err != nil && bname == "wayland-shm" {
		b, err = render.Open(render.OpenOptions{
			Backend:       "x11-shm",
			Width:         opts.Width,
			Height:        opts.Height,
			Title:         opts.Title,
			Threads:       threads,
			VSync:         opts.VSync,
			Resizable:     !opts.FixedSize,
			ScaleOverride: opts.ScaleOverride,
			Decor:         opts.Decor,
		})
	}
	if err != nil {
		return nil, err
	}

	sw := &SecondaryWindow{
		ID:             opts.ID,
		Title:          opts.Title,
		Backend:        b,
		Builder:        render.NewUIBuilder(1.0),
		Width:          opts.Width,
		Height:         opts.Height,
		Open:           true,
		OnUpdate:       opts.OnUpdate,
		OnDraw:         opts.OnDraw,
		OnCloseRequest: opts.OnCloseRequest,
		OnClose:        opts.OnClose,
	}
	m.Windows = append(m.Windows, sw)
	sw.Step(true)
	return sw, nil
}

// Step polls input and renders the secondary window if needed. Returns false if the window closed.
func (sw *SecondaryWindow) Step(forceRedraw bool) bool {
	if !sw.Open || sw.Backend == nil {
		return false
	}
	sw.Backend.Poll(&sw.Input)

	if sw.Input.Width > 0 && sw.Input.Height > 0 {
		sw.Width = sw.Input.Width
		sw.Height = sw.Input.Height
	}
	redraw := forceRedraw
	if sw.Input.ShouldClose {
		sw.Input.ShouldClose = false
		if sw.OnCloseRequest == nil || sw.OnCloseRequest() {
			sw.Close()
			return false
		}
		redraw = true
	}
	if sw.Input.KeyPressed == core.KeyEsc {
		sw.Close()
		return false
	}

	redraw = redraw || sw.Input.Resized || sw.Input.Clicked || sw.Input.RightClicked ||
		sw.Input.ScrollY != 0 || sw.Input.KeyPressed != 0 || sw.Input.TextUTF8 != ""
	if sw.OnUpdate != nil && sw.OnUpdate(sw, &sw.Input) {
		redraw = true
	}
	if !sw.Open {
		return false
	}
	if redraw && sw.OnDraw != nil {
		sw.Builder.Reset(sw.Input.EffectiveScale())
		sw.OnDraw(sw, sw.Builder, &sw.Input)
		sw.Backend.Render(sw.Builder)
	}
	return true
}

func (sw *SecondaryWindow) Close() {
	if !sw.Open {
		return
	}
	sw.Open = false
	if sw.Backend != nil {
		sw.Backend.Close()
		sw.Backend = nil
	}
	if sw.OnClose != nil {
		sw.OnClose(sw)
	}
}

// StepAll advances all active secondary windows and prunes closed ones.
func (m *MultiWindowManager) StepAll(forceRedraw bool) {
	if len(m.Windows) == 0 {
		return
	}
	n := len(m.Windows)
	for i := 0; i < n; i++ {
		m.Windows[i].Step(forceRedraw)
	}
	alive := m.Windows[:0]
	for _, sw := range m.Windows {
		if sw.Open {
			alive = append(alive, sw)
		}
	}
	clear(m.Windows[len(alive):])
	m.Windows = alive
}

// CloseAll cleanly closes every secondary window on app shutdown.
func (m *MultiWindowManager) CloseAll() {
	for _, sw := range m.Windows {
		sw.Close()
	}
	m.Windows = m.Windows[:0]
}

func (m *MultiWindowManager) Count() int {
	return len(m.Windows)
}
