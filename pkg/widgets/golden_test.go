//go:build cgo

package widgets

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

var updateGolden = flag.Bool("update-golden", false, "regenerate golden PNG snapshots in testdata/golden")

func absDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func assertGoldenPNG(t *testing.T, name string, u *render.UIBuilder, w, h int) {
	t.Helper()
	got, err := render.RenderBuilderImage(u, w, h)
	if err != nil {
		t.Fatalf("render %s failed: %v", name, err)
	}
	gotBounds := got.Bounds()
	if gotBounds.Dx() != w || gotBounds.Dy() != h {
		t.Fatalf("render %s size mismatch: got %dx%d, want %dx%d",
			name, gotBounds.Dx(), gotBounds.Dy(), w, h)
	}
	distinct := make(map[uint32]struct{}, 64)
	for y := 0; y < gotBounds.Dy(); y++ {
		for x := 0; x < gotBounds.Dx(); x++ {
			px := got.NRGBAAt(x, y)
			if px.A != 255 {
				t.Fatalf("render %s pixel (%d,%d) has unexpected alpha %d", name, x, y, px.A)
			}
			key := (uint32(px.R) << 16) | (uint32(px.G) << 8) | uint32(px.B)
			distinct[key] = struct{}{}
		}
	}
	if len(distinct) < 5 {
		t.Fatalf("render %s looks blank/flat (only %d distinct RGB colors)", name, len(distinct))
	}

	goldenPath := filepath.Join("testdata", "golden", name+".png")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatalf("mkdir golden dir: %v", err)
		}
		f, err := os.Create(goldenPath)
		if err != nil {
			t.Fatalf("create golden %s: %v", goldenPath, err)
		}
		defer f.Close()
		if err := png.Encode(f, got); err != nil {
			t.Fatalf("encode golden %s: %v", goldenPath, err)
		}
		t.Logf("updated %s (%dx%d)", goldenPath, w, h)
		return
	}
	// Pixel-exact golden snapshots are generated with Linux FreeType/system fonts.
	if runtime.GOOS != "linux" {
		return
	}

	f, err := os.Open(goldenPath)
	if err != nil {
		t.Fatalf("open golden %s (run with -update-golden to create): %v", goldenPath, err)
	}
	defer f.Close()

	wantRaw, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode golden %s: %v", goldenPath, err)
	}
	wantBounds := wantRaw.Bounds()
	if wantBounds.Dx() != gotBounds.Dx() || wantBounds.Dy() != gotBounds.Dy() {
		t.Fatalf("golden %s size mismatch: got %dx%d, want %dx%d",
			name, gotBounds.Dx(), gotBounds.Dy(), wantBounds.Dx(), wantBounds.Dy())
	}

	diffImg := image.NewNRGBA(gotBounds)
	diffPixels := 0
	maxDelta := 0
	for y := 0; y < gotBounds.Dy(); y++ {
		for x := 0; x < gotBounds.Dx(); x++ {
			gr := got.NRGBAAt(x, y)
			wr := color.NRGBAModel.Convert(wantRaw.At(x, y)).(color.NRGBA)
			dr := absDiffU8(gr.R, wr.R)
			dg := absDiffU8(gr.G, wr.G)
			db := absDiffU8(gr.B, wr.B)
			da := absDiffU8(gr.A, wr.A)
			d := max(dg, dr)
			if db > d {
				d = db
			}
			if da > d {
				d = da
			}
			if d > 0 {
				diffPixels++
				if d > maxDelta {
					maxDelta = d
				}
				diffImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 32, B: 96, A: 255})
			} else {
				diffImg.SetNRGBA(x, y, color.NRGBA{R: gr.R / 3, G: gr.G / 3, B: gr.B / 3, A: 255})
			}
		}
	}

	if diffPixels > 0 {
		diffPath := filepath.Join(os.TempDir(), "tiven_golden_diff_"+name+".png")
		if df, err := os.Create(diffPath); err == nil {
			_ = png.Encode(df, diffImg)
			_ = df.Close()
		}
		t.Fatalf("golden %s visual regression: diffPixels=%d maxDelta=%d (diff saved to %s)",
			name, diffPixels, maxDelta, diffPath)
	}
}

