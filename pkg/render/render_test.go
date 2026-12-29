package render

import (
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func TestUIBuilderCmds(t *testing.T) {
	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 200, 100, 0xFF112233, 0xFF223344, 0xFF334455, 8, 1)
	u.PushClip(10, 10, 180, 80)
	u.Line(10, 10, 190, 90, 0xFF38BDF8, 2)
	u.Shadow(20, 20, 100, 40, 8, 12, 0x60000000)
	u.Glass(20, 20, 100, 40, 0xAA111827, 0x33FFFFFF, 0xFF38BDF8, 8, 1)
	u.Text(15, 15, core.FontSans, 14, 0xFFFFFFFF, "Привіт UI Engine")
	u.PopClip()

	if u.CmdCount() != 7 {
		t.Fatalf("expected 7 commands, got %d", u.CmdCount())
	}
}

func TestPath2DAndAllSVGIcons(t *testing.T) {
	p := ParseSVGPath("M 2 2 L 22 2 H 22 V 22 Q 12 18 2 22 C 2 14 4 8 2 2 Z")
	if len(p.segs) == 0 {
		t.Fatalf("ParseSVGPath produced 0 segments")
	}

	names := BuiltinSVGIconNames()
	if len(names) < 35 {
		t.Fatalf("expected at least 35 unified SVG icons, got %d", len(names))
	}

	u := NewUIBuilder(1.0)
	for _, name := range names {
		u.Reset(1.0)
		DrawSVGIcon(u, name, 4, 4, 24, 0xFFFFFFFF)
		if u.CmdCount() == 0 {
			t.Errorf("DrawSVGIcon(%q) emitted 0 commands", name)
		}
		u.Reset(1.0)
		DrawIcon(u, name, 4, 4, 24, 0xFFFFFFFF)
		if u.CmdCount() == 0 {
			t.Errorf("DrawIcon(%q) emitted 0 commands", name)
		}
	}
}

func TestDrawSVGPathZeroAlloc(t *testing.T) {
	u := NewUIBuilder(1.0)
	// Warm up caches and UIBuilder slice capacity
	u.Reset(1.0)
	DrawSVGIcon(u, "sparkles", 10, 10, 24, 0xFF38BDF8)
	DrawIcon(u, "chevron-down", 40, 10, 16, 0xFFFFFFFF)
	DrawSVGPath(u, "M 4 6 L 10 12 L 4 18 M 12 18 L 20 18", core.Rect{X: 70, Y: 10, W: 24, H: 24}, core.Point{X: 24, Y: 24}, 0xFF34D399, 2.0)

	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		DrawSVGIcon(u, "sparkles", 10, 10, 24, 0xFF38BDF8)
		DrawIcon(u, "chevron-down", 40, 10, 16, 0xFFFFFFFF)
		DrawSVGPath(u, "M 4 6 L 10 12 L 4 18 M 12 18 L 20 18", core.Rect{X: 70, Y: 10, W: 24, H: 24}, core.Point{X: 24, Y: 24}, 0xFF34D399, 2.0)
	})
	if allocs != 0 {
		t.Fatalf("SVG/Icon draw allocated %.2f times/run, expected 0", allocs)
	}
}

func TestHeadlessRenderAndPNG(t *testing.T) {
	FontInit()
	defer FontShutdown()

	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 320, 200, 0xFF0F172A, 0xFF1E293B, 0, 0, 0)
	u.Rect(16, 16, 288, 168, 0xFF1E293B, 0xFF0F172A, 0xFF38BDF8, 12, 1.5)
	DrawSVGIcon(u, "rocket", 28, 28, 28, 0xFF38BDF8)
	u.Text(68, 34, core.FontBold, 16, 0xFFF8FAFC, "UI Engine v40")

	outPath := filepath.Join(t.TempDir(), "test_out.png")
	if err := SaveBuilderPNG(u, 320, 200, outPath); err != nil {
		t.Fatalf("SaveBuilderPNG failed: %v", err)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open PNG failed: %v", err)
	}
	defer f.Close()

	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode PNG failed: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != 320 || b.Dy() != 200 {
		t.Fatalf("unexpected PNG size %dx%d", b.Dx(), b.Dy())
	}
	distinct := make(map[uint32]struct{})
	for y := 0; y < 200; y += 2 {
		for x := 0; x < 320; x += 2 {
			r, g, bl, _ := img.At(x, y).RGBA()
			key := ((r >> 8) << 16) | ((g >> 8) << 8) | (bl >> 8)
			distinct[key] = struct{}{}
		}
	}
	if len(distinct) < 5 {
		t.Fatalf("rendered PNG looks blank/flat (only %d distinct colors)", len(distinct))
	}
}

