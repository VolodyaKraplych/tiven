package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Color is a packed 0xAARRGGBB color value.
type Color = uint32

// WithAlpha returns argb with its alpha channel replaced by a.
func WithAlpha(argb Color, a uint8) Color {
	return (argb & 0x00FFFFFF) | (uint32(a) << 24)
}

// ThemePalette holds all semantic colors for Graphite & Amber Dark & Light themes.
// Flat solid surfaces set *1 == *2 (no decorative gradients on standard controls).
type ThemePalette struct {
	IsLight       bool
	Name          string
	BgTop         uint32
	BgBot         uint32
	Sunken        uint32
	Surface       uint32
	SurfaceBot    uint32
	SurfaceHeader uint32
	Elevated      uint32
	SurfaceSub    uint32
	Border        uint32
	BorderSub     uint32
	TextPrimary   uint32
	TextSecondary uint32
	TextMuted     uint32

	// Accent, focus & selection (90/10 rule)
	Accent       uint32
	AccentFill   uint32
	AccentHover  uint32
	AccentActive uint32
	AccentText   uint32
	AccentSubtle uint32
	FocusRing    uint32
	SelectionBg  uint32

	// Semantic status
	Success       uint32
	SuccessHover  uint32
	SuccessActive uint32
	Warning       uint32
	Danger        uint32
	DangerHover   uint32
	DangerActive  uint32
	Info          uint32
	OnStatus      uint32
	OnDanger      uint32

	// CodeEditor & RichText code tokens
	EditorBg         uint32
	EditorGutter     uint32
	EditorActiveLine uint32
	SyntaxKeyword    uint32
	SyntaxType       uint32
	SyntaxString     uint32
	SyntaxComment    uint32
	SyntaxNumber     uint32
	SyntaxPlain      uint32
	CodeBlockBg      uint32
	InlineCodeBg     uint32

	// Floating overlays, glass & elevation
	ShadowColor  uint32
	OverlayScrim uint32
	GlassTint    uint32
	GlassSheen   uint32
	GlassBorder  uint32
	Transparent  uint32

	// Controls & chrome
	KnobBg       uint32
	KnobBorder   uint32
	CloseHoverBg uint32
	CloseHoverFg uint32

	// DevTools & Flex Inspector
	InspectorBounds      uint32
	InspectorFlex        uint32
	InspectorPadding     uint32
	InspectorHighlightBg uint32
	InspectorBadgeBg     uint32

	// ColorPicker default swatches
	SwatchPalette [6]uint32

	// Interactive rows & cards
	RowBg1    uint32
	RowBg2    uint32
	RowBorder uint32
	RowHover1 uint32
	RowHover2 uint32
	RowHoverB uint32
	RowSel1   uint32
	RowSel2   uint32

	// Chips / Pills / Inputs
	ChipBg      uint32
	ChipBorder  uint32
	BadgeBg1    uint32
	BadgeBg2    uint32
	InputBg     uint32
	InputBorder uint32
	InputPlace  uint32

	// Secondary buttons
	SecBg1      uint32
	SecBg2      uint32
	SecBorder   uint32
	SecHover1   uint32
	SecHover2   uint32
	SecHoverBdr uint32
	SecDown1    uint32
	SecDown2    uint32
	SecText     uint32

	// CSD WindowBar & Overlays
	BarBg1      uint32
	BarBg2      uint32
	BarBorder   uint32
	BarBtnHover uint32
	BarFg       uint32
	OverlayBg1  uint32
	OverlayBg2  uint32
	OverlayBdr  uint32
	OverlaySep  uint32
	TrackBg     uint32
	TrackBorder uint32
	TabBarBg    uint32
	TabBarBdr   uint32
	TabHoverBg  uint32
}

