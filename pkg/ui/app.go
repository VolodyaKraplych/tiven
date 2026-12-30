package ui

import (
	"fmt"
	"math"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	intplatform "github.com/VolodyaKraplych/tiven/internal/platform"
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/platform"
	"github.com/VolodyaKraplych/tiven/pkg/remote"
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

// Config configures a native desktop application window powered by tiven.
type Config struct {
	Title          string
	AppID          string // default "tiven" (Wayland xdg_toplevel app_id / Linux desktop id)
	AppIcon        []byte // optional PNG/JPEG bytes for window & CSD WindowBar icon
	AppIconPath    string // optional path to PNG/JPEG icon file
	AppIconName    string // optional registered SVG icon name for CSD WindowBar emblem
	Width          int
	Height         int
	FixedSize      bool
	CloseDisabled  bool
	MinWidth       int
	MinHeight      int
	MaxWidth       int
	MaxHeight      int
	Backend        string // "auto", "wayland-shm", "wayland-egl", "wayland-vk", "x11-shm", "headless"
	Decor          DecorMode
	Threads        int
	VSync          bool
	Light          bool
	Accent         uint32
	Locale         string       // "", "auto", "uk", "en", etc.
	I18n           *i18n.Bundle // optional custom catalog bundle
	MirrorAddr     string       // optional TCP listen addr (e.g. ":7777") for live command-buffer streaming
	ReducedMotion  bool         // when true, animations snap immediately to final state without extra frames
	EnableDevTools bool         // opt-in F12 Time-Travel DevTools overlay (also enabled via TIVEN_DEVTOOLS=1)
	OnCloseRequest func() bool  // called on user/OS close requests; returning false cancels close
}

func devToolsEnabled(cfg Config) bool {
	return cfg.EnableDevTools || os.Getenv("TIVEN_DEVTOOLS") == "1"
}

// Context provides a clean, zero-allocation immediate-mode API inside the frame callback.
type Context struct {
	Builder       *render.UIBuilder
	Input         *core.InputSnapshot
	Theme         *core.ThemePalette
	I18n          *i18n.Bundle
	Focus         *core.FocusManager
	Inspector     *core.LayoutInspector
	Accent        uint32
	Width         float32
	Height        float32
	Top           float32 // 0 when OS provides native SSD titlebar; WindowBarHeight (36) when CSD is active
	Scale         float32
	BackendName   string
	Detail        string
	LastStats     render.FrameStats
	deltaTime     float32
	ReducedMotion bool
	DevTools      *widgets.DevToolsOverlay
	Toasts        *widgets.ToastManager
	SB            core.StrBuf

	windows        *intplatform.MultiWindowManager
	winBar         *widgets.WindowBar
	pendingCtxMenu *widgets.ContextMenu
	pendingModal   *widgets.ModalDialog
	closeSelf      func()
	onCloseRequest func() bool
	setCursor      func(core.CursorShape)
	setVSync       func(bool)
	setTitle       func(string)
	windowTitle    string
	vsync          bool
	customAccent   bool
	splitDragID    string
	animating      bool
	nextWakeMs     int
	screenshotPath string
	droppedFiles   []string
	imeActive      bool
	imeRect        core.Rect
	lastIMEActive  bool
	lastIMERect    core.Rect
	stateFile      string
	stateStore     *stateStore
	stateBindings  []stateBinding
}

// RequestFrame signals that an animation or scroll inertia is active so the loop stays responsive.
func (c *Context) RequestFrame() {
	if c != nil {
		c.animating = true
	}
}

// DT returns the current frame delta time clamped to [0.001, 0.05] seconds.
func (c *Context) DT() float32 {
	if c == nil || c.deltaTime <= 0 {
		return 0.016
	}
	if c.deltaTime > 0.05 {
		return 0.05
	}
	return c.deltaTime
}

// SetDT sets the frame delta time (intended for headless tests and custom event loops).
func (c *Context) SetDT(dt float32) {
	if c != nil {
		c.deltaTime = dt
	}
}

// IsAnimating reports whether any animation requested another frame on this pass.
func (c *Context) IsAnimating() bool {
	return c != nil && c.animating
}

// StepTween advances a value-type Tween using the context's clamped DT and ReducedMotion flag.
func (c *Context) StepTween(t *core.Tween) float32 {
	if t == nil {
		return 0
	}
	val, active := t.Step(c.DT(), c.ReducedMotion)
	if active {
		c.RequestFrame()
	}
	return val
}

// StepAnimFloat advances a value-type AnimFloat using the context's clamped DT and ReducedMotion flag.
func (c *Context) StepAnimFloat(a *core.AnimFloat) float32 {
	if a == nil {
		return 0
	}
	val, active := a.Step(c.DT(), c.ReducedMotion)
	if active {
		c.RequestFrame()
	}
	return val
}

// PushOpacity multiplies the active builder opacity stack (fixed 8 levels, zero allocations).
func (c *Context) PushOpacity(alpha float32) {
	if c != nil && c.Builder != nil {
		c.Builder.PushOpacity(alpha)
	}
}

// PopOpacity restores the previous builder opacity multiplier.
func (c *Context) PopOpacity() {
	if c != nil && c.Builder != nil {
		c.Builder.PopOpacity()
	}
}

func (c *Context) requestWakeAfterMs(ms int) {
	if c == nil || ms <= 0 {
		return
	}
	if c.nextWakeMs == 0 || ms < c.nextWakeMs {
		c.nextWakeMs = ms
	}
}

func effectiveWaitMs(baseWait, nextWakeMs int) int {
	if nextWakeMs > 0 && nextWakeMs < baseWait {
		return nextWakeMs
	}
	return baseWait
}

func inputTriggersRedraw(in *core.InputSnapshot) bool {
	if in == nil {
		return false
	}
	return in.Resized ||
		in.Clicked ||
		in.RightClicked ||
		in.JustPressed() ||
		in.PrevDown != in.MouseDown ||
		in.KeyPressed != 0 ||
		in.TextUTF8 != "" ||
		in.ScrollY != 0
}

func frameWaitMs(animating, vsync, frameReady, hasSecondary bool, dirtyTiles, dirtyW int, presentMs, frameElapsedMs float64) int {
	if hasSecondary {
		return 2
	}
	if animating {
		if vsync && !frameReady {
			return 4
		}
		if vsync && (dirtyTiles > 0 || presentMs >= 4.0) {
			return 0
		}
		renderMs := int(math.Ceil(frameElapsedMs))
		if renderMs < 0 {
			renderMs = 0
		}
		wait := 16 - renderMs
		if wait < 1 {
			return 1
		}
		return wait
	}
	if dirtyTiles == 0 && dirtyW == 0 {
		// Idle sleep (0% CPU); native backends wake immediately on OS input.
		return 250
	}
	return 1
}

// Toast queues a frosted-glass toast notification rendered in the final overlay pass above all content.
func (c *Context) Toast(kind ToastKind, title, body string) {
	if c == nil {
		return
	}
	if c.Toasts == nil {
		c.Toasts = widgets.NewToastManager()
	}
	c.Toasts.Push(kind, title, body, 0)
	c.RequestFrame()
}

// SaveScreenshot schedules a lossless PNG export of the current rendered frame (works on all backends).
func (c *Context) SaveScreenshot(path string) {
	c.screenshotPath = path
}

// SetVSync toggles VSync at runtime on supported backends (wayland-vk, wayland-egl, wayland-shm).
func (c *Context) SetVSync(on bool) {
	c.vsync = on
	if c.setVSync != nil {
		c.setVSync(on)
	}
}

// SetWindowTitle updates the window title in both the CSD WindowBar and the native OS window.
// Repeated calls with the same title are a zero-allocation no-op.
func (c *Context) SetWindowTitle(title string) {
	if c == nil || title == "" || c.windowTitle == title {
		return
	}
	c.windowTitle = title
	if c.winBar != nil {
		c.winBar.Title = title
	}
	if c.setTitle != nil {
		c.setTitle(title)
	}
}

// ContentRect returns the usable client area below any active CSD titlebar, inset by pad.
func (c *Context) ContentRect(pad float32) Rect {
	if c == nil {
		return Rect{}
	}
	w := c.Width - pad*2
	h := c.Height - c.Top - pad*2
	if w < 10 {
		w = 10
	}
	if h < 10 {
		h = 10
	}
	return Rect{X: pad, Y: c.Top + pad, W: w, H: h}
}

// Run opens a native OS window and drives the event and render loop.
// Automatically uses native OS SSD titlebars when supported, and falls back to a draggable,
// resizable CSD WindowBar (e.g. on GNOME Wayland), Tab/Shift+Tab focus rings, live Flex Inspector,
// and multi-window dialogs.
func resolveOpenOptions(cfg Config, backend string) render.OpenOptions {
	title := cfg.Title
	if title == "" {
		title = "tiven"
	}
	w := cfg.Width
	if w <= 0 {
		w = 900
	}
	h := cfg.Height
	if h <= 0 {
		h = 600
	}
	threads := cfg.Threads
	if threads <= 0 {
		threads = min(runtime.NumCPU(), 8)
	}
	opts := render.OpenOptions{
		Backend: backend,
		Width:   w,
		Height:  h,
		Title:   title,
		Threads: threads,
		VSync:   cfg.VSync,
		Decor:   cfg.Decor,
	}
	if cfg.FixedSize {
		opts.Resizable = false
		opts.MinWidth = w
		opts.MinHeight = h
		opts.MaxWidth = w
		opts.MaxHeight = h
	} else {
		opts.Resizable = true
		opts.MinWidth = cfg.MinWidth
		opts.MinHeight = cfg.MinHeight
		opts.MaxWidth = cfg.MaxWidth
		opts.MaxHeight = cfg.MaxHeight
		if opts.MinWidth > 0 && opts.MaxWidth > 0 && opts.MinWidth > opts.MaxWidth {
			opts.MaxWidth = opts.MinWidth
		}
		if opts.MinHeight > 0 && opts.MaxHeight > 0 && opts.MinHeight > opts.MaxHeight {
			opts.MaxHeight = opts.MinHeight
		}
	}
	return opts
}

func Run(cfg Config, frame func(ctx *Context)) error {
	if cfg.Title == "" {
		cfg.Title = "tiven"
	}
	if cfg.Width <= 0 {
		cfg.Width = 900
	}
	if cfg.Height <= 0 {
		cfg.Height = 600
	}
	if cfg.Threads <= 0 {
		cfg.Threads = min(runtime.NumCPU(), 8)
	}
	theme := core.ThemeFor(cfg.Light)
	customAccent := cfg.Accent != 0
	if !customAccent {
		cfg.Accent = theme.AccentFill
	}

	render.FontInit()
	defer render.FontShutdown()

	reqBackend := cfg.Backend
	if reqBackend == "" || reqBackend == "auto" {
		reqBackend, _ = render.DetectOptimalBackend()
	}
	b, err := render.Open(resolveOpenOptions(cfg, reqBackend))
	if err != nil {
		if reqBackend == "drm" || reqBackend == "drm-kms" {
			return fmt.Errorf("ui.Run: %w", err)
		}
		for _, cand := range []string{"wayland-shm", "x11-shm", "headless"} {
			if cand == reqBackend {
				continue
			}
			if b2, _ := render.Open(resolveOpenOptions(cfg, cand)); b2 != nil {
				b = b2
				reqBackend = cand
				break
			}
		}
		if b == nil {
			return fmt.Errorf("ui.Run: %w", err)
		}
	}
	defer b.Close()

	builder := render.NewUIBuilder(1.0)
	var in core.InputSnapshot
	bundle := cfg.I18n
	if bundle == nil {
		bundle = i18n.NewDefault()
	}
	if cfg.Locale == "" || strings.EqualFold(cfg.Locale, "auto") {
		if sysLoc := i18n.DetectSystemLocale(); sysLoc != "" {
			bundle.SetLocale(sysLoc)
		}
	} else {
		bundle.SetLocale(cfg.Locale)
	}

	dev := widgets.NewDevToolsOverlay()
	dev.Enabled = devToolsEnabled(cfg)
	dev.I18n = bundle
	toasts := widgets.NewToastManager()
	appID := cfg.AppID
	if appID == "" {
		appID = "tiven"
	}
	b.SetAppID(appID)

	var appIconTexID uint32
	iconBytes := cfg.AppIcon
	if len(iconBytes) == 0 && cfg.AppIconPath != "" {
		if data, rerr := os.ReadFile(cfg.AppIconPath); rerr == nil {
			iconBytes = data
		}
	}
	if len(iconBytes) > 0 {
		if iw, ih, rgba, derr := render.DecodeImageBytes(iconBytes); derr == nil {
			b.SetWindowIcon(iw, ih, rgba)
			appIconTexID = render.TextureCreate(iw, ih, rgba)
		}
	}
	if appIconTexID != 0 {
		defer render.TextureDestroy(appIconTexID)
	}

	winBar := &widgets.WindowBar{
		Title:         cfg.Title,
		IconName:      cfg.AppIconName,
		IconTexID:     appIconTexID,
		FixedSize:     cfg.FixedSize,
		CloseDisabled: cfg.CloseDisabled,
	}
	focus := &core.FocusManager{}
	insp := core.NewLayoutInspector()
	mwm := intplatform.NewMultiWindowManager()
	defer mwm.CloseAll()
	intplatform.A11yInit(cfg.Title)
	defer intplatform.A11yShutdown()
	lastA11yID := ""

	var mirrorSrv *remote.Server
	if cfg.MirrorAddr != "" {
		srv, lerr := remote.Listen(cfg.MirrorAddr)
		if lerr != nil {
			return fmt.Errorf("ui.Run: mirror listen %s failed: %w", cfg.MirrorAddr, lerr)
		}
		mirrorSrv = srv
		defer mirrorSrv.Close()
	}

	// Hoist method values outside the render loop to avoid per-frame allocations.
	shouldQuit := false
	var ctx *Context
	winAction := func(a core.WindowAction) {
		if a == core.WinClose {
			ctx.RequestClose()
			return
		}
		b.WindowAction(a)
	}
	winResize := b.WindowResize
	setCursor := b.SetCursor
	setVSync := b.SetVSync
	setTitle := b.SetWindowTitle

	stateFile := os.Getenv("TIVEN_STATE_FILE")
	stStore, _ := loadStateFile(stateFile)
	ctx = &Context{
		Builder:        builder,
		Input:          &in,
		Theme:          theme,
		I18n:           bundle,
		Focus:          focus,
		Inspector:      insp,
		Accent:         cfg.Accent,
		BackendName:    reqBackend,
		Detail:         b.Detail,
		DevTools:       dev,
		Toasts:         toasts,
		windows:        mwm,
		winBar:         winBar,
		closeSelf:      func() { shouldQuit = true },
		onCloseRequest: cfg.OnCloseRequest,
		setCursor:      setCursor,
		setVSync:       setVSync,
		setTitle:       setTitle,
		windowTitle:    cfg.Title,
		vsync:          cfg.VSync,
		ReducedMotion:  cfg.ReducedMotion || os.Getenv("TIVEN_REDUCED_MOTION") == "1",
		customAccent:   customAccent,
		stateFile:      stateFile,
		stateStore:     stStore,
	}
	defer ctx.SaveState()

	var sigQuit atomic.Bool
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	sigDone := make(chan struct{})
	defer func() {
		signal.Stop(sigCh)
		close(sigDone)
	}()
	go func() {
		select {
		case <-sigCh:
			sigQuit.Store(true)
		case <-sigDone:
		}
	}()

	lastFrame := time.Now()
	for !shouldQuit && !sigQuit.Load() {
		now := time.Now()
		dt := float32(now.Sub(lastFrame).Seconds())
		lastFrame = now
		if dt < 0.001 {
			dt = 0.001
		} else if dt > 0.05 {
			dt = 0.05
		}
		ctx.deltaTime = dt
		ctx.animating = false
		ctx.nextWakeMs = 0

		b.Poll(&in)
		if mirrorSrv != nil {
			mirrorSrv.DrainInput(&in)
		}
		if inputTriggersRedraw(&in) {
			ctx.RequestFrame()
		}
		if in.DndDropped {
			if raw := b.DndTake(); raw != "" {
				files, _ := platform.ParseDroppedPayload(raw)
				ctx.droppedFiles = append(ctx.droppedFiles[:0], files...)
				in.DroppedFiles = ctx.droppedFiles
			} else {
				in.DroppedFiles = nil
			}
		} else {
			in.DroppedFiles = nil
		}
		in.WindowAction = winAction
		in.WindowResize = winResize
		if in.ShouldClose {
			in.ShouldClose = false
			ctx.RequestClose()
		}
		if shouldQuit {
			break
		}
		if in.Width <= 0 || in.Height <= 0 {
			mwm.StepAll(false)
			b.WaitEvents(16)
			continue
		}

		ctx.Width = float32(in.Width)
		ctx.Height = float32(in.Height)
		ctx.Scale = in.EffectiveScale()
		if ctx.Theme == nil {
			ctx.Theme = core.ThemeFor(false)
		}
		if in.IsCSD {
			ctx.Top = widgets.WindowBarHeight
		} else {
			ctx.Top = 0
		}

		// Automatic CSD edge/corner resize + titlebar drag/min/max/close
		resEdge, resCursor := winBar.DetectResizeEdge(float32(in.MouseX), float32(in.MouseY), ctx.Width, ctx.Height, in.IsCSD, in.IsMaximized)
		setCursor(resCursor)
		wbConsumed := false
		if resEdge != core.EdgeNone && in.JustPressed() && in.WindowResize != nil {
			in.WindowResize(resEdge)
			wbConsumed = true
		} else if in.IsCSD {
			wbConsumed, _ = winBar.Update(ctx.Width, &in)
			if shouldQuit {
				break
			}
		}

		devConsumed := dev.Update(ctx.Width, ctx.Height, &in)
		toastOffset := float32(0)
		if dev.Open {
			toastOffset = dev.PanelRect(ctx.Width, ctx.Height).H + 12
		}
		toastConsumed := toasts.UpdateWithBottomOffset(ctx.Width, ctx.Height, toastOffset, &in)
		focus.BeginFrame(&in, dev.Open)
		insp.Enabled = dev.Open && dev.ShowFlex
		insp.Reset()

		builder.Reset(ctx.Scale)
		builder.Rect(0, 0, ctx.Width, ctx.Height, ctx.Theme.BgTop, ctx.Theme.BgBot, 0, 0, 0)
		ctx.pendingCtxMenu = nil
		ctx.pendingModal = nil
		ctx.imeActive = false
		ctx.imeRect = core.Rect{}

		if wbConsumed || devConsumed || toastConsumed {
			savedClick := in.Clicked
			savedRClick := in.RightClicked
			savedScroll := in.ScrollY
			savedKey := in.KeyPressed
			savedText := in.TextUTF8
			in.Clicked = false
			in.RightClicked = false
			in.ScrollY = 0
			in.KeyPressed = 0
			in.TextUTF8 = ""
			frame(ctx)
			in.Clicked = savedClick
			in.RightClicked = savedRClick
			in.ScrollY = savedScroll
			in.KeyPressed = savedKey
			in.TextUTF8 = savedText
		} else {
			frame(ctx)
		}
		focus.EndFrame()

		if ctx.imeActive != ctx.lastIMEActive || (ctx.imeActive && ctx.imeRect != ctx.lastIMERect) {
			ctx.lastIMEActive = ctx.imeActive
			ctx.lastIMERect = ctx.imeRect
			b.SetIMEActive(ctx.imeActive, ctx.imeRect)
		}
		if fid, frole, flabel, factive := focus.FocusedInfo(); factive {
			if fid != lastA11yID {
				lastA11yID = fid
				intplatform.A11yAnnounceFocus(frole, flabel)
			}
		} else {
			lastA11yID = ""
		}

		// Final unclipped overlay pass: Toasts above tabs/cards, ContextMenu above Toasts, Modal above all.
		if toasts.StepAnim(ctx.deltaTime) {
			ctx.RequestFrame()
		}
		toasts.DrawWithBottomOffset(builder, ctx.Theme, ctx.Width, ctx.Height, toastOffset)
		if ctx.pendingCtxMenu != nil {
			ctx.pendingCtxMenu.Draw(builder, ctx.Theme, ctx.Width, ctx.Height, ctx.Accent)
			ctx.pendingCtxMenu = nil
		}
		if ctx.pendingModal != nil {
			ctx.pendingModal.Draw(builder, ctx.Theme, ctx.Width, ctx.Height, &in, ctx.Accent)
			ctx.pendingModal = nil
		}

		// Record frame snapshot only when DevTools recording is active.
		dev.CaptureFrame(builder, ctx.Width, ctx.Height, ctx.Scale, ctx.LastStats)
		if pf := dev.PlaybackFrame(); pf != nil {
			builder.LoadRaw(pf.Scale, pf.Cmds, pf.Text)
		}

		// Stream command buffer to connected mirror client (0 overhead when disabled)
		if mirrorSrv != nil {
			mirrorSrv.Publish(int(ctx.Width), int(ctx.Height), ctx.Scale, builder.Cmds(), builder.TextBuf())
		}

		// Draw CSD WindowBar when compositor doesn't provide native SSD
		winBar.Draw(builder, ctx.Theme, ctx.Width, &in, ctx.Accent)

		insp.Enabled = dev.Open && dev.ShowFlex
		if insp.Enabled {
			insp.HitTest(float32(in.MouseX), float32(in.MouseY))
		}
		dev.Draw(builder, ctx.Theme, ctx.Width, ctx.Height, ctx.BackendName, ctx.Scale, insp, &in)

		stats := b.Render(builder)
		ctx.LastStats = stats
		if ctx.screenshotPath != "" {
			builder.SavePNGAsync(ctx.screenshotPath, int(ctx.Width), int(ctx.Height), nil)
			ctx.screenshotPath = ""
		}
		dev.RecordFrame(stats)

		// Advance any open secondary/child OS windows
		mwm.StepAll(false)

		if reqBackend == "headless" {
			time.Sleep(16 * time.Millisecond)
		} else {
			elapsedMs := time.Since(now).Seconds() * 1000.0
			waitMs := frameWaitMs(ctx.animating, ctx.vsync, b.FrameReady(), mwm.Count() > 0, stats.DirtyTiles, stats.DirtyW, stats.PresentMs, elapsedMs)
			waitMs = effectiveWaitMs(waitMs, ctx.nextWakeMs)
			b.WaitEvents(waitMs)
		}
	}
	return nil
}

// OpenWindow opens a native secondary OS window (dialog, inspector, or tool window)
// with the exact same immediate-mode Context API, automatic CSD WindowBar, and Tab focus ring.
func (c *Context) OpenWindow(id, title string, width, height int, frame func(child *Context)) bool {
	if c.windows == nil || frame == nil {
		return false
	}
	if width <= 0 {
		width = 480
	}
	if height <= 0 {
		height = 320
	}
	childBar := &widgets.WindowBar{Title: title}
	childFocus := &core.FocusManager{}
	childInsp := core.NewLayoutInspector()
	childCtx := &Context{
		Focus:         childFocus,
		Inspector:     childInsp,
		I18n:          c.I18n,
		Toasts:        widgets.NewToastManager(),
		Accent:        c.Accent,
		BackendName:   c.BackendName,
		ReducedMotion: c.ReducedMotion,
		windows:       c.windows,
		winBar:        childBar,
		windowTitle:   title,
	}
	wbConsumed := false
	lastChildMX, lastChildMY := -1, -1
	var winAct func(core.WindowAction)
	var winRes func(core.ResizeEdge)
	var setCur func(core.CursorShape)
	var setTitleFn func(string)
	var closeFn func()

	sw, _ := c.windows.OpenDialog(intplatform.DialogOptions{
		ID:          id,
		Title:       title,
		MainBackend: c.BackendName,
		Width:       width,
		Height:      height,
		Decor:       core.DecorAuto,
		OnCloseRequest: func() bool {
			if childCtx.onCloseRequest != nil && !childCtx.onCloseRequest() {
				childCtx.RequestFrame()
				return false
			}
			return true
		},
		OnUpdate: func(w *intplatform.SecondaryWindow, in *core.InputSnapshot) bool {
			if w.Backend != nil && winAct == nil {
				backendWinAct := w.Backend.WindowAction
				winAct = func(a core.WindowAction) {
					if a == core.WinClose {
						childCtx.RequestClose()
						return
					}
					backendWinAct(a)
				}
				winRes = w.Backend.WindowResize
				setCur = w.Backend.SetCursor
				setTitleFn = w.Backend.SetWindowTitle
				closeFn = w.Close
				childCtx.closeSelf = closeFn
			}
			in.WindowAction = winAct
			in.WindowResize = winRes
			fw, fh := float32(w.Width), float32(w.Height)
			resEdge, resCursor := childBar.DetectResizeEdge(float32(in.MouseX), float32(in.MouseY), fw, fh, in.IsCSD, in.IsMaximized)
			if setCur != nil {
				setCur(resCursor)
			}
			wbConsumed = false
			if resEdge != core.EdgeNone && in.JustPressed() && in.WindowResize != nil {
				in.WindowResize(resEdge)
				wbConsumed = true
			} else if in.IsCSD {
				wbConsumed, _ = childBar.Update(fw, in)
			}
			childFocus.BeginFrame(in, false)
			childInsp.Reset()
			moved := in.MouseX != lastChildMX || in.MouseY != lastChildMY
			lastChildMX, lastChildMY = in.MouseX, in.MouseY
			return moved || in.Clicked || in.RightClicked || in.MouseDown || in.ScrollY != 0 || in.KeyPressed != 0 || in.TextUTF8 != "" || in.Resized || wbConsumed || childCtx.animating
		},
		OnDraw: func(w *intplatform.SecondaryWindow, u *render.UIBuilder, in *core.InputSnapshot) {
			childCtx.Builder = u
			childCtx.Input = in
			childCtx.Theme = c.Theme
			childCtx.I18n = c.I18n
			childCtx.Width = float32(w.Width)
			childCtx.Height = float32(w.Height)
			childCtx.Scale = in.EffectiveScale()
			childCtx.deltaTime = 0.016
			childCtx.animating = false
			childCtx.nextWakeMs = 0
			childCtx.pendingCtxMenu = nil
			childCtx.pendingModal = nil
			childCtx.setCursor = setCur
			childCtx.setTitle = setTitleFn
			childCtx.closeSelf = closeFn
			if in.IsCSD {
				childCtx.Top = widgets.WindowBarHeight
			} else {
				childCtx.Top = 0
			}

			toastConsumed := childCtx.Toasts.UpdateWithBottomOffset(childCtx.Width, childCtx.Height, 0, in)
			u.Rect(0, 0, childCtx.Width, childCtx.Height, childCtx.Theme.BgTop, childCtx.Theme.BgBot, 0, 0, 0)
			if wbConsumed || toastConsumed {
				savedClick := in.Clicked
				savedRClick := in.RightClicked
				savedScroll := in.ScrollY
				savedKey := in.KeyPressed
				savedText := in.TextUTF8
				in.Clicked = false
				in.RightClicked = false
				in.ScrollY = 0
				in.KeyPressed = 0
				in.TextUTF8 = ""
				frame(childCtx)
				in.Clicked = savedClick
				in.RightClicked = savedRClick
				in.ScrollY = savedScroll
				in.KeyPressed = savedKey
				in.TextUTF8 = savedText
			} else {
				frame(childCtx)
			}
			childFocus.EndFrame()
			if childCtx.Toasts.StepAnim(childCtx.deltaTime) {
				childCtx.RequestFrame()
			}
			childCtx.Toasts.DrawWithBottomOffset(u, childCtx.Theme, childCtx.Width, childCtx.Height, 0)
			if childCtx.pendingCtxMenu != nil {
				childCtx.pendingCtxMenu.Draw(u, childCtx.Theme, childCtx.Width, childCtx.Height, childCtx.Accent)
				childCtx.pendingCtxMenu = nil
			}
			if childCtx.pendingModal != nil {
				childCtx.pendingModal.Draw(u, childCtx.Theme, childCtx.Width, childCtx.Height, in, childCtx.Accent)
				childCtx.pendingModal = nil
			}
			childBar.Draw(u, childCtx.Theme, childCtx.Width, in, childCtx.Accent)
		},
	})
	return sw != nil
}

// CloseWindow closes a secondary window by its ID.
func (c *Context) CloseWindow(id string) {
	if c.windows == nil {
		return
	}
	for _, sw := range c.windows.Windows {
		if sw.ID == id && sw.Open {
			sw.Close()
			return
		}
	}
}

// SetOnCloseRequest updates the close interception callback for user/OS close requests.
// Returning false cancels closing and keeps the window open.
func (c *Context) SetOnCloseRequest(fn func() bool) {
	if c != nil {
		c.onCloseRequest = fn
	}
}

// SetCloseDisabled enables or disables the CSD WindowBar close button.
func (c *Context) SetCloseDisabled(disabled bool) {
	if c != nil && c.winBar != nil {
		c.winBar.CloseDisabled = disabled
	}
}

// RequestClose routes a user/OS close request through OnCloseRequest.
// Returns false if intercepted and canceled, or true if closing proceeded.
func (c *Context) RequestClose() bool {
	if c == nil {
		return false
	}
	if c.onCloseRequest != nil && !c.onCloseRequest() {
		c.RequestFrame()
		return false
	}
	c.Quit()
	return true
}

// Quit exits the current window unconditionally without consulting OnCloseRequest.
func (c *Context) Quit() {
	if c != nil && c.closeSelf != nil {
		c.closeSelf()
	}
}

// Close exits the current window unconditionally (alias for Quit).
func (c *Context) Close() {
	c.Quit()
}

// WindowCount returns the number of currently open secondary OS windows.
func (c *Context) WindowCount() int {
	if c.windows == nil {
		return 0
	}
	return c.windows.Count()
}

// ToggleTheme switches between DarkPalette and LightPalette at runtime.
func (c *Context) ToggleTheme() {
	c.Theme = core.ThemeFor(!c.Theme.IsLight)
	if !c.customAccent {
		c.Accent = c.Theme.AccentFill
	}
}

// T returns the localized string for key.
func (c *Context) T(key string) string {
	return i18n.Resolve(c.I18n).T(key)
}

// Tf formats a localized template into c.SB using typed Args.
func (c *Context) Tf(key string, args ...i18n.Arg) string {
	return i18n.Resolve(c.I18n).Format(&c.SB, key, args...)
}

// SetLocale updates the active locale on the window's i18n bundle.
func (c *Context) SetLocale(locale string) {
	if c.I18n == nil {
		c.I18n = i18n.NewDefault()
	}
	c.I18n.SetLocale(locale)
}

// PushClip restricts subsequent drawing commands to rectangle r.
func (c *Context) PushClip(r Rect) {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.PushClip(r.X, r.Y, r.W, r.H)
}

// PopClip restores the previous clipping rectangle.
func (c *Context) PopClip() {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.PopClip()
}

// FillRect draws a solid, unbordered, square-cornered rectangle.
func (c *Context) FillRect(r Rect, color Color) {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.FillRect(r, color)
}

// Box draws a rounded rectangle with an optional 1 DIP border when border != 0.
func (c *Context) Box(r Rect, fill, border Color, radius float32) {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.Box(r, fill, border, radius)
}

// DividerH draws a 1 DIP horizontal rule at (x, y) spanning width w.
func (c *Context) DividerH(x, y, w float32, color Color) {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.DividerH(x, y, w, color)
}

// DividerV draws a 1 DIP vertical rule at (x, y) spanning height h.
func (c *Context) DividerV(x, y, h float32, color Color) {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.DividerV(x, y, h, color)
}

// Card draws a themed surface card with a bold title header.
func (c *Context) Card(r Rect, title string) Rect {
	if c == nil || c.Builder == nil {
		return Rect{}
	}
	th := core.ResolveTheme(c.Theme)
	if c.Inspector != nil {
		id := title
		if id == "" {
			id = "Card"
		}
		c.Inspector.Add(id, r, 1)
	}
	c.Builder.Rect(r.X, r.Y, r.W, r.H, th.Surface, th.Surface, th.Border, 8, 1.0)
	if title != "" {
		c.Builder.PushClip(r.X+8, r.Y, r.W-16, 36)
		c.Builder.Text(r.X+16, r.Y+14, FontBold, 14, th.TextPrimary, title)
		c.Builder.PopClip()
		return Rect{X: r.X + 16, Y: r.Y + 42, W: r.W - 32, H: r.H - 56}
	}
	return Rect{X: r.X + 16, Y: r.Y + 16, W: r.W - 32, H: r.H - 32}
}

// Text draws UTF-8 text using the active font engine.
func (c *Context) Text(x, y float32, size int, color Color, s string) {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.Text(x, y, FontSans, size, color, s)
}

// BoldText draws bold UTF-8 text.
func (c *Context) BoldText(x, y float32, size int, color Color, s string) {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.Text(x, y, FontBold, size, color, s)
}

// MonoText draws monospace UTF-8 text.
func (c *Context) MonoText(x, y float32, size int, color Color, s string) {
	if c == nil || c.Builder == nil {
		return
	}
	c.Builder.Text(x, y, FontMono, size, color, s)
}

// Button renders a secondary/default button with automatic Tab focus ring support.
func (c *Context) Button(r Rect, label string) bool {
	return c.ButtonOpt(r, label, ButtonOptions{Variant: ButtonSecondary})
}

// PrimaryButton renders a primary accent button with automatic Tab focus ring support.
func (c *Context) PrimaryButton(r Rect, label string) bool {
	return c.ButtonOpt(r, label, ButtonOptions{Variant: ButtonPrimary})
}

// DangerButton renders a destructive-action button using the theme's Danger token.
func (c *Context) DangerButton(r Rect, label string) bool {
	return c.ButtonOpt(r, label, ButtonOptions{Variant: ButtonDanger})
}

// ButtonOpt renders a button configured via ButtonOptions (variant, icons, disabled, radius)
// with automatic Tab focus ring support and zero heap allocations.
func (c *Context) ButtonOpt(r Rect, label string, opts ButtonOptions) bool {
	if c == nil || c.Builder == nil || c.Input == nil {
		return false
	}
	if c.Inspector != nil {
		c.Inspector.Add(label, r, 2)
	}
	if !opts.Disabled && c.Focus != nil {
		c.Focus.RegisterWithRole(label, "push-button", label)
	}
	th := core.ResolveTheme(c.Theme)
	var style widgets.ButtonStyle
	ringColor := th.FocusRing
	switch opts.Variant {
	case ButtonPrimary:
		style = widgets.PrimaryButtonStyle(c.Accent)
	case ButtonDanger:
		style = widgets.DangerButtonStyle()
		ringColor = th.Danger
	case ButtonSuccess:
		style = widgets.SuccessButtonStyle()
		ringColor = th.Success
	default:
		style = widgets.SecondaryButtonStyle(th)
		style.IconColor = th.TextSecondary
	}
	style.IconLeft = opts.LeadingIcon
	style.IconRight = opts.TrailingIcon
	style.Disabled = opts.Disabled
	if opts.Radius > 0 {
		style.Radius = opts.Radius
	}
	hov := widgets.DrawButton(c.Builder, r, label, style, c.Input)
	if opts.Disabled {
		return false
	}
	if c.Focus != nil && c.Focus.IsFocused(label) {
		widgets.DrawFocusRing(c.Builder, r, style.Radius, ringColor)
	}
	clicked := c.Input.Clicked && hov
	keyAct := c.Focus != nil && c.Focus.Activated(label, c.Input)
	return clicked || keyAct
}

// NewModalDialog creates a reusable animated ModalDialog overlay for c.Modal.
func NewModalDialog() *widgets.ModalDialog {
	return widgets.NewModalDialog()
}

// Modal updates and schedules a ModalDialog in the final unclipped overlay pass.
// Returns true when the modal consumed input this frame.
func (c *Context) Modal(md *ModalDialog) bool {
	if c == nil || md == nil || !md.Open || c.Input == nil {
		return false
	}
	if md.I18n == nil {
		md.I18n = c.I18n
	}
	consumed, redraw := md.Update(c.Input, c.DT())
	if redraw {
		c.RequestFrame()
	}
	if md.Open {
		c.pendingModal = md
	}
	return consumed
}

// Toggle renders a focusable on/off switch with label and returns true when toggled.
func (c *Context) Toggle(r Rect, label string, val *bool) bool {
	if c == nil || c.Builder == nil || c.Input == nil || val == nil {
		return false
	}
	th := core.ResolveTheme(c.Theme)
	if c.Inspector != nil {
		c.Inspector.Add(label, r, 2)
	}
	if c.Focus != nil {
		c.Focus.RegisterWithRole(label, "toggle-button", label)
	}
	clicked := c.Input.Clicked && r.Contains(float32(c.Input.MouseX), float32(c.Input.MouseY))
	keyAct := c.Focus != nil && c.Focus.Activated(label, c.Input)
	if clicked || keyAct {
		*val = !*val
	}
	trackW, trackH := float32(40), float32(22)
	ty := r.Y + (r.H-trackH)*0.5
	trackBg := th.SurfaceSub
	trackBd := th.Border
	if *val {
		trackBg = c.Accent
		trackBd = c.Accent
	}
	c.Builder.Rect(r.X, ty, trackW, trackH, trackBg, trackBg, trackBd, trackH*0.5, 1)
	knobX := r.X + 3
	if *val {
		knobX = r.X + trackW - 19
	}
	c.Builder.Rect(knobX, ty+3, 16, 16, th.KnobBg, th.KnobBg, 0, 8, 0)
	c.Builder.PushClip(r.X+trackW+8, r.Y, r.W-trackW-8, r.H)
	c.Builder.Text(r.X+trackW+10, r.Y+(r.H-14)*0.5, FontSans, 13, th.TextPrimary, label)
	c.Builder.PopClip()
	if c.Focus != nil && c.Focus.IsFocused(label) {
		widgets.DrawFocusRing(c.Builder, Rect{X: r.X, Y: ty, W: trackW, H: trackH}, trackH*0.5, th.FocusRing)
	}
	return clicked || keyAct
}

// ProgressBar draws a smooth progress indicator (value in [0, 1]).
func (c *Context) ProgressBar(r Rect, value float32, color Color) {
	if c == nil || c.Builder == nil {
		return
	}
	th := core.ResolveTheme(c.Theme)
	if c.Inspector != nil {
		c.Inspector.Add("ProgressBar", r, 2)
	}
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	if color == 0 {
		color = c.Accent
	}
	c.Builder.Rect(r.X, r.Y, r.W, r.H, th.SurfaceSub, th.SurfaceSub, th.Border, r.H*0.5, 1)
	fw := r.W * value
	if fw > 2 {
		c.Builder.Rect(r.X, r.Y, fw, r.H, color, color, 0, r.H*0.5, 0)
	}
}
