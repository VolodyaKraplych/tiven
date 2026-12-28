package widgets

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Dropdown Widget (Trigger + core.Spring-Animated Floating Overlay Menu)

type Dropdown struct {
	Label    string
	Options  []string
	Selected int
	Open     bool
	HoverOpt int
	Hovered  bool
	openAnim core.Spring
}

func NewDropdown(label string, options []string, selected int) *Dropdown {
	return &Dropdown{
		Label:    label,
		Options:  options,
		Selected: selected,
		HoverOpt: -1,
		openAnim: core.NewSpring(0, 420, 32),
	}
}

func (dd *Dropdown) StepAnim(dt float32) bool {
	if dd.Open {
		dd.openAnim.Target = 1
	} else {
		dd.openAnim.Target = 0
	}
	return dd.openAnim.Step(dt)
}

func (dd *Dropdown) MenuRect(trigger core.Rect) core.Rect {
	itemH := float32(34)
	menuH := float32(len(dd.Options))*itemH + 8
	return core.Rect{X: trigger.X, Y: trigger.Y + trigger.H + 4, W: trigger.W, H: menuH}
}

func (dd *Dropdown) Update(trigger core.Rect, in *core.InputSnapshot) (changed bool, redraw bool, consumed bool) {
	hovTrigger := trigger.Contains(float32(in.MouseX), float32(in.MouseY))
	if hovTrigger != dd.Hovered {
		dd.Hovered = hovTrigger
		redraw = true
	}

	if dd.Open {
		menu := dd.MenuRect(trigger)
		inMenu := menu.Contains(float32(in.MouseX), float32(in.MouseY))
		newHov := -1
		if inMenu {
			idx := int((float32(in.MouseY) - (menu.Y + 4)) / 34.0)
			if idx >= 0 && idx < len(dd.Options) {
				newHov = idx
			}
		}
		if newHov != dd.HoverOpt {
			dd.HoverOpt = newHov
			redraw = true
		}

		if in.KeyPressed == core.KeyEsc {
			dd.Open = false
			dd.openAnim.Target = 0
			dd.HoverOpt = -1
			return false, true, true
		}

		if in.Clicked {
			if inMenu && newHov >= 0 && newHov < len(dd.Options) {
				if dd.Selected != newHov {
					dd.Selected = newHov
					changed = true
				}
				dd.Open = false
				dd.openAnim.Target = 0
				dd.HoverOpt = -1
				return changed, true, true
			}
			dd.Open = false
			dd.openAnim.Target = 0
			dd.HoverOpt = -1
			return false, true, true
		}
		return false, redraw, inMenu
	}

	if hovTrigger && in.Clicked {
		dd.Open = true
		dd.openAnim.Target = 1
		dd.HoverOpt = dd.Selected
		return false, true, true
	}
	return false, redraw, false
}

func (dd *Dropdown) UpdateFocused(trigger core.Rect, in *core.InputSnapshot, focused bool) (changed bool, redraw bool, consumed bool) {
	if focused && len(dd.Options) > 0 {
		activate := in.KeyPressed == core.KeyEnter || in.TextUTF8 == " "
		if dd.Open {
			switch {
			case in.KeyPressed == core.KeyEsc:
				dd.Open = false
				dd.openAnim.Target = 0
				dd.HoverOpt = -1
				return false, true, true
			case in.KeyPressed == core.KeyDown:
				if dd.HoverOpt < 0 {
					dd.HoverOpt = dd.Selected
				}
				dd.HoverOpt = (dd.HoverOpt + 1) % len(dd.Options)
				return false, true, true
			case in.KeyPressed == core.KeyUp:
				if dd.HoverOpt < 0 {
					dd.HoverOpt = dd.Selected
				}
				dd.HoverOpt = (dd.HoverOpt - 1 + len(dd.Options)) % len(dd.Options)
				return false, true, true
			case activate:
				if dd.HoverOpt >= 0 && dd.HoverOpt < len(dd.Options) && dd.Selected != dd.HoverOpt {
					dd.Selected = dd.HoverOpt
					changed = true
				}
				dd.Open = false
				dd.openAnim.Target = 0
				dd.HoverOpt = -1
				return changed, true, true
			}
		} else if activate {
			dd.Open = true
			dd.openAnim.Target = 1
			dd.HoverOpt = dd.Selected
			return false, true, true
		}
	}
	return dd.Update(trigger, in)
}

