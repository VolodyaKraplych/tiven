package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestStepListNavigationAndZeroAlloc(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	sl := NewStepList("One", "Two", "Three")
	sl.Clickable = true
	sl.SetActive(1)
	if sl.Items[0].State != StepDone || sl.Items[1].State != StepActive || sl.Items[2].State != StepPending {
		t.Fatalf("unexpected step states after SetActive(1): %+v", sl.Items)
	}

	r := core.Rect{X: 0, Y: 0, W: 200, H: 120}
	// Clicking done step 0 returns 0
	in := core.InputSnapshot{MouseX: 40, MouseY: 14, Clicked: true}
	idx, _ := sl.Update(r, &in)
	if idx != 0 {
		t.Fatalf("expected click on step 0 to return 0, got %d", idx)
	}
	// Clicking pending step 2 is ignored when AllowJumpForward is false
	in = core.InputSnapshot{MouseX: 40, MouseY: int(sl.RowHeight*2 + 10), Clicked: true}
	idx, _ = sl.Update(r, &in)
	if idx != -1 {
		t.Fatalf("expected click on pending step 2 to be ignored, got %d", idx)
	}

	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	sl.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).AccentFill)
	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		sl.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).AccentFill)
	})
	if allocs != 0 {
		t.Fatalf("StepList.Draw allocated %.2f times/run, expected 0", allocs)
	}
}

func TestStepListSmoothSlideAndReducedMotion(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	sl := NewStepList("One", "Two", "Three", "Four")
	sl.SetActive(0)
	if sl.StepAnim(0.016, false) {
		t.Fatal("expected settled StepList at step 0")
	}

	sl.SetActive(3)
	if !sl.StepAnim(0.04, false) {
		t.Fatal("expected active 130ms slide after SetActive(3)")
	}
	mid := sl.activeY.Value()
	if mid <= 0 || mid >= float32(3)*sl.rowH() {
		t.Fatalf("expected intermediate slide Y between 0 and %f, got %f", float32(3)*sl.rowH(), mid)
	}
	// Advance past 130ms -> settles at exact target row.
	if sl.StepAnim(0.05, false) && sl.StepAnim(0.05, false) {
		t.Fatalf("expected StepList slide to finish within ~140ms, activeY=%f", sl.activeY.Value())
	}
	if sl.activeY.Value() != float32(3)*sl.rowH() {
		t.Fatalf("expected final slide Y=%f, got %f", float32(3)*sl.rowH(), sl.activeY.Value())
	}

	// ReducedMotion snaps immediately without extra frames.
	sl.SetActive(1)
	if sl.StepAnim(0.016, true) {
		t.Fatal("expected ReducedMotion to stop immediately")
	}
	if sl.activeY.Value() != float32(1)*sl.rowH() {
		t.Fatalf("expected ReducedMotion snap Y=%f, got %f", float32(1)*sl.rowH(), sl.activeY.Value())
	}
}
