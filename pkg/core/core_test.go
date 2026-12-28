package core

import (
	"math"
	"testing"
)

func TestFlexLayout(t *testing.T) {
	arena := NewFlexArena(16)
	root := arena.Row(10, PadAll(10)).WithAlign(AlignStretch)
	c1 := arena.Box(100, 0, 0)
	c2 := arena.Box(0, 0, 1)
	c3 := arena.Box(0, 0, 2)
	root.Add(c1, c2, c3)

	root.Layout(0, 0, 440, 80)

	r1 := c1.Rect
	r2 := c2.Rect
	r3 := c3.Rect

	// Inner width = 440 - 20 = 420; gaps = 20; remaining after c1(100) = 300 -> c2=100, c3=200
	if math.Abs(float64(r1.X-10)) > 0.1 || math.Abs(float64(r1.W-100)) > 0.1 || math.Abs(float64(r1.H-60)) > 0.1 {
		t.Fatalf("unexpected c1 rect: %+v", r1)
	}
	if math.Abs(float64(r2.X-120)) > 0.1 || math.Abs(float64(r2.W-100)) > 0.1 {
		t.Fatalf("unexpected c2 rect: %+v", r2)
	}
	if math.Abs(float64(r3.X-230)) > 0.1 || math.Abs(float64(r3.W-200)) > 0.1 {
		t.Fatalf("unexpected c3 rect: %+v", r3)
	}
}

func TestStrBufZeroAlloc(t *testing.T) {
	sb := NewStrBuf(128)
	got := sb.Reset().Str("fps=").Float32(60.5, 1).Byte(' ').Int(42).StringUnsafe()
	if got != "fps=60.5 42" {
		t.Fatalf("unexpected StrBuf output: %q", got)
	}
	allocs := testing.AllocsPerRun(200, func() {
		_ = sb.Reset().Str("fps=").Float32(60.5, 1).Byte(' ').Int(42).StringUnsafe()
	})
	if allocs != 0 {
		t.Fatalf("StrBuf allocated %.2f times/run, expected 0", allocs)
	}
}

func TestFocusManager(t *testing.T) {
	fm := &FocusManager{}
	var in InputSnapshot
	fm.BeginFrame(&in, false)
	fm.Register("a")
	fm.Register("b")
	fm.Register("c")
	fm.EndFrame()

	// Tab -> "a"
	in.KeyPressed = KeyTab
	fm.BeginFrame(&in, false)
	if !fm.IsFocused("a") {
		t.Fatalf("expected 'a' focused on first Tab, got %q", fm.CurrentID)
	}
	fm.Register("a")
	fm.Register("b")
	fm.Register("c")
	fm.EndFrame()

	// Tab -> "b"
	fm.BeginFrame(&in, false)
	if !fm.IsFocused("b") {
		t.Fatalf("expected 'b' focused on second Tab, got %q", fm.CurrentID)
	}
	fm.Register("a")
	fm.Register("b")
	fm.Register("c")
	fm.EndFrame()

	// Shift+Tab -> "a"
	in.Mods = ModShift
	fm.BeginFrame(&in, false)
	if !fm.IsFocused("a") {
		t.Fatalf("expected 'a' focused on Shift+Tab, got %q", fm.CurrentID)
	}
	fm.Register("a")
	fm.Register("b")
	fm.Register("c")
	fm.EndFrame()

	// Esc clears KeyNavActive
	in.Mods = 0
	in.KeyPressed = KeyEsc
	fm.BeginFrame(&in, false)
	if fm.KeyNavActive {
		t.Fatalf("expected KeyNavActive=false after Esc")
	}
}

func TestSpringConvergence(t *testing.T) {
	sp := NewSpring(0, 320, 28)
	sp.Target = 1.0
	settled := false
	for range 240 {
		if !sp.Step(1.0 / 60.0) {
			settled = true
			break
		}
	}
	if !settled {
		t.Fatalf("spring did not settle within 240 frames: value=%f vel=%f", sp.Pos, sp.Vel)
	}
	if math.Abs(float64(sp.Pos-1.0)) > 0.01 {
		t.Fatalf("spring converged to %f, expected 1.0", sp.Pos)
	}
}

func TestTweenAndAnimFloatEasingAndReducedMotion(t *testing.T) {
	if got := EaseOutCubic(0); got != 0 {
		t.Fatalf("EaseOutCubic(0)=%f", got)
	}
	if got := EaseOutCubic(1); got != 1 {
		t.Fatalf("EaseOutCubic(1)=%f", got)
	}
	if got := EaseInOutCubic(0.5); math.Abs(float64(got-0.5)) > 1e-5 {
		t.Fatalf("EaseInOutCubic(0.5)=%f, want 0.5", got)
	}
	if got := EaseOutBack(0.75); got <= 1.0 {
		t.Fatalf("EaseOutBack(0.75)=%f, expected slight overshoot > 1.0", got)
	}
	if got := EaseOutBack(1); got != 1 {
		t.Fatalf("EaseOutBack(1)=%f, want 1", got)
	}

	tw := NewTween(10, 110, 0.2, EaseOutCubicKind)
	val, active := tw.Step(0.05, false)
	if !active || val <= 10 || val >= 110 {
		t.Fatalf("unexpected mid-tween state: val=%f active=%v", val, active)
	}
	// Large dt is clamped to 0.05s so animations never teleport across a stall.
	val, active = tw.Step(0.3, false)
	if !active || tw.Elapsed != 0.1 || val <= 10 || val >= 110 {
		t.Fatalf("expected clamped 0.05s step to reach elapsed=0.1, got elapsed=%f val=%f active=%v", tw.Elapsed, val, active)
	}
	for range 3 {
		val, active = tw.Step(0.05, false)
	}
	if active || val != 110 {
		t.Fatalf("expected finished tween at 110, got val=%f active=%v", val, active)
	}

	// ReducedMotion snaps immediately without extra frames.
	tw.Start(0, 50, 0.5, EaseInOutCubicKind)
	val, active = tw.Step(0.016, true)
	if active || val != 50 {
		t.Fatalf("expected reduced-motion snap to 50, got val=%f active=%v", val, active)
	}

	var af AnimFloat
	af.AnimateTo(20, 0.13, EaseOutCubicKind)
	if af.Active || af.Value() != 20 {
		t.Fatalf("first AnimateTo on zero AnimFloat must snap to 20, got val=%f active=%v", af.Value(), af.Active)
	}
	af.AnimateTo(120, 0.13, EaseOutCubicKind)
	v, act := af.Step(0.05, false)
	if !act || v <= 20 || v >= 120 {
		t.Fatalf("expected AnimFloat mid-slide, got val=%f active=%v", v, act)
	}
	v, act = af.Step(0.016, true)
	if act || v != 120 {
		t.Fatalf("expected AnimFloat reduced-motion snap to 120, got val=%f active=%v", v, act)
	}
}

func TestLerpAndLerpColor(t *testing.T) {
	if got := Lerp(10, 20, 0.25); math.Abs(float64(got-12.5)) > 1e-5 {
		t.Fatalf("Lerp=%f, want 12.5", got)
	}
	mid := LerpColor(0x00000000, 0xFFFFFFFF, 0.5)
	if mid != 0x80808080 {
		t.Fatalf("LerpColor midpoint = 0x%08X, want 0x80808080", mid)
	}
}