func (dd *Dropdown) DrawTrigger(u *render.UIBuilder, pal *core.ThemePalette, trigger core.Rect, accent uint32) {
	pal = core.ResolveTheme(pal)
	bg := pal.InputBg
	bdr := pal.InputBorder
	bw := float32(1.25)
	if dd.Open {
		bg = pal.Surface
		bdr = accent
		bw = 1.75
	} else if dd.Hovered {
		bdr = pal.TextMuted
	}
	u.Rect(trigger.X, trigger.Y, trigger.W, trigger.H, bg, 0, bdr, 6, bw)

	curText := ""
	if dd.Selected >= 0 && dd.Selected < len(dd.Options) {
		curText = dd.Options[dd.Selected]
	}
	_, th := render.MeasureText("AgЇ", core.FontSans, 14, u.Scale)
	u.Text(trigger.X+12, trigger.Y+(trigger.H-th)*0.5, core.FontSans, 14, pal.TextPrimary, curText)

	cx := trigger.X + trigger.W - 18
	cy := trigger.Y + trigger.H*0.5
	if dd.Open {
		u.Rect(cx-1.5, cy-3.5, 3, 2, accent, 0, 0, 1, 0)
		u.Rect(cx-3.5, cy-1.0, 7, 2, accent, 0, 0, 1, 0)
		u.Rect(cx-5.5, cy+1.5, 11, 2, accent, 0, 0, 1, 0)
	} else {
		u.Rect(cx-5.5, cy-3.5, 11, 2, accent, 0, 0, 1, 0)
		u.Rect(cx-3.5, cy-1.0, 7, 2, accent, 0, 0, 1, 0)
		u.Rect(cx-1.5, cy+1.5, 3, 2, accent, 0, 0, 1, 0)
	}
}

func (dd *Dropdown) DrawOverlay(u *render.UIBuilder, pal *core.ThemePalette, trigger core.Rect, accent uint32) {
	pal = core.ResolveTheme(pal)
	t := dd.openAnim.Pos
	if t <= 0.02 {
		return
	}
	if t > 1 {
		t = 1
	}
	menu := dd.MenuRect(trigger)
	visH := menu.H * t
	if visH < 8 {
		return
	}

	u.Shadow(menu.X, menu.Y+4, menu.W, visH, 8, 16, pal.ShadowColor)
	u.Glass(menu.X, menu.Y, menu.W, visH, pal.GlassTint, pal.GlassSheen, pal.GlassBorder, 8, 1.0)
	u.PushClip(menu.X+2, menu.Y+2, menu.W-4, visH-4)

	_, th := render.MeasureText("AgЇ", core.FontSans, 13, u.Scale)
	for i, opt := range dd.Options {
		oy := menu.Y + 4 + float32(i)*34
		itemRect := core.Rect{X: menu.X + 4, Y: oy, W: menu.W - 8, H: 32}
		isSel := (i == dd.Selected)
		isHov := (i == dd.HoverOpt)
		if isSel {
			u.Rect(itemRect.X, itemRect.Y, itemRect.W, itemRect.H, pal.RowSel1, 0, accent, 7, 1.0)
		} else if isHov {
			u.Rect(itemRect.X, itemRect.Y, itemRect.W, itemRect.H, pal.RowHover1, 0, 0, 7, 0)
		}
		col := pal.TextSecondary
		fontID := core.FontSans
		if isSel {
			col = pal.TextPrimary
			fontID = core.FontBold
		}
		u.Text(itemRect.X+10, itemRect.Y+(itemRect.H-th)*0.5, fontID, 13, col, opt)
		if isSel {
			u.Rect(itemRect.X+itemRect.W-18, itemRect.Y+(itemRect.H-8)*0.5, 8, 8, accent, 0, 0, 4, 0)
		}
	}
	u.PopClip()
}