var darkPalette = ThemePalette{
	IsLight:       false,
	Name:          "Dark",
	BgTop:         0xFF111214,
	BgBot:         0xFF111214,
	Sunken:        0xFF0C0D0F,
	Surface:       0xFF181A1D,
	SurfaceBot:    0xFF181A1D,
	SurfaceHeader: 0xFF202327,
	Elevated:      0xFF202327,
	SurfaceSub:    0xFF141619,
	Border:        0xFF2B2F36,
	BorderSub:     0xFF22252B,
	TextPrimary:   0xFFF2F3F5,
	TextSecondary: 0xFFB4B9C2,
	TextMuted:     0xFF8A919C,

	Accent:       0xFFE59A38,
	AccentFill:   0xFFE59A38,
	AccentHover:  0xFFF0AE52,
	AccentActive: 0xFFC98124,
	AccentText:   0xFF111214,
	AccentSubtle: 0x26E59A38,
	FocusRing:    0xFFE59A38,
	SelectionBg:  0x4DE59A38,

	Success:       0xFF3FB978,
	SuccessHover:  0xFF53C98A,
	SuccessActive: 0xFF2FA064,
	Warning:       0xFFE5A938,
	Danger:        0xFFE55B5B,
	DangerHover:   0xFFEE7474,
	DangerActive:  0xFFC64343,
	Info:          0xFF6BA6D6,
	OnStatus:      0xFF111214,
	OnDanger:      0xFF111214,

	EditorBg:         0xFF0C0D0F,
	EditorGutter:     0xFF121417,
	EditorActiveLine: 0xFF1A1D22,
	SyntaxKeyword:    0xFFE59A38,
	SyntaxType:       0xFFC8B08A,
	SyntaxString:     0xFF8DC289,
	SyntaxComment:    0xFF7A818C,
	SyntaxNumber:     0xFFD98A6C,
	SyntaxPlain:      0xFFE6E8EC,
	CodeBlockBg:      0xFF0C0D0F,
	InlineCodeBg:     0xFF23262B,

	ShadowColor:  0x73000000,
	OverlayScrim: 0x8C000000,
	GlassTint:    0xDC181A1D,
	GlassSheen:   0x14FFFFFF,
	GlassBorder:  0xFF363B44,
	Transparent:  0x00000000,

	KnobBg:       0xFFF2F3F5,
	KnobBorder:   0xFF2B2F36,
	CloseHoverBg: 0xFFC43B3B,
	CloseHoverFg: 0xFFFDFCF9,

	InspectorBounds:      0x55E59A38,
	InspectorFlex:        0x44C8B08A,
	InspectorPadding:     0x38E5A938,
	InspectorHighlightBg: 0x26E59A38,
	InspectorBadgeBg:     0xF0181A1D,

	SwatchPalette: [6]uint32{
		0xFFE59A38, // Amber
		0xFF3FB978, // Moss Green
		0xFF6BA6D6, // Steel Blue
		0xFFD98A6C, // Terracotta
		0xFFE55B5B, // Brick Red
		0xFFC8B08A, // Sand
	},

	RowBg1:    0xFF181A1D,
	RowBg2:    0xFF181A1D,
	RowBorder: 0xFF22252B,
	RowHover1: 0xFF202327,
	RowHover2: 0xFF202327,
	RowHoverB: 0xFF363B44,
	RowSel1:   0xFF2A241A,
	RowSel2:   0xFF2A241A,

	ChipBg:      0xFF141619,
	ChipBorder:  0xFF2B2F36,
	BadgeBg1:    0xFF202327,
	BadgeBg2:    0xFF202327,
	InputBg:     0xFF0C0D0F,
	InputBorder: 0xFF2B2F36,
	InputPlace:  0xFF8A919C,

	SecBg1:      0xFF202327,
	SecBg2:      0xFF202327,
	SecBorder:   0xFF2F343D,
	SecHover1:   0xFF282C32,
	SecHover2:   0xFF282C32,
	SecHoverBdr: 0xFF454B56,
	SecDown1:    0xFF15171A,
	SecDown2:    0xFF15171A,
	SecText:     0xFFE6E8EC,

	BarBg1:      0xFF141619,
	BarBg2:      0xFF141619,
	BarBorder:   0xFF22252B,
	BarBtnHover: 0xFF262A30,
	BarFg:       0xFFB4B9C2,
	OverlayBg1:  0xFF1C1F24,
	OverlayBg2:  0xFF1C1F24,
	OverlayBdr:  0xFF363B44,
	OverlaySep:  0xFF262A30,
	TrackBg:     0xFF252930,
	TrackBorder: 0xFF343942,
	TabBarBg:    0xFF141619,
	TabBarBdr:   0xFF22252B,
	TabHoverBg:  0xFF202327,
}

