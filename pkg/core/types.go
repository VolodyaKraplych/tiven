package core

// FontID identifies a built-in font slot matching ui_common.h.
type FontID int

const (
	FontSans FontID = 0
	FontBold FontID = 1
	FontMono FontID = 2
)

// Key identifies a non-text keyboard key code matching ui_common.h.
type Key int

const (
	KeyNone      Key = 0
	KeyEsc       Key = 27
	KeyBackspace Key = 8
	KeyEnter     Key = 13
	KeyTab       Key = 9
	KeyDelete    Key = 127
	KeyLeft      Key = 1001
	KeyRight     Key = 1002
	KeyHome      Key = 1003
	KeyEnd       Key = 1004
	KeyUp        Key = 1005
	KeyDown      Key = 1006
	KeyF12       Key = 1012
)

// ModMask is a bitmask of keyboard modifiers matching ui_common.h.
type ModMask int

const (
	ModNone  ModMask = 0
	ModShift ModMask = 1
	ModCtrl  ModMask = 2
	ModAlt   ModMask = 4
	ModSuper ModMask = 8
)

// Has reports whether all modifier bits in flag are set in m.
func (m ModMask) Has(flag ModMask) bool {
	return (m & flag) == flag
}

// WindowAction identifies a compositor window control command matching ui_common.h.
type WindowAction int

const (
	WinNone      WindowAction = 0
	WinMove      WindowAction = 1
	WinMinimize  WindowAction = 2
	WinToggleMax WindowAction = 3
	WinClose     WindowAction = 4
)

// ResizeEdge identifies a window resize border/corner bitmask matching ui_common.h.
type ResizeEdge int

const (
	EdgeNone        ResizeEdge = 0
	EdgeTop         ResizeEdge = 1
	EdgeBottom      ResizeEdge = 2
	EdgeLeft        ResizeEdge = 4
	EdgeTopLeft     ResizeEdge = 5
	EdgeBottomLeft  ResizeEdge = 6
	EdgeRight       ResizeEdge = 8
	EdgeTopRight    ResizeEdge = 9
	EdgeBottomRight ResizeEdge = 10
)

// CursorShape identifies an OS pointer cursor matching ui_common.h.
type CursorShape int

const (
	CursorDefault  CursorShape = 0
	CursorPointer  CursorShape = 1
	CursorText     CursorShape = 2
	CursorResizeNS CursorShape = 3
	CursorResizeEW CursorShape = 4
	CursorResizeNW CursorShape = 5
	CursorResizeNE CursorShape = 6
)

// Window decoration modes matching ui_common.h
type DecorMode int

const (
	DecorAuto DecorMode = 0
	DecorCSD  DecorMode = 1
	DecorSSD  DecorMode = 2
	DecorNone DecorMode = 3
)

// InputSnapshot is the Go-side view of one polled frame's input events (in logical DIP coordinates).
type InputSnapshot struct {
	DndActive    bool
	DndX         int
	DndY         int
	DndDropped   bool
	MouseX       int
	MouseY       int
	MouseDown    bool
	PrevDown     bool
	Clicked      bool
	RightClicked bool
	IsCSD        bool
	IsMaximized  bool
	ScrollY      int
	KeyPressed   Key
	Mods         ModMask
	TextUTF8     string
	PreeditUTF8  string
	DroppedFiles []string
	Width        int
	Height       int
	Scale        float32
	Resized      bool
	ShouldClose  bool
	ClipboardGet func() string
	ClipboardSet func(string)
	WindowAction func(WindowAction)
	WindowResize func(ResizeEdge)
}

func (in *InputSnapshot) JustPressed() bool {
	if in == nil {
		return false
	}
	return in.MouseDown && !in.PrevDown
}

func (in *InputSnapshot) EffectiveScale() float32 {
	if in != nil && in.Scale > 0.1 {
		return in.Scale
	}
	return 1.0
}

type focusEntry struct {
	id    string
	role  string
	label string
}

// FocusManager handles keyboard Tab / Shift+Tab focus ring navigation.
type FocusManager struct {
	CurrentID    string
	KeyNavActive bool
	prevEntries  []focusEntry
	currEntries  []focusEntry
}

func (fm *FocusManager) BeginFrame(in *InputSnapshot, blocked bool) (redraw bool) {
	if fm == nil || in == nil {
		return false
	}
	pointerClick := in.JustPressed() || (in.Clicked && !in.PrevDown)
	if pointerClick || in.KeyPressed == KeyEsc {
		if fm.KeyNavActive {
			fm.KeyNavActive = false
			redraw = true
		}
		if pointerClick {
			fm.CurrentID = ""
		}
	}
	if !blocked && in.KeyPressed == KeyTab && (in.Mods&(ModCtrl|ModAlt|ModSuper)) == 0 && len(fm.prevEntries) > 0 {
		fm.KeyNavActive = true
		shift := in.Mods.Has(ModShift)
		idx := -1
		for i, e := range fm.prevEntries {
			if e.id == fm.CurrentID {
				idx = i
				break
			}
		}
		if idx < 0 {
			if shift {
				fm.CurrentID = fm.prevEntries[len(fm.prevEntries)-1].id
			} else {
				fm.CurrentID = fm.prevEntries[0].id
			}
		} else if shift {
			fm.CurrentID = fm.prevEntries[(idx-1+len(fm.prevEntries))%len(fm.prevEntries)].id
		} else {
			fm.CurrentID = fm.prevEntries[(idx+1)%len(fm.prevEntries)].id
		}
		redraw = true
	}
	fm.currEntries = fm.currEntries[:0]
	return redraw
}

func (fm *FocusManager) EndFrame() {
	if fm == nil {
		return
	}
	fm.prevEntries, fm.currEntries = fm.currEntries, fm.prevEntries[:0]
}

func (fm *FocusManager) Register(id string) {
	fm.RegisterWithRole(id, "widget", id)
}

func (fm *FocusManager) RegisterWithRole(id, role, label string) {
	if fm == nil {
		return
	}
	if role == "" {
		role = "widget"
	}
	if label == "" {
		label = id
	}
	fm.currEntries = append(fm.currEntries, focusEntry{id: id, role: role, label: label})
}

func (fm *FocusManager) FocusedInfo() (id, role, label string, active bool) {
	if fm == nil || !fm.KeyNavActive || fm.CurrentID == "" {
		return "", "", "", false
	}
	for i := range fm.prevEntries {
		if fm.prevEntries[i].id == fm.CurrentID {
			e := fm.prevEntries[i]
			return e.id, e.role, e.label, true
		}
	}
	return fm.CurrentID, "widget", fm.CurrentID, true
}

func (fm *FocusManager) IsFocused(id string) bool {
	return fm != nil && fm.KeyNavActive && fm.CurrentID == id
}

func (fm *FocusManager) Activated(id string, in *InputSnapshot) bool {
	if in == nil || !fm.IsFocused(id) {
		return false
	}
	return in.KeyPressed == KeyEnter || in.TextUTF8 == " "
}

// TrackFocus records id as the active control without enabling keyboard focus-ring visuals,
// so a subsequent Tab or Shift+Tab advances relative to id.
func (fm *FocusManager) TrackFocus(id string) {
	if fm == nil {
		return
	}
	fm.CurrentID = id
}

func (fm *FocusManager) SetFocus(id string) {
	if fm == nil {
		return
	}
	fm.CurrentID = id
	fm.KeyNavActive = true
}

func (fm *FocusManager) ClearFocus() {
	if fm == nil {
		return
	}
	fm.KeyNavActive = false
}
