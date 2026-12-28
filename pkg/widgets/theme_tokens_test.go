package widgets

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

var hexColorLiteralRe = regexp.MustCompile(`0x[0-9A-Fa-f]{6,8}\b`)

func TestNoHardcodedHexInWidgets(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", name, err)
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			// Strip trailing line comment so hex examples in docs don't false-positive.
			if idx := strings.Index(line, "//"); idx >= 0 {
				line = line[:idx]
			}
			if m := hexColorLiteralRe.FindString(line); m != "" {
				t.Errorf("%s:%d contains hardcoded hex color literal %s", name, i+1, m)
			}
		}
	}
}

func relLum(argb uint32) float64 {
	chanLum := func(shift uint) float64 {
		c := float64((argb>>shift)&0xFF) / 255.0
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*chanLum(16) + 0.7152*chanLum(8) + 0.0722*chanLum(0)
}

func contrastRatio(fg, bg uint32) float64 {
	l1 := relLum(fg)
	l2 := relLum(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func TestPaletteContrastWCAG(t *testing.T) {
	palettes := []*core.ThemePalette{core.ResolveTheme(nil), core.ThemeFor(true)}
	for _, p := range palettes {
		pairs := []struct {
			name   string
			fg, bg uint32
			min    float64
		}{
			{"TextPrimary/BgTop", p.TextPrimary, p.BgTop, 4.5},
			{"TextPrimary/Surface", p.TextPrimary, p.Surface, 4.5},
			{"TextPrimary/Sunken", p.TextPrimary, p.Sunken, 4.5},
			{"TextSecondary/Surface", p.TextSecondary, p.Surface, 4.5},
			{"TextSecondary/Elevated", p.TextSecondary, p.Elevated, 4.5},
			{"TextMuted/BgTop", p.TextMuted, p.BgTop, 4.5},
			{"TextMuted/Surface", p.TextMuted, p.Surface, 4.5},
			{"TextMuted/Sunken", p.TextMuted, p.Sunken, 4.5},
			{"AccentText/AccentFill", p.AccentText, p.AccentFill, 4.5},
			{"OnStatus/Success", p.OnStatus, p.Success, 4.5},
			{"OnDanger/Danger", p.OnDanger, p.Danger, 4.5},
		}
		for _, tc := range pairs {
			cr := contrastRatio(tc.fg, tc.bg)
			if cr < tc.min {
				t.Errorf("%s %s contrast = %.2f:1 (fg=0x%08X bg=0x%08X), want >= %.1f:1",
					p.Name, tc.name, cr, tc.fg, tc.bg, tc.min)
			}
		}
	}
}