var lightPalette = ThemePalette{
	IsLight:       true,
	Name:          "Light",
	BgTop:         0xFFF4F3EF,
	BgBot:         0xFFF4F3EF,
	Sunken:        0xFFEFEDE7,
	Surface:       0xFFFDFCF9,
	SurfaceBot:    0xFFFDFCF9,
	SurfaceHeader: 0xFFECEAE4,
	Elevated:      0xFFECEAE4,
	SurfaceSub:    0xFFF0EEE9,
	Border:        0xFFD4D0C6,
	BorderSub:     0xFFE3DFD7,
	TextPrimary:   0xFF18191B,
	TextSecondary: 0xFF474A50,
	TextMuted:     0xFF5E626A,

	Accent:       0xFFB86B14,
	AccentFill:   0xFF9E5A0E,
	AccentHover:  0xFFB86B14,
	AccentActive: 0xFF82490A,
	AccentText:   0xFFFDFCF9,
	AccentSubtle: 0x1FB86B14,
	FocusRing:    0xFFB86B14,
	SelectionBg:  0x38B86B14,

	Success:       0xFF217A4B,
	SuccessHover:  0xFF298F59,
	SuccessActive: 0xFF19613B,
	Warning:       0xFFA8640B,
	Danger:        0xFFC43B3B,
	DangerHover:   0xFFD14E4E,
	DangerActive:  0xFFA32D2D,
	Info:          0xFF2B6794,
	OnStatus:      0xFFFDFCF9,
	OnDanger:      0xFFFDFCF9,

	EditorBg:         0xFFEFEDE7,
	EditorGutter:     0xFFE6E3DC,
	EditorActiveLine: 0xFFE5E1D8,
	SyntaxKeyword:    0xFF9E5A0E,
	SyntaxType:       0xFF6E542B,
	SyntaxString:     0xFF2D6E3B,
	SyntaxComment:    0xFF666A72,
	SyntaxNumber:     0xFFA64628,
	SyntaxPlain:      0xFF1F2124,
	CodeBlockBg:      0xFFEFEDE7,
	InlineCodeBg:     0xFFE6E3DC,

	ShadowColor:  0x2918191B,
	OverlayScrim: 0x4D18191B,
	GlassTint:    0xE0FDFCF9,
	GlassSheen:   0x59FFFFFF,
	GlassBorder:  0xFFC9C4B8,
	Transparent:  0x00000000,

	KnobBg:       0xFFFDFCF9,
	KnobBorder:   0xFF9E9A90,
	CloseHoverBg: 0xFFC43B3B,
	CloseHoverFg: 0xFFFDFCF9,

	InspectorBounds:      0x66B86B14,
	InspectorFlex:        0x446E542B,
	InspectorPadding:     0x38A8640B,
	InspectorHighlightBg: 0x22B86B14,
	InspectorBadgeBg:     0xF2FDFCF9,

	SwatchPalette: [6]uint32{
		0xFFB86B14, // Copper
		0xFF217A4B, // Forest
		0xFF2B6794, // Slate Blue
		0xFFA64628, // Clay
		0xFFC43B3B, // Crimson
		0xFF6E542B, // Bronze
	},

	RowBg1:    0xFFFDFCF9,
	RowBg2:    0xFFFDFCF9,
	RowBorder: 0xFFE3DFD7,
	RowHover1: 0xFFF4F3EF,
	RowHover2: 0xFFF4F3EF,
	RowHoverB: 0xFFB8B3A7,
	RowSel1:   0xFFF3E7D4,
	RowSel2:   0xFFF3E7D4,

	ChipBg:      0xFFECEAE4,
	ChipBorder:  0xFFD4D0C6,
	BadgeBg1:    0xFFECEAE4,
	BadgeBg2:    0xFFECEAE4,
	InputBg:     0xFFEFEDE7,
	InputBorder: 0xFFD4D0C6,
	InputPlace:  0xFF5E626A,

	SecBg1:      0xFFFDFCF9,
	SecBg2:      0xFFFDFCF9,
	SecBorder:   0xFFD4D0C6,
	SecHover1:   0xFFECEAE4,
	SecHover2:   0xFFECEAE4,
	SecHoverBdr: 0xFFB0ABA0,
	SecDown1:    0xFFE2DFD8,
	SecDown2:    0xFFE2DFD8,
	SecText:     0xFF18191B,

	BarBg1:      0xFFECEAE4,
	BarBg2:      0xFFECEAE4,
	BarBorder:   0xFFD4D0C6,
	BarBtnHover: 0xFFDFDCD4,
	BarFg:       0xFF474A50,
	OverlayBg1:  0xFFFDFCF9,
	OverlayBg2:  0xFFFDFCF9,
	OverlayBdr:  0xFFC9C4B8,
	OverlaySep:  0xFFE3DFD7,
	TrackBg:     0xFFD9D5CC,
	TrackBorder: 0xFFBCB7AC,
	TabBarBg:    0xFFECEAE4,
	TabBarBdr:   0xFFD4D0C6,
	TabHoverBg:  0xFFE2DFD8,
}

