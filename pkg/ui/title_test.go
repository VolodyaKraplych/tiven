package ui

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

func TestContextSetWindowTitle(t *testing.T) {
	var nilCtx *Context
	nilCtx.SetWindowTitle("ignored")

	bare := &Context{}
	bare.SetWindowTitle("Safe Title")
	if bare.windowTitle != "Safe Title" {
		t.Fatalf("bare.windowTitle = %q, want %q", bare.windowTitle, "Safe Title")
	}

	bar := &widgets.WindowBar{Title: "Initial"}
	var calls []string
	ctx := &Context{
		winBar:      bar,
		windowTitle: "Initial",
		setTitle: func(title string) {
			calls = append(calls, title)
		},
	}

	ctx.SetWindowTitle("")
	ctx.SetWindowTitle("Initial")
	if len(calls) != 0 {
		t.Fatalf("unexpected setTitle calls: %v", calls)
	}

	ctx.SetWindowTitle("Updated Title")
	if bar.Title != "Updated Title" {
		t.Fatalf("bar.Title = %q, want %q", bar.Title, "Updated Title")
	}
	if len(calls) != 1 || calls[0] != "Updated Title" {
		t.Fatalf("calls = %v, want [Updated Title]", calls)
	}

	ctx.SetWindowTitle("Updated Title")
	if len(calls) != 1 {
		t.Fatalf("duplicate title triggered setTitle: %v", calls)
	}

	const cyrillic = "Заголовок вікна"
	ctx.SetWindowTitle(cyrillic)
	if bar.Title != cyrillic {
		t.Fatalf("bar.Title = %q, want %q", bar.Title, cyrillic)
	}
	if len(calls) != 2 || calls[1] != cyrillic {
		t.Fatalf("calls = %v, want second entry %q", calls, cyrillic)
	}

	allocs := testing.AllocsPerRun(100, func() {
		ctx.SetWindowTitle(cyrillic)
	})
	if allocs != 0 {
		t.Fatalf("repeated SetWindowTitle allocs = %.2f, want 0", allocs)
	}
}

func TestBackendHeadlessSetWindowTitle(t *testing.T) {
	b, err := render.Open(render.OpenOptions{Backend: "headless", Width: 320, Height: 240, Title: "Initial", Threads: 1, ScaleOverride: 1.0})
	if err != nil {
		t.Skipf("headless backend unavailable: %v", err)
	}
	defer b.Close()

	b.SetWindowTitle("")
	b.SetWindowTitle("Title")
	b.SetWindowTitle("Заголовок")
}

func BenchmarkContextSetWindowTitleNoOp(b *testing.B) {
	ctx := &Context{
		winBar:      &widgets.WindowBar{Title: "Steady"},
		windowTitle: "Steady",
		setTitle:    func(string) {},
	}
	b.ReportAllocs()
	for b.Loop() {
		ctx.SetWindowTitle("Steady")
	}
}
