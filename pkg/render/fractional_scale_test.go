//go:build cgo

package render

import (
	"math"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func TestFractionalScaleRender(t *testing.T) {
	FontInit()
	defer FontShutdown()

	scales := []float32{1.0, 1.25, 1.5, 2.0}
	const logW, logH = 320, 120
	th := core.DefaultDarkTheme()

	for _, sc := range scales {
		physW := int(math.Round(float64(logW) * float64(sc)))
		physH := int(math.Round(float64(logH) * float64(sc)))

		u := NewUIBuilder(sc)
		u.Reset(sc)
		u.Rect(0, 0, logW, logH, th.BgTop, th.BgBot, 0, 0, 0)
		u.Rect(16, 16, logW-32, logH-32, th.Surface, th.Surface, th.Border, 8, 1.0)
		DrawIcon(u, "sparkles", 28, 30, 18, th.Accent)
		u.Text(56, 28, core.FontBold, 14, th.TextPrimary, "tiven HiDPI Привіт")
		u.TextSDF(56, 54, core.FontSans, 13, th.TextSecondary, "Scale factor test 123")
		u.Rect(56, 78, 96, 16, th.AccentFill, th.AccentFill, 0, 4, 0)

		img, err := RenderBuilderImage(u, logW, logH)
		if err != nil {
			t.Fatalf("scale %.2f render failed: %v", sc, err)
		}
		if img.Bounds().Dx() != physW || img.Bounds().Dy() != physH {
			t.Fatalf("scale %.2f size got %dx%d, want %dx%d", sc, img.Bounds().Dx(), img.Bounds().Dy(), physW, physH)
		}

		// Verify actual content rendered (distinct colors in both accent bar and text area).
		bg := img.NRGBAAt(2, 2)
		accentHits := 0
		textHits := 0
		for y := range physH {
			for x := range physW {
				px := img.NRGBAAt(x, y)
				if px.R > 180 && px.G > 110 && px.B < 90 {
					accentHits++
				}
				if px.R != bg.R || px.G != bg.G || px.B != bg.B {
					textHits++
				}
			}
		}
		if accentHits == 0 {
			t.Fatalf("scale %.2f missing accent pixels", sc)
		}
		if textHits < physW {
			t.Fatalf("scale %.2f suspiciously few rendered pixels: %d", sc, textHits)
		}
		t.Logf("scale %.2f -> %dx%d px (accent=%d, nonBg=%d)", sc, physW, physH, accentHits, textHits)
	}
}
