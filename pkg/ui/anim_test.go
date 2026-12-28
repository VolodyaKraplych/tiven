package ui

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

func TestContextAnimHelpersAndFrameWaitMs(t *testing.T) {
	ctx := &Context{
		Builder:   render.NewUIBuilder(1.0),
		deltaTime: 0.016,
	}
	tw := core.NewTween(0, 100, 0.1, core.EaseOutCubicKind)
	v := ctx.StepTween(&tw)
	if !ctx.IsAnimating() || v <= 0 || v >= 100 {
		t.Fatalf("expected active tween frame request, got v=%f animating=%v", v, ctx.IsAnimating())
	}

	ctx.animating = false
	ctx.ReducedMotion = true
	v = ctx.StepTween(&tw)
	if ctx.IsAnimating() || v != 100 {
		t.Fatalf("expected reduced-motion instant snap, got v=%f animating=%v", v, ctx.IsAnimating())
	}

	ctx.PushOpacity(0.5)
	ctx.Builder.Rect(0, 0, 10, 10, 0xFFFFFFFF, 0xFFFFFFFF, 0, 0, 0)
	ctx.PopOpacity()
	if got := ctx.Builder.Cmds()[0].Color >> 24; got != 128 {
		t.Fatalf("expected opacity 0.5 -> alpha 128, got %d", got)
	}

	// Event-driven loop pacing: idle sleeps deeply, animating paces ~60 FPS.
	if w := frameWaitMs(false, false, true, false, 0, 0, 0, 0.5); w < 100 {
		t.Fatalf("expected long idle wait (>=100ms), got %dms", w)
	}
	if w := frameWaitMs(true, false, true, false, 4, 64, 0.5, 2.0); w != 14 {
		t.Fatalf("expected ~14ms animating wait for 2ms frame, got %dms", w)
	}
	if w := frameWaitMs(true, true, false, false, 0, 0, 0, 1.0); w != 4 {
		t.Fatalf("expected 4ms wait when vsync frame not ready, got %dms", w)
	}

	sv := widgets.NewScrollView()
	sv.ContentHeight = 1000
	sv.TargetY = 120
	if !sv.StepAnimMode(200, 0.016, false) || sv.OffsetY <= 0 || sv.OffsetY >= 120 {
		t.Fatalf("expected smooth ScrollView interpolation, got offset=%f", sv.OffsetY)
	}
	// Remaining < 0.5px snaps cleanly and returns false on next step.
	sv.OffsetY = 119.6
	if !sv.StepAnimMode(200, 0.016, false) || sv.OffsetY != 120 {
		t.Fatalf("expected final <0.5px snap to 120, got offset=%f", sv.OffsetY)
	}
	if sv.StepAnimMode(200, 0.016, false) {
		t.Fatal("expected settled ScrollView to return false")
	}
	// ReducedMotion snaps in one step.
	sv.TargetY = 300
	if !sv.StepAnimMode(200, 0.016, true) || sv.OffsetY != 300 {
		t.Fatalf("expected reduced-motion ScrollView snap to 300, got offset=%f", sv.OffsetY)
	}
	if sv.StepAnimMode(200, 0.016, true) {
		t.Fatal("expected settled reduced-motion ScrollView to return false")
	}
}

