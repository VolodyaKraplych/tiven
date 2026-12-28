package widgets

import (
	"math"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func TestScrollViewThumbDragSyncsTargetAndNeverSnapsBack(t *testing.T) {
	sv := NewScrollView()
	sv.ContentHeight = 1200
	view := core.Rect{X: 0, Y: 0, W: 300, H: 200}

	// Simulate an active smooth scroll targeting far down the list.
	sv.OffsetY = 100
	sv.TargetY = 800
	sv.Clamp(view.H)

	barX := view.X + view.W - sv.ScrollbarW - 4
	trackY := view.Y + 6
	trackH := view.H - 12
	thumbH := max(trackH*(view.H/sv.ContentHeight), 28)
	usable := trackH - thumbH
	maxO := sv.ContentHeight - view.H
	thumbY := trackY + (sv.OffsetY/maxO)*usable

	// Press on thumb.
	in := &core.InputSnapshot{
		MouseX:    int(barX + sv.ScrollbarW*0.5),
		MouseY:    int(thumbY + thumbH*0.5),
		MouseDown: true,
		PrevDown:  false,
	}
	sv.Update(view, in, 1.0)
	if !sv.dragBar {
		t.Fatal("expected thumb press to start dragBar")
	}
	if sv.TargetY != sv.OffsetY {
		t.Fatalf("expected thumb press to sync TargetY (%.2f) with OffsetY (%.2f)", sv.TargetY, sv.OffsetY)
	}

	// Drag thumb downward by 50 px.
	in.PrevDown = true
	in.MouseY += 50
	sv.Update(view, in, 1.0)
	dragged := sv.OffsetY
	if dragged <= 150 {
		t.Fatalf("expected drag downward to move OffsetY > 150, got %.2f", dragged)
	}
	if sv.TargetY != dragged {
		t.Fatalf("expected TargetY (%.2f) to equal OffsetY (%.2f) during drag", sv.TargetY, dragged)
	}

	// Release mouse button.
	in.MouseDown = false
	sv.Update(view, in, 1.0)
	if sv.dragBar {
		t.Fatal("expected dragBar to clear on release")
	}
	if sv.TargetY != dragged || sv.OffsetY != dragged {
		t.Fatalf("expected TargetY and OffsetY to stay at %.2f on release, got target=%.2f offset=%.2f", dragged, sv.TargetY, sv.OffsetY)
	}

	// Run 20 smooth animation frames and verify zero snap-back.
	for range 20 {
		sv.StepAnimMode(view.H, 0.016, false)
	}
	if math.Abs(float64(sv.OffsetY-dragged)) > 0.01 {
		t.Fatalf("OffsetY snapped back after drag release: got %.2f, want %.2f", sv.OffsetY, dragged)
	}
}

func TestScrollViewTrackClickJumpsAndSyncsTarget(t *testing.T) {
	sv := NewScrollView()
	sv.ContentHeight = 1200
	view := core.Rect{X: 0, Y: 0, W: 300, H: 200}

	sv.OffsetY = 0
	sv.TargetY = 900

	barX := view.X + view.W - sv.ScrollbarW - 4
	clickY := view.Y + 140 // well below top thumb

	// Click track outside thumb.
	in := &core.InputSnapshot{
		MouseX:    int(barX + sv.ScrollbarW*0.5),
		MouseY:    int(clickY),
		MouseDown: true,
		PrevDown:  false,
	}
	sv.Update(view, in, 1.0)
	jumped := sv.OffsetY
	if jumped <= 300 || jumped >= 900 {
		t.Fatalf("expected track click to jump between 300 and 900, got %.2f", jumped)
	}
	if sv.TargetY != jumped {
		t.Fatalf("expected track click to sync TargetY (%.2f) with OffsetY (%.2f)", sv.TargetY, jumped)
	}

	// Release mouse button and run 20 smooth animation frames.
	in.PrevDown = true
	in.MouseDown = false
	sv.Update(view, in, 1.0)
	for range 20 {
		sv.StepAnimMode(view.H, 0.016, false)
	}
	if math.Abs(float64(sv.OffsetY-jumped)) > 0.01 {
		t.Fatalf("OffsetY snapped back after track click release: got %.2f, want %.2f", sv.OffsetY, jumped)
	}
}
