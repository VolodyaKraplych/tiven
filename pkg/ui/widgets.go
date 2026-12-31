package ui

import (
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

// TextInput renders a single-line UTF-8 text input with selection, clipboard,
// automatic Tab focus ring, and Flex Inspector registration.
func (c *Context) TextInput(r Rect, ti *TextInput) bool {
	if c == nil || c.Builder == nil || c.Input == nil || ti == nil {
		return false
	}
	label := ti.Placeholder
	if label == "" {
		label = "TextInput"
	}
	if c.Inspector != nil {
		c.Inspector.Add(label, r, 2)
	}
	focusID := ti.FocusID()
	if c.Focus != nil {
		c.Focus.RegisterWithRole(focusID, "text", label)
		if c.Focus.IsFocused(focusID) {
			if !ti.Focused {
				ti.Focus()
				ti.EnsureCursorVisible(r, c.Scale)
				c.RequestFrame()
			}
		} else if c.Focus.KeyNavActive && ti.Focused {
			ti.Focused = false
			ti.SelAnchor = ti.Cursor
			c.RequestFrame()
		}
	}
	changed, redraw := ti.Update(r, c.Input)
	if redraw {
		c.RequestFrame()
	}
	if c.Focus != nil && ti.Focused && !c.Focus.KeyNavActive {
		c.Focus.TrackFocus(focusID)
	}
	ti.Draw(c.Builder, c.Theme, r, c.Theme.Accent)
	if ti.Focused {
		c.imeActive = true
		c.imeRect = ti.CaretRect(r, c.Scale)
		if !c.ReducedMotion {
			c.requestWakeAfterMs(ti.NextBlinkMs())
		}
	}
	if c.Focus != nil && c.Focus.IsFocused(focusID) {
		widgets.DrawFocusRing(c.Builder, r, 6, c.Theme.FocusRing)
	}
	return changed
}

// Tabs renders a horizontal segmented tab bar with mouse click, Tab focus ring,
// and Left/Right arrow key switching. Returns true when active index changes.
func (c *Context) Tabs(r Rect, labels []string, active *int) bool {
	if len(labels) == 0 || active == nil {
		return false
	}
	if c.Inspector != nil {
		c.Inspector.Add("Tabs", r, 2)
	}
	if *active < 0 {
		*active = 0
	}
	if *active >= len(labels) {
		*active = len(labels) - 1
	}

	const focusID = "Tabs"
	if c.Focus != nil {
		c.Focus.RegisterWithRole(focusID, "page-tab-list", focusID)
	}

	changed := false
	focused := c.Focus != nil && c.Focus.IsFocused(focusID)
	if focused {
		if c.Input.KeyPressed == KeyRight {
			*active = (*active + 1) % len(labels)
			changed = true
		} else if c.Input.KeyPressed == KeyLeft {
			*active = (*active - 1 + len(labels)) % len(labels)
			changed = true
		}
	}

	th := c.Theme
	c.Builder.Rect(r.X, r.Y, r.W, r.H, th.TabBarBg, th.TabBarBg, th.TabBarBdr, 6, 1)
	pad := float32(3)
	segW := (r.W - pad*2) / float32(len(labels))
	mx, my := float32(c.Input.MouseX), float32(c.Input.MouseY)

	for i, lbl := range labels {
		sr := Rect{X: r.X + pad + float32(i)*segW, Y: r.Y + pad, W: segW, H: r.H - pad*2}
		hov := sr.Contains(mx, my)
		if c.Input.Clicked && hov && *active != i {
			*active = i
			changed = true
		}
		if *active == i {
			c.Builder.Rect(sr.X, sr.Y, sr.W, sr.H, th.AccentFill, th.AccentFill, 0, 4, 0)
			c.Builder.TextCentered(sr.X, sr.Y, sr.W, sr.H, FontBold, 12, th.AccentText, lbl)
		} else {
			if hov {
				c.Builder.Rect(sr.X, sr.Y, sr.W, sr.H, th.TabHoverBg, th.TabHoverBg, 0, 4, 0)
			}
			c.Builder.TextCentered(sr.X, sr.Y, sr.W, sr.H, FontSans, 12, th.TextSecondary, lbl)
		}
	}

	if focused {
		widgets.DrawFocusRing(c.Builder, r, 6, th.FocusRing)
	}
	return changed
}

// Select renders a dropdown selector with keyboard navigation (Tab/Enter/Space/Up/Down/Esc)
// and an inline floating menu when *open is true. Returns true when *selected changes.
func (c *Context) Select(r Rect, label string, options []string, selected *int, open *bool) bool {
	if len(options) == 0 || selected == nil || open == nil {
		return false
	}
	id := label
	if id == "" {
		id = "Select"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 2)
	}
	if *selected < 0 {
		*selected = 0
	}
	if *selected >= len(options) {
		*selected = len(options) - 1
	}

	if c.Focus != nil {
		c.Focus.RegisterWithRole(id, "combo-box", id)
	}

	changed := false
	mx, my := float32(c.Input.MouseX), float32(c.Input.MouseY)
	hov := r.Contains(mx, my)
	focused := c.Focus != nil && c.Focus.IsFocused(id)

	if c.Input.Clicked && hov {
		*open = !*open
	} else if focused && c.Focus.Activated(id, c.Input) {
		*open = !*open
	}
	if *open {
		if c.Input.KeyPressed == KeyEsc {
			*open = false
		} else if c.Input.KeyPressed == KeyDown {
			*selected = (*selected + 1) % len(options)
			changed = true
		} else if c.Input.KeyPressed == KeyUp {
			*selected = (*selected - 1 + len(options)) % len(options)
			changed = true
		}
	}

	th := c.Theme
	bg := th.Sunken
	bd := th.Border
	if hov || *open {
		bd = th.Accent
	}
	c.Builder.Rect(r.X, r.Y, r.W, r.H, bg, bg, bd, 6, 1.0)
	c.Builder.PushClip(r.X+8, r.Y, r.W-34, r.H)
	c.Builder.Text(r.X+12, r.Y+(r.H-14)*0.5, FontSans, 13, th.TextPrimary, options[*selected])
	c.Builder.PopClip()
	// Vector chevron (zero font glyph dependency)
	cx := r.X + r.W - 16
	cy := r.Y + r.H*0.5
	if *open {
		c.Builder.Line(cx-4.5, cy+2, cx, cy-2.5, 1.6, th.TextMuted)
		c.Builder.Line(cx, cy-2.5, cx+4.5, cy+2, 1.6, th.TextMuted)
	} else {
		c.Builder.Line(cx-4.5, cy-2, cx, cy+2.5, 1.6, th.TextMuted)
		c.Builder.Line(cx, cy+2.5, cx+4.5, cy-2, 1.6, th.TextMuted)
	}

	if focused {
		widgets.DrawFocusRing(c.Builder, r, 6, th.FocusRing)
	}

	if *open {
		itemH := float32(30)
		menuH := itemH*float32(len(options)) + 8
		menuR := Rect{X: r.X, Y: r.Y + r.H + 4, W: r.W, H: menuH}
		c.Builder.Shadow(menuR.X, menuR.Y+4, menuR.W, menuR.H, 8, 16, th.ShadowColor)
		c.Builder.Glass(menuR.X, menuR.Y, menuR.W, menuR.H, th.GlassTint, th.GlassSheen, th.GlassBorder, 8, 1.0)

		clickedInside := false
		for i, opt := range options {
			ir := Rect{X: menuR.X + 4, Y: menuR.Y + 4 + float32(i)*itemH, W: menuR.W - 8, H: itemH}
			ihov := ir.Contains(mx, my)
			if ihov || i == *selected {
				ib := th.Elevated
				if i == *selected {
					ib = th.AccentFill
				}
				c.Builder.Rect(ir.X, ir.Y, ir.W, ir.H, ib, ib, 0, 4, 0)
			}
			fg := th.TextPrimary
			if i == *selected {
				fg = th.AccentText
			}
			c.Builder.Text(ir.X+10, ir.Y+(ir.H-14)*0.5, FontSans, 13, fg, opt)
			if c.Input.Clicked && ihov {
				if *selected != i {
					*selected = i
					changed = true
				}
				*open = false
				clickedInside = true
			}
		}
		if c.Input.Clicked && !hov && !clickedInside {
			*open = false
		}
	}
	return changed
}

