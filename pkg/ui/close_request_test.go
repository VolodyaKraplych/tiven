package ui

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

func TestCloseRequestInterceptionAndQuit(t *testing.T) {
	closed := false
	ctx := &Context{
		closeSelf: func() { closed = true },
	}

	// nil OnCloseRequest allows close.
	if !ctx.RequestClose() || !closed {
		t.Fatal("expected nil OnCloseRequest to allow close")
	}

	// OnCloseRequest returning false blocks close and schedules redraw.
	closed = false
	ctx.animating = false
	calls := 0
	ctx.SetOnCloseRequest(func() bool {
		calls++
		return false
	})
	if ctx.RequestClose() || closed {
		t.Fatal("expected OnCloseRequest=false to block close")
	}
	if calls != 1 || !ctx.IsAnimating() {
		t.Fatalf("expected 1 call and redraw requested, got calls=%d animating=%v", calls, ctx.IsAnimating())
	}

	// Quit and Close bypass OnCloseRequest unconditionally.
	ctx.Quit()
	if !closed {
		t.Fatal("expected Quit to bypass OnCloseRequest")
	}
	closed = false
	ctx.Close()
	if !closed {
		t.Fatal("expected Close to bypass OnCloseRequest")
	}

	// SetOnCloseRequest toggling to true allows close.
	closed = false
	allow := false
	ctx.SetOnCloseRequest(func() bool { return allow })
	if ctx.RequestClose() || closed {
		t.Fatal("expected close blocked while allow=false")
	}
	allow = true
	if !ctx.RequestClose() || !closed {
		t.Fatal("expected close allowed once allow=true")
	}
}

func TestWindowBarCloseRoutingAndSetCloseDisabled(t *testing.T) {
	closed := false
	intercepted := 0
	allow := false
	wb := &widgets.WindowBar{Title: "App"}
	in := &core.InputSnapshot{IsCSD: true, Scale: 1.0}
	ctx := &Context{
		Input:     in,
		winBar:    wb,
		closeSelf: func() { closed = true },
		onCloseRequest: func() bool {
			intercepted++
			return allow
		},
	}
	in.WindowAction = func(a core.WindowAction) {
		if a == core.WinClose {
			ctx.RequestClose()
		}
	}

	// Close click position at 800 DIP width (closeR: x=756..794, y=5..31).
	in.MouseX, in.MouseY, in.Clicked = 775, 18, true

	// Disabled close button blocks click before OnCloseRequest is called.
	ctx.SetCloseDisabled(true)
	if !wb.CloseDisabled {
		t.Fatal("expected SetCloseDisabled(true) to update winBar")
	}
	wb.Update(800, in)
	if intercepted != 0 || closed {
		t.Fatalf("CloseDisabled click must not call OnCloseRequest or close (intercepted=%d closed=%v)", intercepted, closed)
	}

	// Enabled close button routes through RequestClose() and honors OnCloseRequest.
	ctx.SetCloseDisabled(false)
	wb.Update(800, in)
	if intercepted != 1 || closed {
		t.Fatalf("expected OnCloseRequest=false to block close (intercepted=%d closed=%v)", intercepted, closed)
	}
	allow = true
	wb.Update(800, in)
	if intercepted != 2 || !closed {
		t.Fatalf("expected OnCloseRequest=true to allow close (intercepted=%d closed=%v)", intercepted, closed)
	}
}

func TestRunHeadlessOnCloseRequestKeepsLoopAliveThenExits(t *testing.T) {
	frames := 0
	intercepted := 0
	cfg := Config{
		Title:         "close-test",
		Backend:       "headless",
		Width:         320,
		Height:        200,
		ReducedMotion: true,
		OnCloseRequest: func() bool {
			intercepted++
			return intercepted >= 2
		},
	}
	err := Run(cfg, func(c *Context) {
		frames++
		switch frames {
		case 1:
			// First user close request must be intercepted; loop must continue to frame 2.
			if c.RequestClose() {
				t.Error("expected frame 1 RequestClose to be blocked")
			}
		case 2:
			// Second request returns true and exits the loop.
			if !c.RequestClose() {
				t.Error("expected frame 2 RequestClose to be allowed")
			}
		}
	})
	if err != nil {
		t.Fatalf("ui.Run failed: %v", err)
	}
	if frames != 2 || intercepted != 2 {
		t.Fatalf("expected 2 frames and 2 close interceptions, got frames=%d intercepted=%d", frames, intercepted)
	}
}

func TestTextInputBlinkIdleWakeInterval(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	ti := NewTextInput("Name", 13)
	in := &core.InputSnapshot{Width: 400, Height: 200, Scale: 1.0}
	ctx := &Context{
		Builder:   render.NewUIBuilder(1.0),
		Input:     in,
		Theme:     core.ResolveTheme(nil),
		Width:     400,
		Height:    200,
		Scale:     1.0,
		deltaTime: 0.016,
	}

	// Unfocused TextInput sets no wake timer.
	ctx.TextInput(Rect{X: 10, Y: 10, W: 200, H: 36}, ti)
	if ctx.nextWakeMs != 0 || ctx.IsAnimating() {
		t.Fatalf("unfocused TextInput expected idle wake=0 animating=false, got wake=%d animating=%v", ctx.nextWakeMs, ctx.IsAnimating())
	}

	// Focused TextInput wakes only on blink interval (~530ms), never every 16ms frame.
	ti.Focused = true
	ctx.nextWakeMs = 0
	ctx.animating = false
	ctx.TextInput(Rect{X: 10, Y: 10, W: 200, H: 36}, ti)
	if ctx.IsAnimating() {
		t.Fatal("focused idle TextInput must not set ctx.animating=true")
	}
	if ctx.nextWakeMs < 16 || ctx.nextWakeMs > 530 {
		t.Fatalf("unexpected NextBlinkMs wake interval: %d", ctx.nextWakeMs)
	}
	if got := effectiveWaitMs(250, 480); got != 250 {
		t.Fatalf("effectiveWaitMs(250, 480) = %d, want 250", got)
	}
	if got := effectiveWaitMs(250, 120); got != 120 {
		t.Fatalf("effectiveWaitMs(250, 120) = %d, want 120", got)
	}
	if got := effectiveWaitMs(16, 120); got != 16 {
		t.Fatalf("effectiveWaitMs(16, 120) = %d, want 16", got)
	}
}
