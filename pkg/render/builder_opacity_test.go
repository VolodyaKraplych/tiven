package render

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func TestUIBuilderOpacityStack(t *testing.T) {
	u := NewUIBuilder(1.0)
	if u.Opacity() != 1.0 {
		t.Fatalf("initial Opacity = %f, want 1.0", u.Opacity())
	}

	u.Reset(1.0)
	u.PushOpacity(0.5)
	u.Rect(0, 0, 10, 10, 0xFFFFFFFF, 0x00000000, 0x80112233, 0, 1)
	u.PushOpacity(0.5)
	u.Text(0, 0, core.FontSans, 12, 0xFFFFFFFF, "fade")
	u.PopOpacity()
	if u.Opacity() != 0.5 {
		t.Fatalf("after pop expected 0.5, got %f", u.Opacity())
	}
	u.PopOpacity()
	u.PopOpacity() // underflow safe
	if u.Opacity() != 1.0 {
		t.Fatalf("after pop to root expected 1.0, got %f", u.Opacity())
	}

	cmds := u.Cmds()
	if got := cmds[0].Color >> 24; got != 128 {
		t.Fatalf("rect alpha = %d, want 128", got)
	}
	if cmds[0].Color2 != 0x00000000 {
		t.Fatalf("transparent Color2 altered: 0x%08X", cmds[0].Color2)
	}
	if got := cmds[0].BorderColor >> 24; got != 64 {
		t.Fatalf("border alpha = %d, want 64", got)
	}
	if got := cmds[1].Color >> 24; got != 64 {
		t.Fatalf("nested text alpha = %d, want 64", got)
	}

	// Deeper than 8 must safely clamp stack restore and keep 0 allocs.
	for range 12 {
		u.PushOpacity(0.9)
	}
	for range 12 {
		u.PopOpacity()
	}
	if u.Opacity() != 1.0 {
		t.Fatalf("after overflow/unwind expected 1.0, got %f", u.Opacity())
	}

	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		u.PushOpacity(0.5)
		u.Rect(0, 0, 10, 10, 0xFFFFFFFF, 0xFFFFFFFF, 0, 0, 0)
		u.PopOpacity()
	})
	if allocs != 0 {
		t.Fatalf("PushOpacity/PopOpacity allocated %.2f times/run", allocs)
	}
}
