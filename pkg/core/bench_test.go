package core

import "testing"

func BenchmarkFlexLayout(b *testing.B) {
	arena := NewFlexArena(32)
	b.ReportAllocs()
	for b.Loop() {
		arena.Reset()
		root := arena.Col(8, PadAll(12)).WithAlign(AlignStretch)
		hdr := arena.Row(8, PadAll(0)).WithAlign(AlignCenter)
		hdr.Height = 40
		hdr.Add(arena.Box(120, 32, 0), arena.Box(0, 32, 1), arena.Box(96, 32, 0))
		body := arena.Row(12, PadAll(0)).WithAlign(AlignStretch)
		body.FlexGrow = 1
		body.Add(arena.Box(220, 0, 0), arena.Box(0, 0, 1))
		root.Add(hdr, body)
		root.Layout(0, 0, 1040, 660)
	}
}

func BenchmarkStrBufFormat(b *testing.B) {
	sb := NewStrBuf(128)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		_ = sb.Reset().Str("fps=").Float32(60.5, 1).Str(" frame=").Float32(1.42, 2).Str("ms tiles=").Int(i & 255).StringUnsafe()
		i++
	}
}

func BenchmarkTweenStep(b *testing.B) {
	tw := NewTween(0, 100, 0.25, EaseOutCubicKind)
	b.ReportAllocs()
	for b.Loop() {
		_, active := tw.Step(0.016, false)
		if !active {
			tw.Start(0, 100, 0.25, EaseOutCubicKind)
		}
	}
}

func BenchmarkEaseOutCubic(b *testing.B) {
	b.ReportAllocs()
	var acc float32
	var i uint32
	for b.Loop() {
		acc += EaseOutCubic(float32(i&1023) / 1023.0)
		i++
	}
	if acc == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkEaseInOutCubic(b *testing.B) {
	b.ReportAllocs()
	var acc float32
	var i uint32
	for b.Loop() {
		acc += EaseInOutCubic(float32(i&1023) / 1023.0)
		i++
	}
	if acc == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkEaseOutBack(b *testing.B) {
	b.ReportAllocs()
	var acc float32
	var i uint32
	for b.Loop() {
		acc += EaseOutBack(float32(i&1023) / 1023.0)
		i++
	}
	if acc == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkLerpColor(b *testing.B) {
	b.ReportAllocs()
	var out uint32
	var i uint32
	for b.Loop() {
		out ^= LerpColor(0xFF191C21, 0xFF32B8D8, float32(i&255)/255.0)
		i++
	}
	if out == 0xDEADBEEF {
		b.Fatal("unreachable")
	}
}
