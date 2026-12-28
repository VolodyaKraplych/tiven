package render

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func BenchmarkUIBuilderFrame(b *testing.B) {
	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		u.Rect(0, 0, 1040, 660, 0xFF0C101A, 0xFF080B12, 0, 0, 0)
		for row := range 20 {
			y := float32(20 + row*30)
			u.Rect(20, y, 1000, 24, 0xFF182032, 0xFF141B2B, 0xFF232E45, 6, 1)
			u.Text(32, y+5, core.FontSans, 13, 0xFFF8FAFC, "Bench row item")
		}
		DrawSVGIcon(u, "layers", 980, 24, 18, 0xFF38BDF8)
	}
}

func BenchmarkDrawSVGIcon(b *testing.B) {
	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	DrawSVGIcon(u, "sparkles", 10, 10, 24, 0xFF38BDF8)
	DrawSVGIcon(u, "chevron-down", 40, 10, 16, 0xFFFFFFFF)
	DrawSVGIcon(u, "rocket", 64, 10, 24, 0xFF34D399)

	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		DrawSVGIcon(u, "sparkles", 10, 10, 24, 0xFF38BDF8)
		DrawSVGIcon(u, "chevron-down", 40, 10, 16, 0xFFFFFFFF)
		DrawSVGIcon(u, "rocket", 64, 10, 24, 0xFF34D399)
	}
}

func BenchmarkMeasureTextHit(b *testing.B) {
	FontInit()
	defer FontShutdown()
	const sample = "Привіт, tiven Go + C"
	_, _ = MeasureText(sample, core.FontSans, 14, 1.0)

	b.ReportAllocs()
	for b.Loop() {
		_, _ = MeasureText(sample, core.FontSans, 14, 1.0)
	}
}

func BenchmarkHeadlessRender(b *testing.B) {
	FontInit()
	defer FontShutdown()
	backend, err := Open(OpenOptions{Backend: "headless", Width: 640, Height: 360, Title: "bench", Threads: 4, ScaleOverride: 1.0, Decor: core.DecorCSD})
	if err != nil {
		b.Fatalf("headless Open failed: %v", err)
	}
	defer backend.Close()

	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 640, 360, 0xFF0C101A, 0xFF080B12, 0, 0, 0)
	u.Rect(24, 24, 592, 312, 0xFF131926, 0xFF0F1420, 0xFF243047, 10, 1)
	DrawSVGIcon(u, "rocket", 40, 40, 24, 0xFF38BDF8)
	u.Text(76, 44, core.FontBold, 16, 0xFFF8FAFC, "tiven headless benchmark")

	backend.Render(u)

	b.ReportAllocs()
	i := 0
	for b.Loop() {
		// Alternate a small color change so the frame does real tile work.
		c := uint32(0xFF38BDF8)
		if i&1 == 1 {
			c = 0xFF34D399
		}
		u.cmds[1].BorderColor = c
		backend.Render(u)
		i++
	}
}

func BenchmarkMeasureTextLatin1Cyrillic(b *testing.B) {
	FontInit()
	defer FontShutdown()
	const sample = "Français · Español · Deutsch · Українська — Привіт"
	_, _ = MeasureText(sample, core.FontSans, 13, 1.0)

	b.ReportAllocs()
	for b.Loop() {
		_, _ = MeasureText(sample, core.FontSans, 13, 1.0)
	}
}

func BenchmarkHeadlessRenderLatin1Cyrillic(b *testing.B) {
	FontInit()
	defer FontShutdown()
	backend, err := Open(OpenOptions{Backend: "headless", Width: 640, Height: 360, Title: "bench-text", Threads: 4, ScaleOverride: 1.0, Decor: core.DecorCSD})
	if err != nil {
		b.Fatalf("headless Open failed: %v", err)
	}
	defer backend.Close()

	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 640, 360, 0xFF0C101A, 0xFF080B12, 0, 0, 0)
	u.Rect(24, 24, 592, 312, 0xFF131926, 0xFF0F1420, 0xFF243047, 10, 1)
	for i := range 8 {
		y := float32(40 + i*32)
		u.Text(40, y, core.FontSans, 13, 0xFFF8FAFC, "Français · Español · Українська — Привіт, світ!")
	}
	backend.Render(u)

	b.ReportAllocs()
	i := 0
	for b.Loop() {
		c := uint32(0xFF38BDF8)
		if i&1 == 1 {
			c = 0xFF34D399
		}
		u.cmds[1].BorderColor = c
		backend.Render(u)
		i++
	}
}

func BenchmarkHeadlessScrollDirtyRect(b *testing.B) {
	FontInit()
	defer FontShutdown()
	backend, err := Open(OpenOptions{Backend: "headless", Width: 640, Height: 360, Title: "bench-scroll", Threads: 4, ScaleOverride: 1.0, Decor: core.DecorCSD})
	if err != nil {
		b.Fatalf("headless Open failed: %v", err)
	}
	defer backend.Close()

	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 640, 360, 0xFF0C101A, 0xFF080B12, 0, 0, 0)
	u.PushClip(24, 24, 592, 312)
	for row := range 12 {
		y := float32(28 + row*26)
		u.Rect(32, y, 560, 22, 0xFF182032, 0xFF141B2B, 0xFF232E45, 4, 1)
		u.Text(44, y+4, core.FontSans, 12, 0xFFF8FAFC, "Français · Español · Row item")
	}
	u.PopClip()
	backend.Render(u)

	b.ReportAllocs()
	i := 0
	for b.Loop() {
		// Flip one row highlight inside the clip region to measure partial dirty-rect work.
		c := uint32(0xFF1A2D36)
		if i&1 == 1 {
			c = 0xFF182032
		}
		u.cmds[2].Color = c
		backend.Render(u)
		i++
	}
}

func BenchmarkPushPopOpacity(b *testing.B) {
	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		u.PushOpacity(0.75)
		u.Rect(10, 10, 200, 120, 0xFF191C21, 0xFF191C21, 0xFF525B69, 8, 1)
		u.PushOpacity(0.5)
		u.Text(20, 20, core.FontSans, 13, 0xFFF2F5F8, "Opacity fade")
		u.PopOpacity()
		u.PopOpacity()
	}
}