func TestUkrainianApostropheMeasureAndRender(t *testing.T) {
	FontInit()
	defer FontShutdown()

	for _, word := range []string{"Пам\u02bcять", "Пам\u2019ять", "Пам\u2018ять", "Пам'ять"} {
		w, h := MeasureText(word, core.FontSans, 14, 1.0)
		if w <= 0 || h <= 0 {
			t.Fatalf("MeasureText(%q) returned invalid bounds %.1fx%.1f", word, w, h)
		}
	}
}

func renderTextSignature(t *testing.T, s string) []byte {
	t.Helper()
	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 140, 44, 0xFF000000, 0xFF000000, 0, 0, 0)
	u.Text(8, 8, core.FontSans, 20, 0xFFFFFFFF, s)
	img, err := RenderBuilderImage(u, 140, 44)
	if err != nil {
		t.Fatalf("RenderBuilderImage(%q) failed: %v", s, err)
	}
	sig := make([]byte, 140*44)
	nonZero := 0
	for y := range 44 {
		for x := range 140 {
			v := img.NRGBAAt(x, y).R
			sig[y*140+x] = v
			if v > 20 {
				nonZero++
			}
		}
	}
	if nonZero == 0 {
		t.Fatalf("glyph %q rendered blank", s)
	}
	return sig
}

func assertGlyphsDistinctFromQuestion(t *testing.T) {
	t.Helper()
	qSig := renderTextSignature(t, "?")
	for _, s := range []string{"·", "ç", "ñ", "–", "—", "•"} {
		sig := renderTextSignature(t, s)
		if bytes.Equal(sig, qSig) {
			t.Fatalf("glyph %q rendered identically to '?' (info=%s)", s, FontInfo())
		}
	}
	if bytes.Equal(renderTextSignature(t, "Français"), renderTextSignature(t, "Fran?ais")) {
		t.Fatalf("Français rendered identically to Fran?ais (info=%s)", FontInfo())
	}
	if bytes.Equal(renderTextSignature(t, "Español"), renderTextSignature(t, "Espa?ol")) {
		t.Fatalf("Español rendered identically to Espa?ol (info=%s)", FontInfo())
	}
}

func TestLatin1AndPunctuationGlyphs(t *testing.T) {
	FontInit()
	defer FontShutdown()
	assertGlyphsDistinctFromQuestion(t)

	if runtime.GOOS == "windows" {
		info := FontInfo()
		if !strings.Contains(info, "Win32 GDI TrueType") {
			t.Fatalf("expected Win32 GDI TrueType font mode on Windows, got %q", info)
		}
		return
	}

	// Re-exec with TIVEN_EMBEDDED_FONT=1 to test the embedded R8 font path directly.
	cmd := exec.Command(os.Args[0], "-test.run=^TestLatin1AndPunctuationGlyphsEmbedded$")
	cmd.Env = append(os.Environ(), "TIVEN_EMBEDDED_FONT=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("embedded font glyph test failed: %v\n%s", err, string(out))
	}
}

func TestLatin1AndPunctuationGlyphsEmbedded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Embedded R8 fallback is only used on non-Windows builds; Windows uses Win32 GDI TrueType")
	}
	if os.Getenv("TIVEN_EMBEDDED_FONT") != "1" {
		t.Skip("helper subprocess test invoked by TestLatin1AndPunctuationGlyphs")
	}
	FontInit()
	defer FontShutdown()
	info := FontInfo()
	if !strings.Contains(info, "Embedded R8") {
		t.Fatalf("expected Embedded R8 font mode, got %q", info)
	}
	assertGlyphsDistinctFromQuestion(t)
}

