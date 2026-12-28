package ui

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func TestInputTriggersRedrawOnResize(t *testing.T) {
	in := core.InputSnapshot{Width: 1280, Height: 720, Resized: true}
	if !inputTriggersRedraw(&in) {
		t.Fatal("expected inputTriggersRedraw to return true when in.Resized is true")
	}
	idle := core.InputSnapshot{Width: 1280, Height: 720}
	if inputTriggersRedraw(&idle) {
		t.Fatal("expected idle input snapshot not to trigger redraw")
	}
}

func TestSSDContentRectHasZeroTopOffset(t *testing.T) {
	c := &Context{Width: 1024, Height: 720, Top: 0}
	r := c.ContentRect(16)
	if r.Y != 16 || r.H != 688 {
		t.Fatalf("SSD ContentRect(16) got Y=%.1f H=%.1f, want Y=16 H=688", r.Y, r.H)
	}
	csd := &Context{Width: 1024, Height: 720, Top: 36}
	rc := csd.ContentRect(16)
	if rc.Y != 52 || rc.H != 652 {
		t.Fatalf("CSD ContentRect(16) got Y=%.1f H=%.1f, want Y=52 H=652", rc.Y, rc.H)
	}
}