func TestInputTriggersRedrawAndFrameWaitPacing(t *testing.T) {
	idle := &core.InputSnapshot{}
	if inputTriggersRedraw(idle) {
		t.Fatal("expected idle input not to trigger redraw")
	}
	cases := []struct {
		name string
		in   core.InputSnapshot
	}{
		{"clicked", core.InputSnapshot{Clicked: true}},
		{"right_clicked", core.InputSnapshot{RightClicked: true}},
		{"mouse_press_edge", core.InputSnapshot{MouseDown: true, PrevDown: false}},
		{"mouse_release_edge", core.InputSnapshot{MouseDown: false, PrevDown: true}},
		{"key_pressed", core.InputSnapshot{KeyPressed: core.KeyEnter}},
		{"text_utf8", core.InputSnapshot{TextUTF8: "a"}},
		{"scroll_y", core.InputSnapshot{ScrollY: -24}},
	}
	for _, tc := range cases {
		if !inputTriggersRedraw(&tc.in) {
			t.Errorf("%s: expected inputTriggersRedraw=true", tc.name)
		}
	}

	pacing := []struct {
		elapsed float64
		want    int
	}{
		{0.0, 16},
		{4.2, 11},
		{10.5, 5},
		{16.0, 1},
		{25.0, 1},
	}
	for _, tc := range pacing {
		if got := frameWaitMs(true, false, true, false, 4, 64, 0.5, tc.elapsed); got != tc.want {
			t.Errorf("frameWaitMs(elapsed=%.1f) = %d, want %d", tc.elapsed, got, tc.want)
		}
	}
	if got := frameWaitMs(false, false, true, false, 0, 0, 0, 0); got != 250 {
		t.Errorf("idle frameWaitMs = %d, want 250", got)
	}
}

func TestImmediateControlsDrawUpdatedStateSameFrame(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	in := &core.InputSnapshot{}
	ctx := &Context{
		Builder:       render.NewUIBuilder(1.0),
		Input:         in,
		Theme:         core.ResolveTheme(nil),
		Accent:        core.ResolveTheme(nil).Accent,
		Width:         400,
		Height:        300,
		Scale:         1.0,
		deltaTime:     0.016,
		ReducedMotion: true,
	}

	// Checkbox updates before Draw on the click frame.
	cb := NewCheckbox("Accept", false)
	cbRect := core.Rect{X: 10, Y: 10, W: 140, H: 24}
	in.MouseX, in.MouseY, in.Clicked = 20, 22, true
	ctx.Builder.Reset(1.0)
	if !ctx.Checkbox(cbRect, cb) || !cb.Checked {
		t.Fatal("expected Checkbox to toggle on click frame")
	}
	foundCheckedBox := false
	for _, cmd := range ctx.Builder.Cmds() {
		if cmd.Color == ctx.Accent {
			foundCheckedBox = true
			break
		}
	}
	if !foundCheckedBox {
		t.Fatalf("expected Checkbox draw commands to reflect checked accent 0x%X on same frame", ctx.Accent)
	}

	// RadioGroup updates before Draw on the click frame.
	rg := NewRadioGroup([]string{"A", "B"}, 0)
	rgRect := core.Rect{X: 10, Y: 50, W: 140, H: 60}
	in.MouseX, in.MouseY, in.Clicked = 25, 95, true
	ctx.Builder.Reset(1.0)
	if !ctx.RadioGroup("rg", rgRect, rg) || rg.Selected != 1 {
		t.Fatalf("expected RadioGroup to select index 1 on click frame, got %d", rg.Selected)
	}
	foundDot := false
	for _, cmd := range ctx.Builder.Cmds() {
		if cmd.Color == ctx.Accent && cmd.W > 4 && cmd.W < 12 && cmd.Y > 80 {
			foundDot = true
			break
		}
	}
	if !foundDot {
		t.Fatal("expected RadioGroup selected dot to render at index 1 on same click frame")
	}

	// Segmented updates before Draw on the click frame.
	sc := NewSegmentedControl([]string{"One", "Two"}, 0)
	scRect := core.Rect{X: 10, Y: 130, W: 200, H: 36}
	in.MouseX, in.MouseY, in.Clicked = 160, 148, true
	ctx.Builder.Reset(1.0)
	if !ctx.Segmented("sc", scRect, sc) || sc.Selected != 1 {
		t.Fatalf("expected Segmented to select index 1 on click frame, got %d", sc.Selected)
	}
	foundPill := false
	for _, cmd := range ctx.Builder.Cmds() {
		if cmd.X > 100 && cmd.Y >= 132 && cmd.Y <= 135 && cmd.W > 80 && cmd.H > 20 {
			foundPill = true
			break
		}
	}
	if !foundPill {
		t.Fatal("expected Segmented active pill to render at index 1 on same click frame")
	}
}