func TestScrollClipAndNoHoverSmear(t *testing.T) {
	be, err := Open(OpenOptions{
		Backend:       "headless",
		Width:         320,
		Height:        200,
		Title:         "scroll-test",
		Threads:       2,
		ScaleOverride: 1.0,
		Decor:         core.DecorAuto,
	})
	if err != nil {
		t.Fatalf("headless open failed: %v", err)
	}
	defer be.Close()

	const (
		bgCol    uint32  = 0xFF101214
		hoverCol uint32  = 0xFF556677
		rowH     float32 = 30
		clipTop  float32 = 40
		clipH    float32 = 120
	)
	buildFrame := func(offsetY float32, hoverRow int) *UIBuilder {
		u := NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, 320, 200, bgCol, bgCol, 0, 0, 0)
		u.ScrollBlit(12, clipTop, 280, clipH, -offsetY)
		u.PushClip(12, clipTop, 280, clipH)
		for i := range 8 {
			ry := clipTop + float32(i)*rowH - offsetY
			if i == hoverRow {
				u.Rect(16, ry, 260, rowH-2, hoverCol, hoverCol, 0, 0, 0)
			}
		}
		u.PopClip()
		return u
	}

	readFrame := func() (*os.File, []byte) {
		t.Helper()
		p := filepath.Join(t.TempDir(), "f.ppm")
		if err := be.SaveScreenshotPPM(p); err != nil {
			t.Fatalf("SaveScreenshotPPM failed: %v", err)
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return nil, raw
	}

	// Frame 1: row 1 hovered (y = 70..98)
	be.Render(buildFrame(0, 1))
	// Frame 2: scrolled down 30px (row 1 now at y=40..68, row 0 clipped above y=40), hover moved to row 3 (y=100..128)
	be.Render(buildFrame(30, 3))
	_, raw := readFrame()
	img, err := decodePPM6(raw)
	if err != nil {
		t.Fatalf("decodePPM6 failed: %v", err)
	}

	// No hover pixels may leak above clipTop (y=0..39).
	for y := 0; y < int(clipTop); y++ {
		for x := 16; x < 276; x += 8 {
			px := img.NRGBAAt(x, y)
			if px.R != 0x10 || px.G != 0x12 || px.B != 0x14 {
				t.Fatalf("pixel leaked above clip top at (%d,%d): got #%02x%02x%02x", x, y, px.R, px.G, px.B)
			}
		}
	}
	// Old hover position inside interior tiles (y=80, x=80..220) must be back to bgCol.
	for x := 80; x <= 220; x += 20 {
		px := img.NRGBAAt(x, 80)
		if px.R != 0x10 || px.G != 0x12 || px.B != 0x14 {
			t.Fatalf("stale hover smeared at (%d,80): got #%02x%02x%02x", x, px.R, px.G, px.B)
		}
	}
	// New hover row (row 3 at y=100..128) must be painted hoverCol.
	pxNew := img.NRGBAAt(120, 114)
	if pxNew.R != 0x55 || pxNew.G != 0x66 || pxNew.B != 0x77 {
		t.Fatalf("expected new hover color at (120,114), got #%02x%02x%02x", pxNew.R, pxNew.G, pxNew.B)
	}
}

func TestHeadlessOpenSizingMethods(t *testing.T) {
	be, err := Open(OpenOptions{
		Backend:       "headless",
		Width:         640,
		Height:        480,
		MinWidth:      320,
		MinHeight:     240,
		MaxWidth:      1280,
		MaxHeight:     960,
		Resizable:     false,
		Title:         "sizing-test",
		Threads:       1,
		ScaleOverride: 1.0,
		Decor:         core.DecorCSD,
	})
	if err != nil {
		t.Fatalf("headless open failed: %v", err)
	}
	defer be.Close()
	be.SetMinSize(400, 300)
	be.SetMaxSize(1024, 768)
	be.SetResizable(true)
	be.SetResizable(false)
}