// DefaultDarkTheme returns a value copy of the built-in dark palette.
func DefaultDarkTheme() ThemePalette {
	return darkPalette
}

// DefaultLightTheme returns a value copy of the built-in light palette.
func DefaultLightTheme() ThemePalette {
	return lightPalette
}

// ThemeFor returns a mutable copy of the built-in Dark or Light palette.
func ThemeFor(light bool) *ThemePalette {
	if light {
		th := lightPalette
		return &th
	}
	th := darkPalette
	return &th
}

// ResolveTheme returns th when non-nil, falling back to the read-only dark palette.
func ResolveTheme(th *ThemePalette) *ThemePalette {
	if th != nil {
		return th
	}
	return &darkPalette
}

// ResolveLightTheme returns the read-only built-in light palette without copying.
func ResolveLightTheme() *ThemePalette {
	return &lightPalette
}

// DetectOSTheme resolves --theme=auto|dark|light using KDE RGB luminance, XDG Desktop Portal, GTK-4/3, and gsettings.
// Returns (isLight, sourceLabel).
func DetectOSTheme(flagMode string) (bool, string) {
	switch strings.ToLower(strings.TrimSpace(flagMode)) {
	case "light":
		return true, "flag"
	case "dark":
		return false, "flag"
	}
	home, _ := os.UserHomeDir()
	desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))

	if strings.Contains(desktop, "kde") || strings.Contains(desktop, "plasma") {
		if light, ok, src := detectKDETheme(home); ok {
			return light, src
		}
		if light, ok, src := detectPortalTheme(); ok {
			return light, src
		}
		if light, ok, src := detectGTKTheme(home); ok {
			return light, src
		}
		return false, "default"
	}

	if light, ok, src := detectPortalTheme(); ok {
		return light, src
	}
	if light, ok, src := detectGTKTheme(home); ok {
		return light, src
	}
	if light, ok, src := detectKDETheme(home); ok {
		return light, src
	}
	return false, "default"
}