// HSplit divides r horizontally into draggable left and right panes.
func (c *Context) HSplit(id string, r Rect, ratio *float32) (left, right Rect) {
	return c.splitPane(id, r, ratio, false)
}

// VSplit divides r vertically into draggable top and bottom panes.
func (c *Context) VSplit(id string, r Rect, ratio *float32) (top, bottom Rect) {
	return c.splitPane(id, r, ratio, true)
}

// splitPane divides r into two resizable panes separated by an interactive draggable handle.
// vertical=false splits left/right; vertical=true splits top/bottom.
func (c *Context) splitPane(id string, r Rect, ratio *float32, vertical bool) (first, second Rect) {
	if ratio == nil {
		def := float32(0.5)
		ratio = &def
	}
	if *ratio < 0.15 {
		*ratio = 0.15
	}
	if *ratio > 0.85 {
		*ratio = 0.85
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}

	const barSize = float32(8)
	mx, my := float32(c.Input.MouseX), float32(c.Input.MouseY)

	var handle Rect
	if !vertical {
		w1 := (r.W - barSize) * (*ratio)
		handle = Rect{X: r.X + w1, Y: r.Y, W: barSize, H: r.H}
	} else {
		h1 := (r.H - barSize) * (*ratio)
		handle = Rect{X: r.X, Y: r.Y + h1, W: r.W, H: barSize}
	}

	hov := handle.Contains(mx, my)
	if hov && c.Input.JustPressed() {
		c.splitDragID = id
	}
	if !c.Input.MouseDown && c.splitDragID == id {
		c.splitDragID = ""
	}
	dragging := c.splitDragID == id
	if dragging {
		if !vertical && r.W > barSize+20 {
			*ratio = (mx - r.X - barSize*0.5) / (r.W - barSize)
		} else if vertical && r.H > barSize+20 {
			*ratio = (my - r.Y - barSize*0.5) / (r.H - barSize)
		}
		if *ratio < 0.15 {
			*ratio = 0.15
		}
		if *ratio > 0.85 {
			*ratio = 0.85
		}
	}

	if (hov || dragging) && c.setCursor != nil {
		if !vertical {
			c.setCursor(CursorResizeEW)
		} else {
			c.setCursor(CursorResizeNS)
		}
	}

	if !vertical {
		w1 := (r.W - barSize) * (*ratio)
		first = Rect{X: r.X, Y: r.Y, W: w1, H: r.H}
		handle = Rect{X: r.X + w1, Y: r.Y, W: barSize, H: r.H}
		second = Rect{X: handle.X + barSize, Y: r.Y, W: r.W - w1 - barSize, H: r.H}
	} else {
		h1 := (r.H - barSize) * (*ratio)
		first = Rect{X: r.X, Y: r.Y, W: r.W, H: h1}
		handle = Rect{X: r.X, Y: r.Y + h1, W: r.W, H: barSize}
		second = Rect{X: r.X, Y: handle.Y + barSize, W: r.W, H: r.H - h1 - barSize}
	}

	barCol := c.Theme.Border
	if hov || dragging {
		barCol = c.Accent
	}
	if !vertical {
		c.Builder.Rect(handle.X+3, handle.Y+handle.H*0.35, 2, handle.H*0.3, barCol, barCol, 0, 1, 0)
	} else {
		c.Builder.Rect(handle.X+handle.W*0.35, handle.Y+3, handle.W*0.3, 2, barCol, barCol, 0, 1, 0)
	}
	return first, second
}