func goldenTableFixture() ([]TableColumn, []TableRow) {
	cols := []TableColumn{
		{Title: "Module", Width: 200},
		{Title: "Backend", Width: 140},
		{Title: "Frame", Width: 120, Align: AlignRight, Monospace: true},
		{Title: "Status", Width: 140, IsBadge: true, Align: AlignCenter},
	}
	th := core.ResolveTheme(nil)
	rows := []TableRow{
		{ID: 1, Cells: []string{"core/flex", "pure-go", "0.36 us", "Active"}, BadgeColor: th.Success},
		{ID: 2, Cells: []string{"render/vk", "vulkan-1.0", "0.96 ms", "Active"}, BadgeColor: th.Info},
		{ID: 3, Cells: []string{"render/shm", "cpu-simd", "0.07 ms", "Active"}, BadgeColor: th.Success},
		{ID: 4, Cells: []string{"widgets/code", "zero-alloc", "1.83 us", "Ready"}, BadgeColor: th.Warning},
		{ID: 5, Cells: []string{"widgets/rich", "cached-wrap", "0.34 us", "Ready"}, BadgeColor: th.Info},
		{ID: 6, Cells: []string{"widgets/table", "virtual", "5.90 us", "Active"}, BadgeColor: th.Success},
	}
	return cols, rows
}

func goldenTreeFixture() []*TreeNode {
	return []*TreeNode{
		{
			ID: "root", Label: "tiven/", Meta: "Go 1.27 + Turbo-C", Icon: "folder", Expanded: true,
			Children: []*TreeNode{
				{
					ID: "pkg", Label: "pkg/", Meta: "Core packages", Icon: "folder", Expanded: true,
					Children: []*TreeNode{
						{ID: "core", Label: "core", Meta: "Flex, Anim, StrBuf", Icon: "layers"},
						{ID: "render", Label: "render", Meta: "Vulkan, EGL, SHM", Icon: "zap"},
						{ID: "widgets", Label: "widgets", Meta: "Modular controls", Icon: "list"},
					},
				},
				{ID: "include", Label: "include/tiven.h", Meta: "Pure-C ABI", Icon: "edit"},
				{ID: "examples", Label: "examples/", Meta: "studio, embed_c", Icon: "folder"},
			},
		},
	}
}

