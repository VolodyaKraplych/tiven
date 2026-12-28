//go:build android && cgo

package main

/*
#include <stdint.h>
*/
import "C"

import (
	"sync"
	"unsafe"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/remote"
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

type androidApp struct {
	theme       *core.ThemePalette
	i18n        *i18n.Bundle
	accent      uint32
	scale       float32
	topInset    float32
	bottomInset float32
	backendName string
	detail      string
	mirrorStat  string
	gpuMode     bool
	clicks      int
	lastFrameMs float32
	kbOpen      bool
	sb          core.StrBuf

	tabs     *widgets.Tabs
	input    *widgets.TextInput
	toggle   *widgets.Toggle
	slider   *widgets.Slider
	richText *widgets.RichText
	codeEd   *widgets.CodeEditor
	table    *widgets.DataTable
}

var (
	androidMu               sync.Mutex
	androidSurf             *render.AndroidSurface
	androidBuilder          *render.UIBuilder
	androidState            *androidApp
	androidMirror           *remote.Client
	androidMirrorHasF       bool
	androidMirrorW          int
	androidMirrorH          int
	androidMirrorScale      float32
	androidMirrorRawCmds    []render.DrawCmd
	androidMirrorText       []byte
	androidMirrorScaledCmds []render.DrawCmd
	androidMirrorLastW      float32
	androidMirrorLastH      float32
	androidMirrorLastTop    float32
	androidMirrorLastBot    float32
	androidKbReq            int32
	androidLastFocused      bool
)

//export TivenAndroidConnectMirror
func TivenAndroidConnectMirror(addrPtr *C.char) C.int {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidMirror != nil {
		_ = androidMirror.Close()
		androidMirror = nil
		androidMirrorHasF = false
	}
	addr := "127.0.0.1:7777"
	if addrPtr != nil {
		if s := C.GoString(addrPtr); s != "" {
			addr = s
		}
	}
	cli, err := remote.Dial(addr)
	if err != nil {
		if androidState != nil {
			androidState.mirrorStat = "Offline: " + err.Error()
		}
		return 0
	}
	androidMirror = cli
	androidMirrorHasF = false
	if androidState != nil {
		androidState.mirrorStat = "Live: " + addr
	}
	return 1
}

//export TivenAndroidDisconnectMirror
func TivenAndroidDisconnectMirror() {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidMirror != nil {
		_ = androidMirror.Close()
		androidMirror = nil
		androidMirrorHasF = false
	}
	if androidState != nil {
		androidState.mirrorStat = "Mirror disconnected"
	}
}

func main() {}

func newAndroidApp(backendName, detail string, scale float32, gpu bool) *androidApp {
	cols := []widgets.TableColumn{
		{Title: "Module", Width: 120, Sortable: true},
		{Title: "Status", Width: 88, IsBadge: true, Align: widgets.AlignCenter},
		{Title: "Mode", Width: 96, Monospace: true},
	}
	th := core.ThemeFor(false)
	bundle := i18n.NewDefault()
	bundle.SetLocale("uk")
	rows := []widgets.TableRow{
		{ID: 1, Cells: []string{"core/flex", "Active", "0 allocs"}, BadgeColor: th.Success},
		{ID: 2, Cells: []string{"render/gles3", "Active", "GPU SDF"}, BadgeColor: th.Info},
		{ID: 3, Cells: []string{"render/neon", "Ready", "CPU SIMD"}, BadgeColor: th.Warning},
		{ID: 4, Cells: []string{"widgets/code", "Ready", "0 allocs"}, BadgeColor: th.Success},
	}
	return &androidApp{
		theme:       th,
		i18n:        bundle,
		accent:      th.AccentFill,
		scale:       scale,
		topInset:    36,
		bottomInset: 18,
		backendName: backendName,
		detail:      detail,
		mirrorStat:  "Mirror idle (127.0.0.1:7777)",
		gpuMode:     gpu,
		tabs:        widgets.NewTabs("Overview", "Controls", "Docs", "Table"),
		input:       widgets.NewTextInput("Type UTF-8 / Кирилиця...", 14),
		toggle:      widgets.NewToggle("GPU Mode Hint", gpu),
		slider:      &widgets.Slider{Label: "Corner Radius", Min: 2, Max: 20, Value: 10, Unit: "px"},
		richText:    widgets.NewRichText("# tiven Android\n\nImmediate-mode UI on Go and C.\n\n- EGL/GLES3 and CPU rendering\n- Touch and IME input"),
		codeEd:      widgets.NewCodeEditor("go", "package main\n\nfunc main() {\n\tprintln(\"tiven\")\n}\n"),
		table:       widgets.NewDataTable(cols, rows),
	}
}

func (st *androidApp) anyTextFocused() bool {
	return (st.input != nil && st.input.Focused) || (st.codeEd != nil && st.codeEd.Focused)
}

//export TivenAndroidAttach
func TivenAndroidAttach(nativeWindow unsafe.Pointer, density C.float, threads C.int) C.int {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidSurf != nil {
		androidSurf.Close()
		androidSurf = nil
	}
	render.FontInit()
	androidSurf = render.AttachAndroidWindow(nativeWindow, float32(density), int(threads))
	if androidSurf == nil {
		return 0
	}
	if androidBuilder == nil {
		androidBuilder = render.NewUIBuilder(float32(density))
	}
	backendName := "android-neon"
	if androidSurf.IsGPU() {
		backendName = "android-gles3"
	}
	if androidState == nil {
		androidState = newAndroidApp(backendName, androidSurf.Detail(), float32(density), androidSurf.IsGPU())
	} else {
		androidState.backendName = backendName
		androidState.detail = androidSurf.Detail()
		androidState.scale = float32(density)
		androidState.gpuMode = androidSurf.IsGPU()
	}
	return 1
}

//export TivenAndroidTouch
func TivenAndroidTouch(action C.int, px C.float, py C.float, scrollDelta C.int) {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidSurf != nil {
		androidSurf.Touch(int(action), float32(px), float32(py), int(scrollDelta))
	}
}

//export TivenAndroidKey
func TivenAndroidKey(keyCode C.int, ch C.uint32_t) {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidSurf != nil {
		androidSurf.Key(int(keyCode), uint32(ch))
	}
}

//export TivenAndroidTextUTF8
func TivenAndroidTextUTF8(utf8Ptr *C.char, length C.int) {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidSurf != nil && utf8Ptr != nil && length > 0 {
		androidSurf.TextUTF8(unsafe.Pointer(utf8Ptr), int(length))
	}
}

//export TivenAndroidInsets
func TivenAndroidInsets(topPx C.int, bottomPx C.int, imePx C.int) {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidSurf != nil {
		androidSurf.SetInsets(int(topPx), int(bottomPx), int(imePx))
	}
}

//export TivenAndroidStep
func TivenAndroidStep(dtSec C.float) C.int {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidSurf == nil || androidBuilder == nil || androidState == nil {
		return 0
	}
	in := androidSurf.Poll()
	if in.Width <= 0 || in.Height <= 0 {
		return 0
	}
	st := androidState
	topDp, botDp, imeDp := androidSurf.InsetsDp()
	if topDp > 8 {
		st.topInset = topDp + 4
	}
	effBot := botDp
	if imeDp > effBot {
		effBot = imeDp
	}
	if effBot > 0 {
		st.bottomInset = effBot
	}
	st.scale = in.EffectiveScale()
	st.lastFrameMs = float32(androidSurf.LastFrameMs())

	w := float32(in.Width)
	h := float32(in.Height)
	pad := float32(14)
	hdrR := core.Rect{X: pad, Y: st.topInset, W: w - pad*2, H: 40}
	themeBtn := core.Rect{X: hdrR.X + hdrR.W - 68, Y: hdrR.Y + 4, W: 68, H: 32}
	langBtn := core.Rect{X: themeBtn.X - 66, Y: hdrR.Y + 4, W: 60, H: 32}
	gpuBtn := core.Rect{X: langBtn.X - 88, Y: hdrR.Y + 4, W: 82, H: 32}
	mirrorBtn := core.Rect{X: gpuBtn.X - 70, Y: hdrR.Y + 4, W: 64, H: 32}
	tabR := core.Rect{X: pad, Y: hdrR.Y + hdrR.H + 8, W: w - pad*2, H: 36}
	bodyR := core.Rect{X: pad, Y: tabR.Y + tabR.H + 10, W: w - pad*2, H: h - (tabR.Y + tabR.H + 10) - st.bottomInset - pad}
	if bodyR.H < 60 {
		bodyR.H = 60
	}

	if in.Clicked {
		mx, my := float32(in.MouseX), float32(in.MouseY)
		if mirrorBtn.Contains(mx, my) {
			if androidMirror != nil {
				_ = androidMirror.Close()
				androidMirror = nil
				androidMirrorHasF = false
				st.mirrorStat = "Mirror disconnected"
			} else if cli, err := remote.Dial("127.0.0.1:7777"); err == nil {
				androidMirror = cli
				androidMirrorHasF = false
				st.mirrorStat = "Live: 127.0.0.1:7777"
			} else {
				st.mirrorStat = "Offline: " + err.Error()
			}
		} else if langBtn.Contains(mx, my) {
			if st.i18n != nil && len(st.i18n.Locale()) >= 2 && st.i18n.Locale()[:2] == "uk" {
				st.i18n.SetLocale("en")
			} else {
				st.i18n.SetLocale("uk")
			}
		} else if themeBtn.Contains(mx, my) {
			st.theme = core.ThemeFor(!st.theme.IsLight)
			st.accent = st.theme.AccentFill
		} else if gpuBtn.Contains(mx, my) {
			newGPU := androidSurf.SetGPU(!androidSurf.IsGPU())
			st.gpuMode = newGPU
			if newGPU {
				st.backendName = "android-gles3"
			} else {
				st.backendName = "android-neon"
			}
			st.detail = androidSurf.Detail()
		}
	}
	if androidMirror != nil && androidMirror.Connected() {
		if in.KeyPressed == core.KeyEsc {
			_ = androidMirror.Close()
			androidMirror = nil
			androidMirrorHasF = false
			st.mirrorStat = "Mirror disconnected"
			return 0
		}
		physW := w * st.scale
		physH := h * st.scale
		availY := st.topInset * st.scale
		availH := max((h-st.topInset-st.bottomInset)*st.scale, 64)
		vt := remote.ComputeFitTransform(
			remote.FrameInfo{Width: androidMirrorW, Height: androidMirrorH, Scale: androidMirrorScale},
			core.Rect{X: 0, Y: availY, W: physW, H: availH},
		)

		hasNewFrame := false
		if info, ok := androidMirror.TakeLatestRaw(&androidMirrorRawCmds, &androidMirrorText); ok {
			androidMirrorW = info.Width
			androidMirrorH = info.Height
			androidMirrorScale = info.Scale
			androidMirrorHasF = true
			hasNewFrame = true
			vt = remote.ComputeFitTransform(info, core.Rect{X: 0, Y: availY, W: physW, H: availH})
		}

		if in.Clicked || in.MouseDown || in.ScrollY != 0 || in.KeyPressed != 0 || in.TextUTF8 != "" {
			hx, hy, inside := vt.InverseTouch(float32(in.MouseX)*st.scale, float32(in.MouseY)*st.scale)
			if inside || in.KeyPressed != 0 || in.TextUTF8 != "" {
				scroll := int32(0)
				if inside && vt.Scale > 0 && vt.SrcScale > 0 {
					scroll = int32(float32(in.ScrollY) / (vt.Scale * vt.SrcScale))
				}
				sendClick := in.Clicked && inside
				sendDown := in.MouseDown && inside
				_ = androidMirror.SendInput(remote.InputEvent{
					MouseX:     hx,
					MouseY:     hy,
					ScrollY:    scroll,
					KeyPressed: int32(in.KeyPressed),
					Mods:       int32(in.Mods),
					Width:      int32(androidMirrorW),
					Height:     int32(androidMirrorH),
					Scale:      androidMirrorScale,
					MouseDown:  sendDown,
					Clicked:    sendClick,
					TextUTF8:   in.TextUTF8,
				})
			}
		}

		if androidMirrorHasF {
			layoutChanged := physW != androidMirrorLastW || physH != androidMirrorLastH ||
				st.topInset != androidMirrorLastTop || st.bottomInset != androidMirrorLastBot
			if hasNewFrame || layoutChanged {
				androidMirrorLastW = physW
				androidMirrorLastH = physH
				androidMirrorLastTop = st.topInset
				androidMirrorLastBot = st.bottomInset
				vt.TransformCmds(&androidMirrorScaledCmds, androidMirrorRawCmds, physW, physH, st.theme.BgTop)
				androidBuilder.LoadRaw(st.scale, androidMirrorScaledCmds, androidMirrorText)
			}
			androidSurf.Render(androidBuilder)
			return 0
		}
	}

	if androidMirror == nil && in.KeyPressed == core.KeyEsc {
		if st.input != nil {
			st.input.Focused = false
		}
		if st.codeEd != nil {
			st.codeEd.Focused = false
		}
	}

	st.tabs.Update(tabR, &in)
	st.tabs.StepAnim(tabR, st.scale, float32(dtSec))

	u := androidBuilder
	u.Reset(st.scale)
	th := st.theme
	u.Rect(0, 0, w, h, th.BgTop, th.BgBot, 0, 0, 0)
	u.Text(hdrR.X, hdrR.Y+10, core.FontBold, 17, th.TextPrimary, "tiven")
	mirrorLbl := "Mirror"
	mirrorSt := widgets.SecondaryButtonStyle(th)
	if androidMirror != nil && androidMirror.Connected() {
		mirrorLbl = "Live"
		mirrorSt = widgets.SuccessButtonStyle()
	}
	widgets.DrawButton(u, mirrorBtn, mirrorLbl, mirrorSt, &in)
	gpuLabel := "NEON"
	if st.gpuMode {
		gpuLabel = "GLES3"
	}
	widgets.DrawButton(u, gpuBtn, gpuLabel, widgets.PrimaryButtonStyle(st.accent), &in)
	widgets.DrawButton(u, langBtn, st.i18n.T("studio.lang_button"), widgets.SecondaryButtonStyle(th), &in)
	themeLbl := "Light"
	if th.IsLight {
		themeLbl = "Dark"
	}
	widgets.DrawButton(u, themeBtn, themeLbl, widgets.SecondaryButtonStyle(th), &in)
	st.tabs.Draw(u, th, tabR, st.accent)

	u.Rect(bodyR.X, bodyR.Y, bodyR.W, bodyR.H, th.Surface, th.SurfaceBot, th.Border, st.slider.Value, 1)
	inner := core.Rect{X: bodyR.X + 12, Y: bodyR.Y + 12, W: bodyR.W - 24, H: bodyR.H - 24}

	switch st.tabs.Active {
	case 0:
		btnR := core.Rect{X: inner.X, Y: inner.Y + 78, W: 160, H: 40}
		if in.Clicked && btnR.Contains(float32(in.MouseX), float32(in.MouseY)) {
			st.clicks++
		}
		u.Text(inner.X, inner.Y+4, core.FontBold, 15, th.TextPrimary, st.backendName)
		stat := st.sb.Reset().Str("Frame: ").Float32(st.lastFrameMs, 2).Str(" ms  |  Clicks: ").Int(st.clicks).StringUnsafe()
		u.Text(inner.X, inner.Y+28, core.FontMono, 12, th.TextSecondary, stat)
		u.Text(inner.X, inner.Y+50, core.FontMono, 11, th.TextMuted, st.mirrorStat)
		widgets.DrawButton(u, btnR, "+1 Click", widgets.PrimaryButtonStyle(st.accent), &in)
	case 1:
		inR := core.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: 40}
		tgR := core.Rect{X: inner.X, Y: inner.Y + 54, W: inner.W, H: 36}
		slR := core.Rect{X: inner.X, Y: inner.Y + 104, W: inner.W, H: 48}
		st.input.Update(inR, &in)
		st.toggle.Update(tgR, &in)
		st.toggle.StepAnim(float32(dtSec))
		st.slider.Update(slR, &in)
		st.input.Draw(u, th, inR, st.accent)
		st.toggle.Draw(u, th, tgR, st.accent)
		st.slider.Draw(u, th, slR, st.accent)
	case 2:
		rtH := inner.H * 0.52
		st.richText.Draw(u, th, core.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: rtH}, st.accent)
		ceR := core.Rect{X: inner.X, Y: inner.Y + rtH + 8, W: inner.W, H: inner.H - rtH - 8}
		st.codeEd.Update(ceR, &in, st.scale)
		st.codeEd.Draw(u, th, ceR, st.accent)
	case 3:
		st.table.Update(inner, &in, 1.0)
		st.table.Draw(u, th, inner, st.accent, false)
	}

	focusedNow := st.anyTextFocused()
	if focusedNow != androidLastFocused {
		androidLastFocused = focusedNow
		st.kbOpen = focusedNow
		if focusedNow {
			androidKbReq = 1
		} else {
			androidKbReq = 2
		}
	}

	androidSurf.Render(u)
	req := androidKbReq
	androidKbReq = 0
	return C.int(req)
}

//export TivenAndroidDetach
func TivenAndroidDetach() {
	androidMu.Lock()
	defer androidMu.Unlock()
	if androidSurf != nil {
		androidSurf.Close()
		androidSurf = nil
	}
}
