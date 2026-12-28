package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func BenchmarkCodeEditorDraw(b *testing.B) {
	render.FontInit()
	defer render.FontShutdown()

	ce := NewCodeEditor("go", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfor i := 0; i < 10; i++ {\n\t\tfmt.Println(\"tiven\", i)\n\t}\n}\n")
	u := render.NewUIBuilder(1.0)
	r := core.Rect{X: 0, Y: 0, W: 640, H: 360}
	u.Reset(1.0)
	ce.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8)

	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		ce.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8)
	}
}

func BenchmarkRichTextDraw(b *testing.B) {
	render.FontInit()
	defer render.FontShutdown()

	md := "# Заголовок\n\nДовгий український абзац із **жирним текстом** та `inline_code` для перевірки продуктивності.\n\n- Пункт списку один\n- Пункт списку два\n\n```go\nfmt.Println(\"ok\")\n```"
	rt := NewRichText(md)
	u := render.NewUIBuilder(1.0)
	r := core.Rect{X: 0, Y: 0, W: 480, H: 360}
	u.Reset(1.0)
	rt.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8)

	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		rt.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8)
	}
}

func BenchmarkDataTableDraw(b *testing.B) {
	render.FontInit()
	defer render.FontShutdown()

	cols, rows := buildDemoTableData()
	dt := NewDataTable(cols, rows)
	u := render.NewUIBuilder(1.0)
	r := core.Rect{X: 0, Y: 0, W: 800, H: 400}
	u.Reset(1.0)
	dt.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8, false)

	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		dt.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8, false)
	}
}

func BenchmarkLogViewDraw(b *testing.B) {
	render.FontInit()
	defer render.FontShutdown()

	lv := NewLogView(128)
	for i := range 64 {
		lv.Append(LogLevel(i%3), "tiven log event payload")
	}
	u := render.NewUIBuilder(1.0)
	r := core.Rect{X: 0, Y: 0, W: 640, H: 240}
	u.Reset(1.0)
	lv.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)

	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		lv.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	}
}

func BenchmarkDataTableDraw320Rows(b *testing.B) {
	render.FontInit()
	defer render.FontShutdown()

	cols, baseRows := buildDemoTableData()
	rows := make([]TableRow, 320)
	for i := range rows {
		src := baseRows[i%len(baseRows)]
		rows[i] = TableRow{
			ID:         i + 1,
			Cells:      src.Cells,
			Numeric:    src.Numeric,
			HasNumeric: src.HasNumeric,
			BadgeColor: src.BadgeColor,
		}
	}
	dt := NewDataTable(cols, rows)
	dt.Scroll.OffsetY = 3200
	dt.Scroll.TargetY = 3200
	u := render.NewUIBuilder(1.0)
	r := core.Rect{X: 0, Y: 0, W: 800, H: 400}
	u.Reset(1.0)
	dt.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8, false)

	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		dt.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8, false)
	}
}