func TestGoldenWidgets(t *testing.T) {
	if runtime.GOOS != "windows" && os.Getenv("TIVEN_EMBEDDED_FONT") != "1" {
		// Re-exec in a clean process so fontInitOnce picks up TIVEN_EMBEDDED_FONT=1
		// regardless of earlier tests in this package.
		args := []string{"-test.run=^TestGoldenWidgets$"}
		if *updateGolden {
			args = append(args, "-update-golden")
		}
		if testing.Verbose() {
			args = append(args, "-test.v")
		}
		cmd := exec.Command(os.Args[0], args...)
		cmd.Env = append(os.Environ(), "TIVEN_EMBEDDED_FONT=1")
		out, err := cmd.CombinedOutput()
		if len(out) > 0 && testing.Verbose() {
			t.Log(string(out))
		}
		if err != nil {
			t.Fatalf("golden widget tests (embedded font) failed: %v\n%s", err, string(out))
		}
		return
	}

	render.FontInit()
	defer render.FontShutdown()
	if runtime.GOOS != "windows" && !strings.Contains(render.FontInfo(), "Embedded R8") {
		t.Fatalf("expected Embedded R8 font mode for deterministic golden tests, got %q", render.FontInfo())
	}

	th := core.ResolveTheme(nil)
	accent := th.AccentFill

	t.Run("windowbar", func(t *testing.T) {
		const w, h = 640, 48
		u := render.NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, w, h, th.BgTop, th.BgBot, 0, 0, 0)
		wb := &WindowBar{Title: "tiven - Golden Snapshot"}
		var in core.InputSnapshot
		in.Width, in.Height, in.IsCSD = w, h, true
		wb.Draw(u, th, w, &in, accent)
		assertGoldenPNG(t, "windowbar", u, w, h)
	})

	t.Run("datatable", func(t *testing.T) {
		const w, h = 640, 320
		u := render.NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, w, h, th.BgTop, th.BgBot, 0, 0, 0)
		cols, rows := goldenTableFixture()
		dt := NewDataTable(cols, rows)
		dt.Draw(u, th, core.Rect{X: 16, Y: 16, W: w - 32, H: h - 32}, accent, false)
		assertGoldenPNG(t, "datatable", u, w, h)
	})

	t.Run("codeeditor", func(t *testing.T) {
		const w, h = 560, 280
		u := render.NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, w, h, th.BgTop, th.BgBot, 0, 0, 0)
		src := "package main\n\nimport \"fmt\"\n\n// Zero-alloc tiven sample\nfunc main() {\n\tfor i := 0; i < 3; i++ {\n\t\tfmt.Println(\"tiven\", i)\n\t}\n}\n"
		ce := NewCodeEditor("go", src)
		ce.Focused = false
		ce.Draw(u, th, core.Rect{X: 12, Y: 12, W: w - 24, H: h - 24}, accent)
		assertGoldenPNG(t, "codeeditor", u, w, h)
	})

	t.Run("richtext", func(t *testing.T) {
		const w, h = 520, 320
		u := render.NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, w, h, th.BgTop, th.BgBot, 0, 0, 0)
		md := "# Заголовок tiven\n\nАбзац із **жирним текстом** та `inline_code`.\n\n- Перший пункт\n- Другий пункт\n\n```go\nfmt.Println(\"ok\")\n```"
		rt := NewRichText(md)
		rt.Draw(u, th, core.Rect{X: 16, Y: 16, W: w - 32, H: h - 32}, accent)
		assertGoldenPNG(t, "richtext", u, w, h)
	})

	t.Run("glasscard", func(t *testing.T) {
		const w, h = 420, 240
		u := render.NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, w, h, th.BgTop, th.BgBot, 0, 0, 0)
		// High-contrast backdrop shapes so frosted blur is visually distinct.
		u.Rect(24, 24, 180, 140, th.AccentFill, th.Warning, 0, 10, 0)
		u.Rect(220, 76, 170, 130, th.Elevated, th.Info, th.Border, 10, 1)
		u.Shadow(48, 42, 324, 156, 10, 18, th.ShadowColor)
		u.Glass(48, 42, 324, 156, th.GlassTint, th.GlassSheen, th.GlassBorder, 10, 1)
		u.Text(68, 62, core.FontBold, 16, th.TextPrimary, "Frosted Glass Overlay")
		u.Text(68, 94, core.FontSans, 13, th.TextSecondary, "Backdrop blur for floating panels.")
		u.Text(68, 120, core.FontMono, 12, th.Accent, "0 B/op | 0 allocs/op")
		assertGoldenPNG(t, "glasscard", u, w, h)
	})

	t.Run("textinput", func(t *testing.T) {
		const w, h = 420, 120
		u := render.NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, w, h, th.BgTop, th.BgBot, 0, 0, 0)
		ti1 := NewTextInput("Введіть текст...", 13)
		ti1.SetValue("Привіт, tiven!")
		ti1.Focused = false
		ti1.Draw(u, th, core.Rect{X: 16, Y: 16, W: w - 32, H: 38}, accent)
		ti2 := NewTextInput("Placeholder text...", 13)
		ti2.Focused = false
		ti2.Draw(u, th, core.Rect{X: 16, Y: 66, W: w - 32, H: 38}, accent)
		assertGoldenPNG(t, "textinput", u, w, h)
	})

	t.Run("treeview", func(t *testing.T) {
		const w, h = 420, 280
		u := render.NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, w, h, th.BgTop, th.BgBot, 0, 0, 0)
		tv := NewTreeView(goldenTreeFixture())
		tv.Draw(u, th, core.Rect{X: 12, Y: 12, W: w - 24, H: h - 24}, accent)
		assertGoldenPNG(t, "treeview", u, w, h)
	})
}
