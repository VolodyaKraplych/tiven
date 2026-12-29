package widgets

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Button Widget

type ButtonStyle struct {
	Bg1, Bg2, Border             uint32
	HoverBg1, HoverBg2, HoverBdr uint32
	DownBg1, DownBg2             uint32
	TextColor                    uint32
	IconColor                    uint32
	IconLeft                     string
	IconRight                    string
	Radius                       float32
	FontSize                     int
	FontID                       core.FontID
	Disabled                     bool
}

func isBrightColor(c uint32) bool {
	r := float32((c>>16)&255) / 255.0
	g := float32((c>>8)&255) / 255.0
	b := float32(c&255) / 255.0
	return (0.2126*r + 0.7152*g + 0.0722*b) > 0.36
}

func PrimaryButtonStyle(accent uint32) ButtonStyle {
	dark := core.ResolveTheme(nil)
	light := core.ResolveLightTheme()
	if accent == 0 {
		accent = dark.AccentFill
	}
	fg := light.AccentText
	if isBrightColor(accent) {
		fg = dark.AccentText
	}
	hov := lightenColor(accent, 1.09)
	down := darkenColor(accent, 0.85)
	return ButtonStyle{
		Bg1: accent, Bg2: accent, Border: accent,
		HoverBg1: hov, HoverBg2: hov, HoverBdr: hov,
		DownBg1: down, DownBg2: down,
		TextColor: fg, Radius: 6, FontSize: 13, FontID: core.FontBold,
	}
}

func SecondaryButtonStyle(th *core.ThemePalette) ButtonStyle {
	th = core.ResolveTheme(th)
	return ButtonStyle{
		Bg1: th.SecBg1, Bg2: th.SecBg2, Border: th.SecBorder,
		HoverBg1: th.SecHover1, HoverBg2: th.SecHover2, HoverBdr: th.SecHoverBdr,
		DownBg1: th.SecDown1, DownBg2: th.SecDown2,
		TextColor: th.SecText, Radius: 6, FontSize: 13, FontID: core.FontBold,
	}
}

func scaleColor(c uint32, factor float32) uint32 {
	a := (c >> 24) & 0xFF
	r := float32((c>>16)&0xFF) * factor
	g := float32((c>>8)&0xFF) * factor
	b := float32(c&0xFF) * factor
	clamp := func(v float32) uint32 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint32(v)
	}
	return (a << 24) | (clamp(r) << 16) | (clamp(g) << 8) | clamp(b)
}

func darkenColor(c uint32, factor float32) uint32  { return scaleColor(c, factor) }
func lightenColor(c uint32, factor float32) uint32 { return scaleColor(c, factor) }

func DrawButton(u *render.UIBuilder, r core.Rect, label string, st ButtonStyle, in *core.InputSnapshot) (hovered bool) {
	if u == nil {
		return false
	}
	hovered = in != nil && !st.Disabled && r.Contains(float32(in.MouseX), float32(in.MouseY))
	c1, c2, bc := st.Bg1, st.Bg2, st.Border
	fg := st.TextColor
	icCol := st.IconColor
	if icCol == 0 {
		icCol = fg
	}
	if st.Disabled {
		c1 = core.WithAlpha(c1, 100)
		c2 = core.WithAlpha(c2, 100)
		bc = core.WithAlpha(bc, 90)
		fg = core.WithAlpha(fg, 128)
		icCol = core.WithAlpha(icCol, 128)
	} else if hovered {
		c1, c2, bc = st.HoverBg1, st.HoverBg2, st.HoverBdr
		if in.MouseDown {
			c1, c2 = st.DownBg1, st.DownBg2
		}
	}
	u.Rect(r.X, r.Y, r.W, r.H, c1, c2, bc, st.Radius, 1.25)
	if st.IconLeft == "" && st.IconRight == "" {
		u.TextCentered(r.X, r.Y, r.W, r.H, st.FontID, st.FontSize, fg, label)
		return hovered
	}

	iconSz := float32(15)
	if r.H < 30 {
		iconSz = 14
	}
	const gap = float32(6)

	var totalW float32
	parts := 0
	if st.IconLeft != "" {
		totalW += iconSz
		parts++
	}
	var tw, th float32
	if label != "" {
		tw, th = render.MeasureText(label, st.FontID, st.FontSize, u.Scale)
		if parts > 0 {
			totalW += gap
		}
		totalW += tw
		parts++
	}
	if st.IconRight != "" {
		if parts > 0 {
			totalW += gap
		}
		totalW += iconSz
	}

	x := r.X + (r.W-totalW)*0.5
	iy := r.Y + (r.H-iconSz)*0.5
	if st.IconLeft != "" {
		render.DrawIcon(u, st.IconLeft, x, iy, iconSz, icCol)
		x += iconSz + gap
	}
	if label != "" {
		u.Text(x, r.Y+(r.H-th)*0.5, st.FontID, st.FontSize, fg, label)
		x += tw + gap
	}
	if st.IconRight != "" {
		render.DrawIcon(u, st.IconRight, x, iy, iconSz, icCol)
	}
	return hovered
}
