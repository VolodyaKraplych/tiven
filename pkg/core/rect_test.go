package core

import "testing"

func TestRectInsetAndCuts(t *testing.T) {
	base := Rect{X: 10, Y: 20, W: 200, H: 100}

	if got := base.Inset(10); got != (Rect{X: 20, Y: 30, W: 180, H: 80}) {
		t.Fatalf("Inset(10) = %+v", got)
	}
	if got := base.InsetXY(150, 80); got != (Rect{X: 110, Y: 70, W: 0, H: 0}) {
		t.Fatalf("InsetXY clamp = %+v", got)
	}
	if got := base.Inset(-5); got != (Rect{X: 5, Y: 15, W: 210, H: 110}) {
		t.Fatalf("Inset(-5) = %+v", got)
	}

	top, rest := base.CutTop(30, 8)
	if top != (Rect{X: 10, Y: 20, W: 200, H: 30}) || rest != (Rect{X: 10, Y: 58, W: 200, H: 62}) {
		t.Fatalf("CutTop = %+v, %+v", top, rest)
	}

	bot, rest := base.CutBottom(25, 5)
	if bot != (Rect{X: 10, Y: 95, W: 200, H: 25}) || rest != (Rect{X: 10, Y: 20, W: 200, H: 70}) {
		t.Fatalf("CutBottom = %+v, %+v", bot, rest)
	}

	left, rest := base.CutLeft(60, 10)
	if left != (Rect{X: 10, Y: 20, W: 60, H: 100}) || rest != (Rect{X: 80, Y: 20, W: 130, H: 100}) {
		t.Fatalf("CutLeft = %+v, %+v", left, rest)
	}

	right, rest := base.CutRight(40, 12)
	if right != (Rect{X: 170, Y: 20, W: 40, H: 100}) || rest != (Rect{X: 10, Y: 20, W: 148, H: 100}) {
		t.Fatalf("CutRight = %+v, %+v", right, rest)
	}

	l, r := base.SplitX(0.25, 20)
	if l != (Rect{X: 10, Y: 20, W: 45, H: 100}) || r != (Rect{X: 75, Y: 20, W: 135, H: 100}) {
		t.Fatalf("SplitX = %+v, %+v", l, r)
	}

	tp, bt := base.SplitY(0.5, 10)
	if tp != (Rect{X: 10, Y: 20, W: 200, H: 45}) || bt != (Rect{X: 10, Y: 75, W: 200, H: 45}) {
		t.Fatalf("SplitY = %+v, %+v", tp, bt)
	}
}

func TestRectEdgeCases(t *testing.T) {
	small := Rect{X: 5, Y: 8, W: 10, H: 6}

	// Oversized cuts clamp to container size and leave empty rest.
	top, rest := small.CutTop(50, 4)
	if top != small || rest.W != 10 || rest.H != 0 || rest.Y != small.Y+small.H {
		t.Fatalf("oversized CutTop = %+v, %+v", top, rest)
	}
	bot, rest := small.CutBottom(50, 4)
	if bot != small || rest.W != 10 || rest.H != 0 || rest.Y != small.Y {
		t.Fatalf("oversized CutBottom = %+v, %+v", bot, rest)
	}
	left, rest := small.CutLeft(50, 4)
	if left != small || rest.W != 0 || rest.H != 6 || rest.X != small.X+small.W {
		t.Fatalf("oversized CutLeft = %+v, %+v", left, rest)
	}
	right, rest := small.CutRight(50, 4)
	if right != small || rest.W != 0 || rest.H != 6 || rest.X != small.X {
		t.Fatalf("oversized CutRight = %+v, %+v", right, rest)
	}

	// Cut fits but gap exceeds remaining space.
	top, rest = small.CutTop(4, 10)
	if top.H != 4 || rest.H != 0 || rest.Y != small.Y+small.H {
		t.Fatalf("gap overflow CutTop = %+v, %+v", top, rest)
	}
	left, rest = small.CutLeft(4, 20)
	if left.W != 4 || rest.W != 0 || rest.X != small.X+small.W {
		t.Fatalf("gap overflow CutLeft = %+v, %+v", left, rest)
	}

	// Negative cut and negative gap clamp to 0.
	top, rest = small.CutTop(-5, -3)
	if top.H != 0 || rest != small {
		t.Fatalf("negative CutTop = %+v, %+v", top, rest)
	}
	bot, rest = small.CutBottom(-5, -3)
	if bot.H != 0 || rest != small {
		t.Fatalf("negative CutBottom = %+v, %+v", bot, rest)
	}
	left, rest = small.CutLeft(-5, -3)
	if left.W != 0 || rest != small {
		t.Fatalf("negative CutLeft = %+v, %+v", left, rest)
	}
	right, rest = small.CutRight(-5, -3)
	if right.W != 0 || rest != small {
		t.Fatalf("negative CutRight = %+v, %+v", right, rest)
	}

	// SplitX / SplitY clamp ratio and oversized gap.
	l, r := small.SplitX(-0.5, 50)
	if l.W != 0 || r.W != 0 || r.X != small.X+small.W {
		t.Fatalf("oversized gap SplitX = %+v, %+v", l, r)
	}
	l, r = small.SplitX(2.0, -4)
	if l != small || r.W != 0 {
		t.Fatalf("ratio>1 SplitX = %+v, %+v", l, r)
	}
	tp, bt := small.SplitY(-1.0, 50)
	if tp.H != 0 || bt.H != 0 || bt.Y != small.Y+small.H {
		t.Fatalf("oversized gap SplitY = %+v, %+v", tp, bt)
	}
	tp, bt = small.SplitY(1.5, -2)
	if tp != small || bt.H != 0 {
		t.Fatalf("ratio>1 SplitY = %+v, %+v", tp, bt)
	}
}

var benchRectSink Rect

func BenchmarkRectLayout(b *testing.B) {
	root := Rect{X: 0, Y: 0, W: 1280, H: 720}
	b.ReportAllocs()
	for b.Loop() {
		area := root.Inset(16)
		hdr, body := area.CutTop(44, 12)
		foot, body := body.CutBottom(52, 12)
		side, main := body.CutLeft(220, 14)
		right, mid := main.CutRight(260, 14)
		l, r := mid.SplitX(0.45, 10)
		tp, bt := r.SplitY(0.5, 10)
		benchRectSink = Rect{X: hdr.X + foot.X + side.X + right.X + l.X + tp.X + bt.X, W: bt.W, H: bt.H}
	}
}