func TestOpenNonResizablePreservesMinMax(t *testing.T) {
	be, err := Open(OpenOptions{
		Backend:   "headless",
		Width:     640,
		Height:    480,
		MinWidth:  300,
		MinHeight: 200,
		MaxWidth:  1200,
		MaxHeight: 900,
		Resizable: false,
		Threads:   1,
	})
	if err != nil {
		t.Fatalf("headless open failed: %v", err)
	}
	defer be.Close()
	be.SetResizable(true)
	be.SetResizable(false)
}

func TestConcurrentMeasureAndRender(t *testing.T) {
	FontInit()
	defer FontShutdown()

	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			samples := []string{"Hello", "Привіт", "Settings", "123.45", "Français"}
			for i := range 50 {
				w, h := MeasureText(samples[(i+id)%len(samples)], core.FontID(i%3), 12+i%5, 1.0)
				if w <= 0 || h <= 0 {
					t.Errorf("invalid MeasureText result %.1fx%.1f", w, h)
				}
				if LineHeight(core.FontID(i%3), 12+i%5, 1.0) <= 0 {
					t.Errorf("invalid LineHeight")
				}
			}
		}(g)
	}
	for r := range 2 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			be, err := Open(OpenOptions{
				Backend: "headless",
				Width:   320,
				Height:  200,
				Threads: 2,
			})
			if err != nil {
				t.Errorf("Open failed: %v", err)
				return
			}
			defer be.Close()
			u := NewUIBuilder(1.0)
			for f := range 10 {
				u.Reset(1.0)
				u.Rect(0, 0, 320, 200, 0xFF101214, 0xFF101214, 0, 0, 0)
				u.Rect(float32(10+f*2), float32(10+id*20), 120, 60, 0xFF335577, 0, 0xFFE59A38, 8, 1)
				u.Text(20, float32(20+id*20), core.FontSans, 14, 0xFFFFFFFF, "Concurrent Привіт")
				be.Render(u)
			}
		}(r)
	}
	wg.Wait()
}

func TestClipStackOverflowDoesNotDesync(t *testing.T) {
	be, err := Open(OpenOptions{Backend: "headless", Width: 200, Height: 200, Threads: 1})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer be.Close()
	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 200, 200, 0xFF000000, 0xFF000000, 0, 0, 0)
	// Outer clip restricts drawing strictly to [20..80, 20..80].
	u.PushClip(20, 20, 60, 60)
	for range 20 {
		u.PushClip(20, 20, 60, 60)
	}
	for range 20 {
		u.PopClip()
	}
	// Outer clip must still be active; pixel (150, 150) must stay black.
	u.Rect(0, 0, 200, 200, 0xFFFF0000, 0xFFFF0000, 0, 0, 0)
	u.PopClip()
	be.Render(u)
	p := filepath.Join(t.TempDir(), "clip.ppm")
	if err := be.SaveScreenshotPPM(p); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	img, err := decodePPM6(raw)
	if err != nil {
		t.Fatal(err)
	}
	inPx := img.NRGBAAt(40, 40)
	outPx := img.NRGBAAt(150, 150)
	if inPx.R != 255 || inPx.G != 0 || inPx.B != 0 {
		t.Fatalf("expected red inside clip, got %v", inPx)
	}
	if outPx.R != 0 || outPx.G != 0 || outPx.B != 0 {
		t.Fatalf("clip stack overflow desynced outer clip: (150,150)=%v", outPx)
	}
}

func TestShadowRadiusDirtyDetection(t *testing.T) {
	be, err := Open(OpenOptions{Backend: "headless", Width: 240, Height: 160, Threads: 1})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer be.Close()
	build := func(rad float32) *UIBuilder {
		u := NewUIBuilder(1.0)
		u.Reset(1.0)
		u.Rect(0, 0, 240, 160, 0xFF101214, 0xFF101214, 0, 0, 0)
		u.Shadow(40, 30, 120, 80, rad, 12, 0x80000000)
		return u
	}
	be.Render(build(4))
	st := be.Render(build(24))
	if st.DirtyTiles == 0 {
		t.Fatal("changing UI_CMD_SHADOW radius produced 0 dirty tiles")
	}
}
