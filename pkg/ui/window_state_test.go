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

func TestResolveOpenOptions(t *testing.T) {
	def := resolveOpenOptions(Config{}, "headless")
	if def.Width != 900 || def.Height != 600 || !def.Resizable {
		t.Fatalf("zero Config got %dx%d resizable=%v, want 900x600 resizable=true", def.Width, def.Height, def.Resizable)
	}
	if def.MinWidth != 0 || def.MinHeight != 0 || def.MaxWidth != 0 || def.MaxHeight != 0 {
		t.Fatalf("zero Config expected unconstrained min/max, got min=%dx%d max=%dx%d",
			def.MinWidth, def.MinHeight, def.MaxWidth, def.MaxHeight)
	}

	fixed := resolveOpenOptions(Config{Width: 640, Height: 480, FixedSize: true, MinWidth: 100, MaxWidth: 1200}, "headless")
	if fixed.Resizable {
		t.Fatal("FixedSize=true must set Resizable=false")
	}
	if fixed.MinWidth != 640 || fixed.MaxWidth != 640 || fixed.MinHeight != 480 || fixed.MaxHeight != 480 {
		t.Fatalf("FixedSize bounds got min=%dx%d max=%dx%d, want 640x480",
			fixed.MinWidth, fixed.MinHeight, fixed.MaxWidth, fixed.MaxHeight)
	}

	bounded := resolveOpenOptions(Config{
		Width:     800,
		Height:    600,
		MinWidth:  400,
		MinHeight: 300,
		MaxWidth:  1200,
		MaxHeight: 900,
	}, "headless")
	if !bounded.Resizable || bounded.MinWidth != 400 || bounded.MinHeight != 300 || bounded.MaxWidth != 1200 || bounded.MaxHeight != 900 {
		t.Fatalf("bounded options mismatch: %+v", bounded)
	}

	clamped := resolveOpenOptions(Config{
		Width:     800,
		Height:    600,
		MinWidth:  900,
		MaxWidth:  500,
		MinHeight: 700,
		MaxHeight: 400,
	}, "headless")
	if clamped.MaxWidth != 900 || clamped.MaxHeight != 700 {
		t.Fatalf("expected max clamped to min (900x700), got %dx%d", clamped.MaxWidth, clamped.MaxHeight)
	}
}