// Convenience constructors so SDK users can instantiate widgets directly via ui.*

// NewScrollView creates a smooth inertial ScrollView for c.ScrollArea.
func NewScrollView() *ScrollView { return widgets.NewScrollView() }

// NewTextInput creates a single-line UTF-8 text input for c.TextInput.
func NewTextInput(placeholder string, fontSize int) *TextInput {
	return widgets.NewTextInput(placeholder, fontSize)
}

// NewDataTable creates a virtualized, sortable, column-resizable DataTable for c.DataTable.
func NewDataTable(cols []TableColumn, rows []TableRow) *DataTable {
	return widgets.NewDataTable(cols, rows)
}

// NewTreeView creates a hierarchical expandable TreeView for c.TreeView.
func NewTreeView(roots []*TreeNode) *TreeView {
	return widgets.NewTreeView(roots)
}

// ScrollArea renders a clipped vertical scrollable container with spring wheel inertia,
// draggable scrollbar, and automatic ScrollBlit acceleration.
// The callback receives the scrolled content rect (content.Y = r.Y - offsetY) and current offsetY.
func (c *Context) ScrollArea(id string, r Rect, sv *ScrollView, contentH float32, draw func(content Rect, offsetY float32)) {
	if sv == nil {
		return
	}
	if id == "" {
		id = "ScrollArea"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	sv.ContentHeight = contentH
	if sv.Update(r, c.Input, 1.0) {
		c.RequestFrame()
	}
	if sv.StepAnimMode(r.H, c.DT(), c.ReducedMotion) {
		c.RequestFrame()
	}
	sv.Begin(c.Builder, r, false)
	if draw != nil {
		innerW := r.W - sv.ScrollbarW - 12
		if innerW < 10 {
			innerW = 10
		}
		offY := float32(sv.OffsetY)
		offY = float32(int(offY + 0.5))
		content := Rect{
			X: r.X + 4,
			Y: r.Y - offY,
			W: innerW,
			H: contentH,
		}
		draw(content, offY)
	}
	sv.End(c.Builder, c.Theme, r, c.Accent)
}

// DataTable renders a virtualized, sortable, column-resizable data grid with wheel inertia,
// Tab focus ring, Up/Down keyboard row navigation, and automatic EW resize cursor.
// Returns true when the selected row or sort order changes.
func (c *Context) DataTable(id string, r Rect, dt *DataTable) bool {
	if dt == nil {
		return false
	}
	if id == "" {
		id = "DataTable"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	if c.Focus != nil {
		c.Focus.RegisterWithRole(id, "table", id)
	}
	changed, scrolled, _ := dt.Update(r, c.Input, 1.0)
	if scrolled {
		c.RequestFrame()
	}
	focused := c.Focus != nil && c.Focus.IsFocused(id)
	if focused {
		if c.Input.KeyPressed == KeyDown {
			if dt.SelectRelative(1, r.H) {
				changed = true
				c.RequestFrame()
			}
		} else if c.Input.KeyPressed == KeyUp {
			if dt.SelectRelative(-1, r.H) {
				changed = true
				c.RequestFrame()
			}
		}
	}
	if dt.StepAnim(r, c.DT()) {
		c.RequestFrame()
	}
	if (dt.IsResizingColumn()) && c.setCursor != nil {
		c.setCursor(CursorResizeEW)
	}
	dt.Draw(c.Builder, c.Theme, r, c.Accent, true)
	if focused {
		widgets.DrawFocusRing(c.Builder, r, 8, c.Theme.FocusRing)
	}
	return changed
}

// TreeView renders an expandable hierarchical tree inside a themed surface container,
// with wheel inertia, Tab focus ring, and Up/Down/Enter/Space keyboard navigation.
// Returns true when selection or expand/collapse state changes.
func (c *Context) TreeView(id string, r Rect, tv *TreeView) bool {
	if tv == nil {
		return false
	}
	if id == "" {
		id = "TreeView"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	if c.Focus != nil {
		c.Focus.RegisterWithRole(id, "tree", id)
	}
	inner := Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
	changed, redraw := tv.Update(inner, c.Input, 1.0)
	if redraw {
		c.RequestFrame()
	}
	focused := c.Focus != nil && c.Focus.IsFocused(id)
	if focused {
		if c.Input.KeyPressed == KeyDown {
			if tv.SelectRelative(1, inner.H) {
				changed = true
				c.RequestFrame()
			}
		} else if c.Input.KeyPressed == KeyUp {
			if tv.SelectRelative(-1, inner.H) {
				changed = true
				c.RequestFrame()
			}
		} else if c.Input.KeyPressed == KeyRight {
			if tv.ExpandSelected(true) {
				changed = true
				c.RequestFrame()
			}
		} else if c.Input.KeyPressed == KeyLeft {
			if tv.ExpandSelected(false) {
				changed = true
				c.RequestFrame()
			}
		} else if c.Focus.Activated(id, c.Input) {
			if tv.ToggleSelected() {
				changed = true
				c.RequestFrame()
			}
		}
	}
	if tv.StepAnim(inner, c.DT()) {
		c.RequestFrame()
	}
	c.Builder.Rect(r.X, r.Y, r.W, r.H, c.Theme.Surface, c.Theme.SurfaceBot, c.Theme.Border, 8, 1.0)
	tv.Draw(c.Builder, c.Theme, inner, c.Theme.Accent)
	if focused {
		widgets.DrawFocusRing(c.Builder, r, 8, c.Theme.FocusRing)
	}
	return changed
}

// NewLiveChart creates a zero-allocation dual-series LiveChart for c.LiveChart.
func NewLiveChart(maxPts int) *LiveChart {
	return widgets.NewLiveChart(maxPts)
}

// NewContextMenu creates a spring-animated right-click ContextMenu for c.ContextMenu.
func NewContextMenu() *ContextMenu {
	return widgets.NewContextMenu()
}

// Shadow draws an analytical soft SDF drop shadow (Vulkan/GLES3 GPU-SDF + CPU fallback).
func (c *Context) Shadow(r Rect, radius, blur float32, color Color) {
	c.Builder.Shadow(r.X, r.Y, r.W, r.H, radius, blur, color)
}

// GlassCard draws a hardware frosted-glass panel with soft SDF drop shadow, specular sheen,
// Fresnel rim, and optional title, returning the inner padded content rect.
func (c *Context) GlassCard(r Rect, title string) Rect {
	if c.Inspector != nil {
		lbl := title
		if lbl == "" {
			lbl = "GlassCard"
		}
		c.Inspector.Add(lbl, r, 1)
	}
	th := c.Theme
	c.Builder.Shadow(r.X, r.Y+5, r.W, r.H, 10, 18, th.ShadowColor)
	c.Builder.Glass(r.X, r.Y, r.W, r.H, th.GlassTint, th.GlassSheen, th.GlassBorder, 10, 1.0)
	top := float32(14)
	if title != "" {
		c.Builder.Text(r.X+14, r.Y+12, FontBold, 14, th.TextPrimary, title)
		c.Builder.Rect(r.X+14, r.Y+34, r.W-28, 1, th.Border, th.Border, 0, 0, 0)
		top = 44
	}
	return Rect{X: r.X + 14, Y: r.Y + top, W: r.W - 28, H: r.H - top - 14}
}

// Canvas creates a clipped vector drawing surface for custom primitives, Bezier curves,
// and generative graphics with Flex Inspector registration.
func (c *Context) Canvas(id string, r Rect, draw func(u *render.UIBuilder, area Rect)) {
	if id == "" {
		id = "Canvas"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	c.Builder.PushClip(r.X, r.Y, r.W, r.H)
	if draw != nil {
		draw(c.Builder, r)
	}
	c.Builder.PopClip()
}

// LiveChart renders a zero-allocation dual-series telemetry chart with interactive hover crosshair.
func (c *Context) LiveChart(id string, r Rect, lc *LiveChart) {
	if lc == nil {
		return
	}
	if id == "" {
		id = "LiveChart"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	if lc.Update(r, c.Input) {
		c.RequestFrame()
	}
	c.Builder.PushClip(r.X, r.Y, r.W, r.H)
	lc.Draw(c.Builder, c.Theme, r)
	c.Builder.PopClip()
}

// RightClickedIn returns true when the right mouse button was clicked inside r this frame.
func (c *Context) RightClickedIn(r Rect) bool {
	if !c.Input.RightClicked {
		return false
	}
	return r.Contains(float32(c.Input.MouseX), float32(c.Input.MouseY))
}

// ContextMenu updates and schedules a frosted-glass right-click context menu overlay.
// It is drawn in the final unclipped overlay pass after Toasts and above all regular widgets.
// Returns true if the menu consumed the pointer input this frame.
func (c *Context) ContextMenu(cm *ContextMenu) bool {
	if cm == nil || !cm.Open {
		return false
	}
	consumed, redraw := cm.Update(c.Input, c.DT())
	if redraw {
		c.RequestFrame()
	}
	if cm.Open {
		c.pendingCtxMenu = cm
	}
	return consumed
}

// NewRichText creates a Markdown and rich-text viewer for c.RichText.
func NewRichText(markdown string) *RichText {
	return widgets.NewRichText(markdown)
}

// NewCodeEditor creates a syntax-highlighted monospace CodeEditor for c.CodeEditor.
func NewCodeEditor(lang, source string) *CodeEditor {
	return widgets.NewCodeEditor(lang, source)
}

// RichText renders formatted Markdown (headings, bold, inline code, code blocks, quotes, lists)
// with smooth inertial scrolling and Flex Inspector registration.
func (c *Context) RichText(id string, r Rect, rt *RichText) {
	if rt == nil {
		return
	}
	if id == "" {
		id = "RichText"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	if rt.Update(r, c.Input, c.Scale) {
		c.RequestFrame()
	}
	if rt.StepAnim(r, c.DT()) {
		c.RequestFrame()
	}
	rt.Draw(c.Builder, c.Theme, r, c.Accent)
}

// CodeEditor renders an interactive syntax-highlighted code editor with line numbers,
// cursor navigation, keyboard editing, Tab focus ring, and Flex Inspector registration.
// Returns true when the code buffer changes.
func (c *Context) CodeEditor(id string, r Rect, ce *CodeEditor) bool {
	if ce == nil {
		return false
	}
	if id == "" {
		id = "CodeEditor"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	justFocused := false
	if c.Focus != nil {
		c.Focus.RegisterWithRole(id, "code-editor", id)
		if c.Focus.IsFocused(id) && c.Input.KeyPressed == KeyEnter && !ce.Focused {
			ce.Focused = true
			justFocused = true
		}
	}
	var changed, redraw bool
	if justFocused {
		savedKey := c.Input.KeyPressed
		c.Input.KeyPressed = KeyNone
		changed, redraw = ce.Update(r, c.Input, c.Scale)
		c.Input.KeyPressed = savedKey
	} else {
		changed, redraw = ce.Update(r, c.Input, c.Scale)
	}
	if redraw {
		c.RequestFrame()
	}
	if ce.StepAnim(r, c.DT()) {
		c.RequestFrame()
	}
	ce.Draw(c.Builder, c.Theme, r, c.Theme.Accent)
	if ce.Focused {
		c.imeActive = true
		c.imeRect = ce.CaretRect()
		if !c.ReducedMotion {
			c.requestWakeAfterMs(ce.NextBlinkMs())
		}
	}
	if c.Focus != nil && c.Focus.IsFocused(id) && !ce.Focused {
		widgets.DrawFocusRing(c.Builder, r, 8, c.Theme.FocusRing)
	}
	return changed
}

// NewPath2D creates a reusable vector Path2D builder (MoveTo/LineTo/QuadTo/CubicTo/Arc/Close).
func NewPath2D() *render.Path2D {
	return &render.Path2D{}
}

// SVGIcon draws a pre-compiled 24x24 vector SVG icon.
// Built-in names: camera, code, sparkles, layers, cpu, undo, redo, copy, clipboard, download, terminal, rocket, shield.
func (c *Context) SVGIcon(name string, x, y, size float32, color Color) {
	render.DrawSVGIcon(c.Builder, name, x, y, size, color)
}

// SVGPath draws an SVG `d` path string mapped into r (cached after first parse).
func (c *Context) SVGPath(d string, r Rect, vbW, vbH float32, color Color, strokeW float32) {
	render.DrawSVGPath(c.Builder, d, r, Point{X: vbW, Y: vbH}, color, strokeW)
}

// Path2D strokes a reusable vector Path2D into the current frame.
func (c *Context) Path2D(p *render.Path2D, color Color, strokeW float32) {
	p.Stroke(c.Builder, color, strokeW)
}

// NewLogView creates a thread-safe ring-buffer LogView for c.LogView.
func NewLogView(capacity int) *LogView {
	return widgets.NewLogView(capacity)
}

// LogView renders a streaming ring-buffer log panel with auto-scroll.
func (c *Context) LogView(id string, r Rect, lv *LogView) {
	if lv == nil {
		return
	}
	if id == "" {
		id = "LogView"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	if lv.Update(r, c.Input) {
		c.RequestFrame()
	}
	if lv.StepAnim(r, c.DT()) {
		c.RequestFrame()
	}
	lv.Draw(c.Builder, c.Theme, r, c.Theme.Accent)
}

// NewStepList creates a vertical StepList for multi-step wizard flows.
func NewStepList(labels ...string) *StepList {
	return widgets.NewStepList(labels...)
}

// StepList renders a vertical step list and returns the clicked step index (or -1).
func (c *Context) StepList(id string, r Rect, sl *StepList) int {
	if sl == nil {
		return -1
	}
	if id == "" {
		id = "StepList"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	idx, redraw := sl.Update(r, c.Input)
	if redraw {
		c.RequestFrame()
	}
	if sl.StepAnim(c.DT(), c.ReducedMotion) {
		c.RequestFrame()
	}
	sl.Draw(c.Builder, c.Theme, r, c.Accent)
	return idx
}

// NewCheckbox creates a Checkbox widget.
func NewCheckbox(label string, checked bool) *Checkbox {
	return &Checkbox{Label: label, Checked: checked}
}

// Checkbox renders a focusable checkbox with AT-SPI2 role registration.
func (c *Context) Checkbox(r Rect, cb *Checkbox) bool {
	if cb == nil {
		return false
	}
	id := cb.Label
	if id == "" {
		id = "Checkbox"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 2)
	}
	focused := false
	if !cb.Disabled && c.Focus != nil {
		c.Focus.RegisterWithRole(id, "check-box", id)
		focused = c.Focus.IsFocused(id)
	}
	changed, redraw := cb.UpdateFocused(r, c.Input, focused)
	if redraw {
		c.RequestFrame()
	}
	cb.Draw(c.Builder, c.Theme, r, c.Accent)
	if focused {
		widgets.DrawFocusRing(c.Builder, Rect{X: r.X, Y: r.Y + (r.H-20)*0.5, W: 20, H: 20}, 5, c.Theme.FocusRing)
	}
	return changed
}

// NewRadioGroup creates a RadioGroup widget.
func NewRadioGroup(options []string, selected int) *RadioGroup {
	return widgets.NewRadioGroup(options, selected)
}

// RadioGroup renders a focusable radio button group with Up/Down navigation.
func (c *Context) RadioGroup(id string, r Rect, rg *RadioGroup) bool {
	if rg == nil || len(rg.Options) == 0 {
		return false
	}
	if id == "" {
		id = "RadioGroup"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 2)
	}
	if c.Focus != nil {
		c.Focus.RegisterWithRole(id, "radio-group", id)
	}
	changed, redraw := rg.Update(r, c.Input)
	focused := c.Focus != nil && c.Focus.IsFocused(id)
	if focused {
		if c.Input.KeyPressed == KeyDown {
			rg.Selected = (rg.Selected + 1) % len(rg.Options)
			changed, redraw = true, true
		} else if c.Input.KeyPressed == KeyUp {
			rg.Selected = (rg.Selected - 1 + len(rg.Options)) % len(rg.Options)
			changed, redraw = true, true
		}
	}
	if rg.StepAnimMode(c.DT(), c.ReducedMotion) || redraw {
		c.RequestFrame()
	}
	rg.Draw(c.Builder, c.Theme, r, c.Accent)
	if focused {
		widgets.DrawFocusRing(c.Builder, r, 6, c.Theme.FocusRing)
	}
	return changed
}

// NewSegmentedControl creates a spring-animated SegmentedControl.
func NewSegmentedControl(options []string, selected int) *SegmentedControl {
	return widgets.NewSegmentedControl(options, selected)
}

// Segmented renders a spring-animated segmented control.
func (c *Context) Segmented(id string, r Rect, sc *SegmentedControl) bool {
	if sc == nil || len(sc.Options) == 0 {
		return false
	}
	if id == "" {
		id = "Segmented"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 2)
	}
	if c.Focus != nil {
		c.Focus.RegisterWithRole(id, "page-tab-list", id)
	}
	changed, redraw := sc.Update(r, c.Input)
	if sc.StepAnimMode(r, c.DT(), c.ReducedMotion) || redraw {
		c.RequestFrame()
	}
	sc.Draw(c.Builder, c.Theme, r, c.Accent)
	if c.Focus != nil && c.Focus.IsFocused(id) {
		widgets.DrawFocusRing(c.Builder, r, 7, c.Theme.FocusRing)
	}
	return changed
}

// NewPasswordInput creates a masked TextInput with an inline show/hide toggle button.
func NewPasswordInput(placeholder string, fontSize int) *TextInput {
	ti := widgets.NewTextInput(placeholder, fontSize)
	ti.Password = true
	return ti
}

// AlertBanner renders a compact semantic status banner.
func (c *Context) AlertBanner(r Rect, kind ToastKind, title, body string) {
	th := c.Theme
	barCol := th.Info
	switch kind {
	case ToastSuccess:
		barCol = th.Success
	case ToastWarning:
		barCol = th.Warning
	case ToastError:
		barCol = th.Danger
	}
	c.Builder.Rect(r.X, r.Y, r.W, r.H, th.SurfaceSub, th.SurfaceSub, th.Border, 6, 1)
	c.Builder.Rect(r.X+1, r.Y+1, 4, max(r.H-2, 2), barCol, barCol, 0, 2, 0)
	c.Builder.PushClip(r.X+12, r.Y+4, max(r.W-20, 4), max(r.H-8, 4))
	if title != "" && body != "" {
		c.Builder.Text(r.X+14, r.Y+8, FontBold, 12, th.TextPrimary, title)
		c.Builder.Text(r.X+14, r.Y+26, FontSans, 12, th.TextSecondary, body)
	} else if title != "" {
		c.Builder.Text(r.X+14, r.Y+(r.H-13)*0.5, FontBold, 12, th.TextPrimary, title)
	} else {
		c.Builder.Text(r.X+14, r.Y+(r.H-13)*0.5, FontSans, 12, th.TextSecondary, body)
	}
	c.Builder.PopClip()
}

// MeasureText returns logical DIP width and height for s in the active context scale.
func (c *Context) MeasureText(s string, font FontID, pxSize int) (w, h float32) {
	scale := float32(1.0)
	if c != nil && c.Scale > 0.1 {
		scale = c.Scale
	}
	return render.MeasureText(s, font, pxSize, scale)
}

// Slider renders a continuous horizontal slider control and returns true when Value changes.
func (c *Context) Slider(r Rect, sl *Slider) bool {
	if c == nil || c.Builder == nil || c.Input == nil || sl == nil {
		return false
	}
	if c.Inspector != nil {
		id := sl.Label
		if id == "" {
			id = "Slider"
		}
		c.Inspector.Add(id, r, 2)
	}
	changed, redraw := sl.Update(r, c.Input)
	if redraw {
		c.RequestFrame()
	}
	sl.Draw(c.Builder, c.Theme, r, c.Accent)
	return changed
}

// Stepper renders a numeric +/- stepper control and returns true when Value changes.
func (c *Context) Stepper(r Rect, sp *Stepper) bool {
	if c == nil || c.Builder == nil || c.Input == nil || sp == nil {
		return false
	}
	if c.Inspector != nil {
		id := sp.Label
		if id == "" {
			id = "Stepper"
		}
		c.Inspector.Add(id, r, 2)
	}
	changed, redraw := sp.Update(r, c.Input)
	if redraw {
		c.RequestFrame()
	}
	sp.Draw(c.Builder, c.Theme, r, c.Accent)
	return changed
}

// TextArea renders a multi-line editable text box with wrapping and selection.
func (c *Context) TextArea(r Rect, ta *TextArea) bool {
	if c == nil || c.Builder == nil || c.Input == nil || ta == nil {
		return false
	}
	label := ta.Placeholder
	if label == "" {
		label = "TextArea"
	}
	if c.Inspector != nil {
		c.Inspector.Add(label, r, 2)
	}
	focusID := ta.FocusID()
	if c.Focus != nil {
		c.Focus.RegisterWithRole(focusID, "text", label)
		if c.Focus.IsFocused(focusID) {
			if !ta.Focused {
				ta.Focus()
				ta.EnsureCursorVisible(r, c.Scale)
				c.RequestFrame()
			}
		} else if c.Focus.KeyNavActive && ta.Focused {
			ta.Focused = false
			ta.SelAnchor = ta.Cursor
			c.RequestFrame()
		}
	}
	changed, redraw := ta.Update(r, c.Input)
	if redraw {
		c.RequestFrame()
	}
	if c.Focus != nil && ta.Focused && !c.Focus.KeyNavActive {
		c.Focus.TrackFocus(focusID)
	}
	ta.Draw(c.Builder, c.Theme, r, c.Accent)
	if ta.Focused {
		c.imeActive = true
		c.imeRect = ta.CaretRect(r, c.Scale)
		if !c.ReducedMotion {
			c.requestWakeAfterMs(ta.NextBlinkMs())
		}
	}
	if c.Focus != nil && c.Focus.IsFocused(focusID) {
		widgets.DrawFocusRing(c.Builder, r, 6, c.Theme.FocusRing)
	}
	return changed
}

// Accordion renders an expandable section accordion shell and returns each section's body rect.
func (c *Context) Accordion(id string, r Rect, acc *Accordion) ([]Rect, bool) {
	if c == nil || c.Builder == nil || c.Input == nil || acc == nil {
		return nil, false
	}
	if id == "" {
		id = "Accordion"
	}
	if c.Inspector != nil {
		c.Inspector.Add(id, r, 1)
	}
	changed, redraw := acc.Update(r, c.Input)
	if redraw || acc.StepAnim(c.DT()) {
		c.RequestFrame()
	}
	return acc.DrawShell(c.Builder, c.Theme, r, c.Accent), changed
}

// ColorPicker renders an HSV + alpha color picker inside r and returns true when the color changes.
func (c *Context) ColorPicker(r Rect, cp *ColorPicker) bool {
	if c == nil || c.Builder == nil || c.Input == nil || cp == nil {
		return false
	}
	if c.Inspector != nil {
		c.Inspector.Add("ColorPicker", r, 1)
	}
	changed := cp.Draw(c.Builder, c.Theme, c.Input, r)
	if changed {
		c.RequestFrame()
	}
	return changed
}

// DatePicker renders an interactive calendar date picker inside r and returns true on selection change.
func (c *Context) DatePicker(r Rect, dp *DatePicker) bool {
	if c == nil || c.Builder == nil || c.Input == nil || dp == nil {
		return false
	}
	if c.Inspector != nil {
		c.Inspector.Add("DatePicker", r, 1)
	}
	if dp.I18n == nil {
		dp.I18n = c.I18n
	}
	changed := dp.Draw(c.Builder, c.Theme, c.Input, r, c.Accent)
	if changed {
		c.RequestFrame()
	}
	return changed
}