func detectKDETheme(home string) (bool, bool, string) {
	if home == "" {
		return false, false, ""
	}
	data, err := os.ReadFile(filepath.Join(home, ".config", "kdeglobals"))
	if err != nil {
		return false, false, ""
	}
	section := ""
	colorScheme := ""
	for raw := range strings.SplitSeq(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(line)
			continue
		}
		low := strings.ToLower(line)
		if section == "[colors:window]" && strings.HasPrefix(low, "backgroundnormal=") {
			val := strings.TrimPrefix(low, "backgroundnormal=")
			parts := strings.Split(val, ",")
			if len(parts) >= 3 {
				r, errR := strconv.Atoi(strings.TrimSpace(parts[0]))
				g, errG := strconv.Atoi(strings.TrimSpace(parts[1]))
				b, errB := strconv.Atoi(strings.TrimSpace(parts[2]))
				if errR == nil && errG == nil && errB == nil {
					lum := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
					return lum >= 128.0, true, "kdeglobals:rgb"
				}
			}
		}
		if after, ok := strings.CutPrefix(low, "colorscheme="); ok {
			colorScheme = strings.TrimSpace(after)
		}
	}
	if colorScheme != "" {
		if strings.Contains(colorScheme, "dark") || strings.Contains(colorScheme, "night") ||
			strings.Contains(colorScheme, "black") || strings.Contains(colorScheme, "mocha") ||
			strings.Contains(colorScheme, "dracula") {
			return false, true, "kdeglobals:scheme"
		}
		if strings.Contains(colorScheme, "light") || strings.Contains(colorScheme, "latte") ||
			colorScheme == "breeze" || colorScheme == "breezeclassic" {
			return true, true, "kdeglobals:scheme"
		}
	}
	return false, false, ""
}

func detectGTKTheme(home string) (bool, bool, string) {
	if envTheme := strings.ToLower(os.Getenv("GTK_THEME")); envTheme != "" {
		if strings.Contains(envTheme, "dark") {
			return false, true, "env:GTK_THEME"
		}
		if strings.Contains(envTheme, "light") {
			return true, true, "env:GTK_THEME"
		}
	}
	if home == "" {
		return false, false, ""
	}
	for _, rel := range []string{"gtk-4.0", "gtk-3.0"} {
		data, err := os.ReadFile(filepath.Join(home, ".config", rel, "settings.ini"))
		if err != nil {
			continue
		}
		preferDark := -1
		themeName := ""
		for raw := range strings.SplitSeq(strings.ToLower(string(data)), "\n") {
			line := strings.TrimSpace(raw)
			if after, ok := strings.CutPrefix(line, "gtk-application-prefer-dark-theme="); ok {
				v := strings.TrimSpace(after)
				if v == "1" || v == "true" {
					preferDark = 1
				} else if v == "0" || v == "false" {
					preferDark = 0
				}
			} else if after, ok := strings.CutPrefix(line, "gtk-theme-name="); ok {
				themeName = strings.TrimSpace(after)
			}
		}
		if preferDark == 1 || strings.Contains(themeName, "dark") {
			return false, true, rel
		}
		if preferDark == 0 || strings.Contains(themeName, "light") {
			return true, true, rel
		}
	}
	return false, false, ""
}

func detectPortalTheme() (bool, bool, string) {
	// Freedesktop XDG Desktop Portal color-scheme query.
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		if path, err := exec.LookPath("dbus-send"); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
			out, err := exec.CommandContext(ctx, path,
				"--session", "--print-reply=literal",
				"--dest=org.freedesktop.portal.Desktop",
				"/org/freedesktop/portal/desktop",
				"org.freedesktop.portal.Settings.Read",
				"string:org.freedesktop.appearance",
				"string:color-scheme",
			).Output()
			cancel()
			if err == nil {
				s := strings.ToLower(string(out))
				if strings.Contains(s, "uint32 1") {
					return false, true, "xdg-portal"
				}
				if strings.Contains(s, "uint32 2") {
					return true, true, "xdg-portal"
				}
			}
		}
	}
	// gsettings fallback for GNOME / GTK desktops.
	if path, err := exec.LookPath("gsettings"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		out, err := exec.CommandContext(ctx, path, "get", "org.gnome.desktop.interface", "color-scheme").Output()
		cancel()
		if err == nil {
			s := strings.ToLower(strings.TrimSpace(string(out)))
			if strings.Contains(s, "prefer-dark") {
				return false, true, "gsettings"
			}
			if strings.Contains(s, "prefer-light") {
				return true, true, "gsettings"
			}
		}
	}
	return false, false, ""
}
