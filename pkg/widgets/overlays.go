package widgets

import (
	"strings"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Default CSD Window Bar (fallback when compositor has no SSD or --decor=csd)

const WindowBarHeight float32 = 36

// DetectResizeEdge checks if the pointer is on a CSD window border/corner (7px edges, 12px corners).
func DetectResizeEdge(mx, my, w, h float32, isCSD, isMax bool) (edge core.ResizeEdge, cursor core.CursorShape) {
	if !isCSD || isMax || w <= 40 || h <= 40 {
		return core.EdgeNone, core.CursorDefault
	}
	if mx < 0 || my < 0 || mx > w || my > h {
		return core.EdgeNone, core.CursorDefault
	}
	const edgePad = float32(7)
	const cornerPad = float32(12)
	left := mx < edgePad
	right := mx > w-edgePad
	top := my < edgePad
	bottom := my > h-edgePad

	// Expand corners slightly for easier diagonal grabbing
	if my < cornerPad && mx < cornerPad {
		return core.EdgeTopLeft, core.CursorResizeNW
	}
	if my < cornerPad && mx > w-cornerPad {
		return core.EdgeTopRight, core.CursorResizeNE
	}
	if my > h-cornerPad && mx < cornerPad {
		return core.EdgeBottomLeft, core.CursorResizeNE
	}
	if my > h-cornerPad && mx > w-cornerPad {
		return core.EdgeBottomRight, core.CursorResizeNW
	}
	if top {
		return core.EdgeTop, core.CursorResizeNS
	}
	if bottom {
		return core.EdgeBottom, core.CursorResizeNS
	}
	if left {
		return core.EdgeLeft, core.CursorResizeEW
	}
	if right {
		return core.EdgeRight, core.CursorResizeEW
	}
	return core.EdgeNone, core.CursorDefault
}

type WindowBar struct {
	Title         string
	IconName      string
	IconTexID     uint32
	FixedSize     bool
	CloseDisabled bool
	lastClickTime time.Time
}

// DetectResizeEdge disables edge resize detection when FixedSize is true.
func (wb *WindowBar) DetectResizeEdge(mx, my, w, h float32, isCSD, isMax bool) (core.ResizeEdge, core.CursorShape) {
	if wb != nil && wb.FixedSize {
		return core.EdgeNone, core.CursorDefault
	}
	return DetectResizeEdge(mx, my, w, h, isCSD, isMax)
}

func (wb *WindowBar) buttonRects(width float32) (minR, maxR, closeR core.Rect) {
	btnW := float32(38)
	btnH := float32(26)
	btnY := float32(5)
	closeR = core.Rect{X: width - btnW - 6, Y: btnY, W: btnW, H: btnH}
	if wb.FixedSize {
		minR = core.Rect{X: closeR.X - btnW - 4, Y: btnY, W: btnW, H: btnH}
		return
	}
	maxR = core.Rect{X: closeR.X - btnW - 4, Y: btnY, W: btnW, H: btnH}
	minR = core.Rect{X: maxR.X - btnW - 4, Y: btnY, W: btnW, H: btnH}
	return
}

func (wb *WindowBar) Update(width float32, in *core.InputSnapshot) (consumed bool, redraw bool) {
	if wb == nil || in == nil || !in.IsCSD {
		return false, false
	}
	minR, maxR, closeR := wb.buttonRects(width)
	mx, my := float32(in.MouseX), float32(in.MouseY)
	inBar := mx >= 0 && mx <= width && my >= 0 && my < WindowBarHeight
	if !inBar {
		return false, false
	}
	hovMin := minR.Contains(mx, my)
	hovMax := !wb.FixedSize && maxR.Contains(mx, my)
	hovClose := !wb.CloseDisabled && closeR.Contains(mx, my)

	if in.Clicked {
		if hovClose && in.WindowAction != nil {
			in.WindowAction(core.WinClose)
			return true, true
		}
		if hovMax && in.WindowAction != nil {
			in.WindowAction(core.WinToggleMax)
			return true, true
		}
		if hovMin && in.WindowAction != nil {
			in.WindowAction(core.WinMinimize)
			return true, true
		}
	}

	dragArea := core.Rect{X: 0, Y: 0, W: minR.X - 4, H: WindowBarHeight}
	if in.JustPressed() && dragArea.Contains(mx, my) {
		if !wb.FixedSize {
			now := time.Now()
			if now.Sub(wb.lastClickTime) < 350*time.Millisecond {
				wb.lastClickTime = time.Time{}
				if in.WindowAction != nil {
					in.WindowAction(core.WinToggleMax)
				}
				return true, true
			}
			wb.lastClickTime = now
		}
		if in.WindowAction != nil {
			in.WindowAction(core.WinMove)
		}
		return true, true
	}
	return true, hovMin || hovMax || hovClose
}

func (wb *WindowBar) Draw(u *render.UIBuilder, th *core.ThemePalette, width float32, in *core.InputSnapshot, accent uint32) {
	if wb == nil || u == nil || in == nil || !in.IsCSD {
		return
	}
	th = core.ResolveTheme(th)
	bar := core.Rect{X: 0, Y: 0, W: width, H: WindowBarHeight}
	u.Rect(bar.X, bar.Y, bar.W, bar.H, th.BarBg1, th.BarBg2, th.BarBorder, 0, 1.0)

	// App emblem on left (custom raster texture, custom SVG icon, or default "layers")
	if wb.IconTexID != 0 {
		u.Image(11, 9, 18, 18, wb.IconTexID, 0, 4)
	} else {
		ic := wb.IconName
		if ic == "" {
			ic = "layers"
		}
		render.DrawIcon(u, ic, 11, 9, 18, accent)
	}

	title := wb.Title
	if title == "" {
		title = "tiven"
	}
	u.Text(36, 10, core.FontBold, 13, th.TextPrimary, title)

	minR, maxR, closeR := wb.buttonRects(width)
	mx, my := float32(in.MouseX), float32(in.MouseY)
	hovMin := minR.Contains(mx, my)
	hovMax := !wb.FixedSize && maxR.Contains(mx, my)
	hovClose := !wb.CloseDisabled && closeR.Contains(mx, my)

	// Minimize (SDF bar)
	minBg := th.Transparent
	if hovMin {
		minBg = th.BarBtnHover
	}
	u.Rect(minR.X, minR.Y, minR.W, minR.H, minBg, minBg, 0, 6, 0)
	u.Rect(minR.X+13, minR.Y+13, 12, 2, th.BarFg, th.BarFg, 0, 1, 0)

	// Maximize / Restore (SDF outline box)
	if !wb.FixedSize {
		maxBg := th.Transparent
		if hovMax {
			maxBg = th.BarBtnHover
		}
		u.Rect(maxR.X, maxR.Y, maxR.W, maxR.H, maxBg, maxBg, 0, 6, 0)
		if in.IsMaximized {
			u.Rect(maxR.X+15, maxR.Y+7, 9, 9, th.Transparent, th.Transparent, th.BarFg, 1.5, 1.5)
			u.Rect(maxR.X+12, maxR.Y+10, 9, 9, th.BarBg1, th.BarBg1, th.BarFg, 1.5, 1.5)
		} else {
			u.Rect(maxR.X+13, maxR.Y+8, 12, 10, th.Transparent, th.Transparent, th.BarFg, 1.5, 1.5)
		}
	}

	// Close button
	closeBg := th.Transparent
	closeFg := th.BarFg
	if wb.CloseDisabled {
		closeFg = core.WithAlpha(th.TextMuted, 128)
	} else if hovClose {
		closeBg = th.CloseHoverBg
		closeFg = th.CloseHoverFg
	}
	u.Rect(closeR.X, closeR.Y, closeR.W, closeR.H, closeBg, closeBg, 0, 6, 0)
	cx0, cy0 := closeR.X+14, closeR.Y+8
	cx1, cy1 := closeR.X+24, closeR.Y+18
	u.Line(cx0, cy0, cx1, cy1, 1.7, closeFg)
	u.Line(cx1, cy0, cx0, cy1, 1.7, closeFg)
}

// Keyboard Focus Navigation (Tab / Shift+Tab / Enter / Space)

func DrawFocusRing(u *render.UIBuilder, r core.Rect, radius float32, accent uint32) {
	if accent == 0 {
		accent = core.ResolveTheme(nil).FocusRing
	}
	u.Rect(r.X-2, r.Y-2, r.W+4, r.H+4, 0, 0, accent, radius+2, 2.0)
}

// Z-Layer 1: Hover Tooltip (450 ms delay)

type TooltipManager struct {
	targetID   string
	text       string
	anchor     core.Rect
	hoverStart time.Time
	active     bool
	seenFrame  bool
}

func (tm *TooltipManager) BeginFrame() {
	tm.seenFrame = false
}

func (tm *TooltipManager) Hover(id string, r core.Rect, text string, in *core.InputSnapshot) {
	if !r.Contains(float32(in.MouseX), float32(in.MouseY)) {
		return
	}
	tm.seenFrame = true
	if tm.targetID != id {
		tm.targetID = id
		tm.text = text
		tm.anchor = r
		tm.hoverStart = time.Now()
		tm.active = false
	} else {
		tm.anchor = r
		tm.text = text
		if time.Since(tm.hoverStart) >= 450*time.Millisecond {
			tm.active = true
		}
	}
}

func (tm *TooltipManager) NeedsTimerWake() bool {
	return tm.seenFrame && !tm.active
}

func (tm *TooltipManager) Draw(u *render.UIBuilder, pal *core.ThemePalette, winW, winH float32, scale float32) {
	pal = core.ResolveTheme(pal)
	if !tm.seenFrame {
		tm.targetID = ""
		tm.active = false
		return
	}
	if !tm.active || tm.text == "" {
		return
	}
	tw, th := render.MeasureText(tm.text, core.FontSans, 12, scale)
	w := tw + 20
	h := th + 12
	if h < 28 {
		h = 28
	}
	x := tm.anchor.X + (tm.anchor.W-w)*0.5
	y := tm.anchor.Y - h - 8
	if y < 8 {
		y = tm.anchor.Y + tm.anchor.H + 8
	}
	if x < 8 {
		x = 8
	}
	if x+w > winW-8 {
		x = winW - w - 8
	}
	if y+h > winH-8 {
		y = winH - h - 8
	}
	// Soft shadow + card
	u.Shadow(x, y+3, w, h, 8, 12, pal.ShadowColor)
	u.Rect(x, y, w, h, pal.OverlayBg1, pal.OverlayBg2, pal.OverlayBdr, 8, 1.0)
	u.Text(x+10, y+(h-th)*0.5-1, core.FontSans, 12, pal.TextPrimary, tm.text)
}

// Z-Layer 2: Context Menu (Right-Click Popup)

type ContextMenuItem struct {
	Label     string
	Shortcut  string
	Separator bool
	Action    func()
}

type ContextMenu struct {
	Open            bool
	X, Y            float32
	Items           []ContextMenuItem
	hoverIdx        int
	anim            core.Spring
	openedThisFrame bool
	cachedW         float32
	cachedScale     float32
}

func NewContextMenu() *ContextMenu {
	return &ContextMenu{
		hoverIdx: -1,
		anim:     core.NewSpring(0, 420, 30),
	}
}

func (cm *ContextMenu) Show(x, y float32, items []ContextMenuItem) {
	cm.Open = true
	cm.X = x
	cm.Y = y
	cm.Items = items
	cm.hoverIdx = -1
	cm.cachedW = 0
	if cm.anim.Stiffness <= 0 {
		cm.anim = core.NewSpring(0, 420, 30)
	}
	cm.anim.Pos = 0.0
	cm.anim.Vel = 0.0
	cm.anim.Target = 1.0
	cm.openedThisFrame = true
}

func (cm *ContextMenu) Close() {
	cm.Open = false
	cm.hoverIdx = -1
}

func (cm *ContextMenu) ensureWidth(winW, scale float32) float32 {
	if scale <= 0.1 {
		scale = 1.0
	}
	if cm.cachedW == 0 || cm.cachedScale != scale {
		w := float32(220)
		for _, it := range cm.Items {
			if it.Separator {
				continue
			}
			lw, _ := render.MeasureText(it.Label, core.FontSans, 13, scale)
			need := float32(14) + lw + 14
			if it.Shortcut != "" {
				sw, _ := render.MeasureText(it.Shortcut, core.FontMono, 11, scale)
				need = float32(14) + lw + 24 + sw + 14
			}
			if need > w {
				w = need
			}
		}
		cm.cachedW = w
		cm.cachedScale = scale
	}
	w := cm.cachedW
	if winW > 32 && w > winW-16 {
		w = winW - 16
	}
	return w
}

func (cm *ContextMenu) menuRect(winW, winH, scale float32) core.Rect {
	w := cm.ensureWidth(winW, scale)
	h := float32(12)
	for _, it := range cm.Items {
		if it.Separator {
			h += 9
		} else {
			h += 30
		}
	}
	x, y := cm.X, cm.Y
	if x+w > winW-8 {
		x = winW - w - 8
	}
	if y+h > winH-8 {
		y = winH - h - 8
	}
	if x < 8 {
		x = 8
	}
	if y < 8 {
		y = 8
	}
	return core.Rect{X: x, Y: y, W: w, H: h}
}

func (cm *ContextMenu) Update(in *core.InputSnapshot, dt float32) (consumed bool, redraw bool) {
	if cm == nil || !cm.Open || in == nil {
		return false, false
	}
	if cm.anim.Step(dt) {
		redraw = true
	}
	if in.KeyPressed == core.KeyEsc {
		cm.Close()
		return true, true
	}
	r := cm.menuRect(float32(in.Width), float32(in.Height), in.EffectiveScale())
	mx, my := float32(in.MouseX), float32(in.MouseY)

	newHover := -1
	if r.Contains(mx, my) {
		cy := r.Y + 6
		for i, it := range cm.Items {
			if it.Separator {
				cy += 9
				continue
			}
			ir := core.Rect{X: r.X + 4, Y: cy, W: r.W - 8, H: 28}
			if ir.Contains(mx, my) {
				newHover = i
				break
			}
			cy += 30
		}
	}
	if newHover != cm.hoverIdx {
		cm.hoverIdx = newHover
		redraw = true
	}

	if cm.openedThisFrame {
		cm.openedThisFrame = false
		return r.Contains(mx, my), redraw
	}
	if in.Clicked {
		if newHover >= 0 && newHover < len(cm.Items) {
			act := cm.Items[newHover].Action
			cm.Close()
			if act != nil {
				act()
			}
			return true, true
		}
		cm.Close()
		return true, true
	}
	return r.Contains(mx, my), redraw
}

func (cm *ContextMenu) Draw(u *render.UIBuilder, pal *core.ThemePalette, winW, winH float32, accent uint32) {
	pal = core.ResolveTheme(pal)
	if !cm.Open {
		return
	}
	r := cm.menuRect(winW, winH, u.Scale)
	t := cm.anim.Pos
	if t < 0.05 {
		t = 0.05
	}
	if t > 1.0 {
		t = 1.0
	}
	curH := r.H * (0.85 + 0.15*t)

	u.Shadow(r.X, r.Y+6, r.W, curH, 10, 18, pal.ShadowColor)
	u.Glass(r.X, r.Y, r.W, curH, pal.GlassTint, pal.GlassSheen, pal.GlassBorder, 10, 1.0)

	u.PushClip(r.X, r.Y, r.W, curH)
	cy := r.Y + 6
	for i, it := range cm.Items {
		if it.Separator {
			u.Rect(r.X+10, cy+4, r.W-20, 1, pal.OverlaySep, pal.OverlaySep, 0, 0, 0)
			cy += 9
			continue
		}
		if i == cm.hoverIdx {
			u.Rect(r.X+5, cy, r.W-10, 28, accent, accent, 0, 6, 0)
		}
		fg := pal.TextPrimary
		scFg := pal.TextMuted
		if i == cm.hoverIdx {
			fg = pal.AccentText
			scFg = pal.AccentText
		}
		u.Text(r.X+14, cy+6, core.FontSans, 13, fg, it.Label)
		if it.Shortcut != "" {
			sw, _ := render.MeasureText(it.Shortcut, core.FontMono, 11, u.Scale)
			u.Text(r.X+r.W-sw-14, cy+7, core.FontMono, 11, scFg, it.Shortcut)
		}
		cy += 30
	}
	u.PopClip()
}

// Z-Layer 3: Modal Dialog

// ModalOptions configures a ModalDialog shown via Show.
type ModalOptions struct {
	Title        string
	Body         string
	ConfirmLabel string
	CancelLabel  string
	Danger       bool
	TexID        uint32
	OnConfirm    func()
	OnCancel     func()
}

type ModalDialog struct {
	Open            bool
	Title           string
	Body            string
	ConfirmLabel    string
	CancelLabel     string
	Danger          bool
	TexID           uint32
	I18n            *i18n.Bundle
	OnConfirm       func()
	OnCancel        func()
	anim            core.Spring
	openedThisFrame bool
	waitRelease     bool
	backdropPressed bool
}

func NewModalDialog() *ModalDialog {
	return &ModalDialog{
		anim: core.NewSpring(0, 340, 28),
	}
}

// Show opens the modal dialog configured by opts.
func (md *ModalDialog) Show(opts ModalOptions) {
	md.Open = true
	md.Title = opts.Title
	md.Body = opts.Body
	md.ConfirmLabel = opts.ConfirmLabel
	md.CancelLabel = opts.CancelLabel
	md.Danger = opts.Danger
	md.TexID = opts.TexID
	md.OnConfirm = opts.OnConfirm
	md.OnCancel = opts.OnCancel
	if md.anim.Stiffness <= 0 {
		md.anim = core.NewSpring(0, 340, 28)
	}
	md.anim.Pos = 0.0
	md.anim.Vel = 0.0
	md.anim.Target = 1.0
	md.openedThisFrame = true
	md.waitRelease = false
	md.backdropPressed = false
}

func (md *ModalDialog) Close() {
	md.Open = false
	md.openedThisFrame = false
	md.waitRelease = false
	md.backdropPressed = false
}

func (md *ModalDialog) cancel() {
	cb := md.OnCancel
	md.Close()
	if cb != nil {
		cb()
	}
}

func (md *ModalDialog) bodyLines() int {
	if md.Body == "" {
		return 0
	}
	n := 1
	for i := range len(md.Body) {
		if md.Body[i] == '\n' {
			n++
		}
	}
	return min(n, 6)
}

func (md *ModalDialog) cardRect(winW, winH float32) core.Rect {
	w := float32(460)
	h := float32(190)
	if md.TexID != 0 {
		h = 310
	} else if lines := md.bodyLines(); lines > 2 {
		h += float32(lines-2) * 19
	}
	if w > winW-32 {
		w = winW - 32
	}
	return core.Rect{X: (winW - w) * 0.5, Y: (winH - h) * 0.5, W: w, H: h}
}

// HandleBackdrop guards against closing on the opening click/release and only
// signals backdrop dismissal after a distinct MouseDown+MouseUp outside card.
// When ready is false, callers must ignore key/button/backdrop input for this frame.
func (md *ModalDialog) HandleBackdrop(card core.Rect, in *core.InputSnapshot) (ready bool, dismissBackdrop bool) {
	if !md.Open || in == nil {
		return false, false
	}
	if md.openedThisFrame {
		md.openedThisFrame = false
		if in.MouseDown {
			md.waitRelease = true
		}
		md.backdropPressed = false
		return false, false
	}
	if md.waitRelease {
		if !in.MouseDown {
			md.waitRelease = false
		}
		md.backdropPressed = false
		return false, false
	}
	inside := card.Contains(float32(in.MouseX), float32(in.MouseY))
	if in.JustPressed() {
		md.backdropPressed = !inside
	}
	if in.Clicked {
		dismiss := !inside && md.backdropPressed
		md.backdropPressed = false
		return true, dismiss
	}
	if !in.MouseDown {
		md.backdropPressed = false
	}
	return true, false
}

func (md *ModalDialog) Update(in *core.InputSnapshot, dt float32) (consumed bool, redraw bool) {
	if md == nil || !md.Open || in == nil {
		return false, false
	}
	if md.anim.Step(dt) {
		redraw = true
	}
	card := md.cardRect(float32(in.Width), float32(in.Height))
	ready, dismissBackdrop := md.HandleBackdrop(card, in)
	if !ready {
		return true, true
	}
	if in.KeyPressed == core.KeyEsc {
		md.cancel()
		return true, true
	}
	mx, my := float32(in.MouseX), float32(in.MouseY)

	confirmBtn := core.Rect{X: card.X + card.W - 144, Y: card.Y + card.H - 48, W: 128, H: 34}
	cancelBtn := core.Rect{X: confirmBtn.X - 108, Y: card.Y + card.H - 48, W: 98, H: 34}

	if in.KeyPressed == core.KeyEnter {
		cb := md.OnConfirm
		md.Close()
		if cb != nil {
			cb()
		}
		return true, true
	}

	if in.Clicked {
		if confirmBtn.Contains(mx, my) {
			cb := md.OnConfirm
			md.Close()
			if cb != nil {
				cb()
			}
			return true, true
		}
		if cancelBtn.Contains(mx, my) || dismissBackdrop {
			md.cancel()
			return true, true
		}
	}
	return true, redraw || in.MouseDown
}

func (md *ModalDialog) Draw(u *render.UIBuilder, pal *core.ThemePalette, winW, winH float32, in *core.InputSnapshot, accent uint32) {
	pal = core.ResolveTheme(pal)
	if !md.Open {
		return
	}
	t := md.anim.Pos
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	// Translucent backdrop
	baseAlpha := uint8((pal.OverlayScrim >> 24) & 255)
	alpha := uint8(float32(baseAlpha) * t)
	scrim := core.WithAlpha(pal.OverlayScrim, alpha)
	u.Rect(0, 0, winW, winH, scrim, scrim, 0, 0, 0)

	card := md.cardRect(winW, winH)
	card.Y += (1.0 - t) * 18.0

	u.Shadow(card.X, card.Y+8, card.W, card.H, 10, 22, pal.ShadowColor)
	u.Rect(card.X, card.Y, card.W, card.H, pal.OverlayBg1, pal.OverlayBg2, pal.OverlayBdr, 10, 1.0)

	u.Text(card.X+20, card.Y+18, core.FontBold, 16, pal.TextPrimary, md.Title)

	// Multi-line body rendering
	by := card.Y + 46
	rem := md.Body
	for i := 0; rem != "" && i < 6; i++ {
		seg := rem
		if nl := strings.IndexByte(rem, '\n'); nl >= 0 {
			seg = rem[:nl]
			rem = rem[nl+1:]
		} else {
			rem = ""
		}
		u.PushClip(card.X+20, by-2, card.W-40, 20)
		u.Text(card.X+20, by, core.FontSans, 13, pal.TextMuted, seg)
		u.PopClip()
		by += 19
	}

	if md.TexID != 0 {
		imgR := core.Rect{X: card.X + 20, Y: card.Y + 76, W: card.W - 40, H: 164}
		u.Image(imgR.X, imgR.Y, imgR.W, imgR.H, md.TexID, pal.KnobBg, 8)
		u.Rect(imgR.X, imgR.Y, imgR.W, imgR.H, pal.Transparent, pal.Transparent, pal.Border, 8, 1.0)
	}

	confirmLbl := md.ConfirmLabel
	cancelLbl := md.CancelLabel
	if confirmLbl == "" || cancelLbl == "" {
		loc := i18n.Resolve(md.I18n)
		if confirmLbl == "" {
			confirmLbl = loc.T("dialog.confirm")
		}
		if cancelLbl == "" {
			cancelLbl = loc.T("dialog.close")
		}
	}
	confirmBtn := core.Rect{X: card.X + card.W - 144, Y: card.Y + card.H - 48, W: 128, H: 34}
	cancelBtn := core.Rect{X: confirmBtn.X - 108, Y: card.Y + card.H - 48, W: 98, H: 34}
	DrawButton(u, cancelBtn, cancelLbl, SecondaryButtonStyle(pal), in)
	confirmStyle := PrimaryButtonStyle(accent)
	if md.Danger {
		confirmStyle = DangerButtonStyle()
	}
	DrawButton(u, confirmBtn, confirmLbl, confirmStyle, in)
}

func (tm *TooltipManager) Active() bool { return tm != nil && tm.active }
