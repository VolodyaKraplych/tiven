package ui

import (
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/platform"
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

// Zero-overhead type aliases so applications can import only pkg/ui for everyday layouts and widgets.
type (
	Color            = core.Color
	Rect             = core.Rect
	Point            = core.Point
	Theme            = core.ThemePalette
	Input            = core.InputSnapshot
	FontID           = core.FontID
	Key              = core.Key
	ModMask          = core.ModMask
	WindowAction     = core.WindowAction
	ResizeEdge       = core.ResizeEdge
	CursorShape      = core.CursorShape
	DecorMode        = core.DecorMode
	TextAlign        = widgets.TextAlign
	EaseKind         = core.EaseKind
	Tween            = core.Tween
	AnimFloat        = core.AnimFloat
	FocusManager     = core.FocusManager
	StrBuf           = core.StrBuf
	Texture          = render.Texture
	ToastKind        = widgets.ToastKind
	TableColumn      = widgets.TableColumn
	TableRow         = widgets.TableRow
	TreeNode         = widgets.TreeNode
	TextInput        = widgets.TextInput
	TextArea         = widgets.TextArea
	ScrollView       = widgets.ScrollView
	Checkbox         = widgets.Checkbox
	RadioGroup       = widgets.RadioGroup
	Slider           = widgets.Slider
	Stepper          = widgets.Stepper
	Accordion        = widgets.Accordion
	AccordionSection = widgets.AccordionSection
	ColorPicker      = widgets.ColorPicker
	DatePicker       = widgets.DatePicker
	SegmentedControl = widgets.SegmentedControl
	StepList         = widgets.StepList
	ModalDialog      = widgets.ModalDialog
	ModalOptions     = widgets.ModalOptions
	LogView          = widgets.LogView
	LogLevel         = widgets.LogLevel
	DataTable        = widgets.DataTable
	TreeView         = widgets.TreeView
	CodeEditor       = widgets.CodeEditor
	RichText         = widgets.RichText
	ContextMenu      = widgets.ContextMenu
	ContextMenuItem  = widgets.ContextMenuItem
	LiveChart        = widgets.LiveChart
	ChartSeries      = widgets.ChartSeries
	Notification     = platform.Notification
	NotifyUrgency    = platform.NotifyUrgency
	Tray             = platform.Tray
	TrayOptions      = platform.TrayOptions
	TrayEvent        = platform.TrayEvent
)

// Window decoration modes.
const (
	DecorAuto = core.DecorAuto
	DecorCSD  = core.DecorCSD
	DecorSSD  = core.DecorSSD
	DecorNone = core.DecorNone
)

// Window control actions.
const (
	WinNone      = core.WinNone
	WinMove      = core.WinMove
	WinMinimize  = core.WinMinimize
	WinToggleMax = core.WinToggleMax
	WinClose     = core.WinClose
)

// Window resize edges.
const (
	EdgeNone        = core.EdgeNone
	EdgeTop         = core.EdgeTop
	EdgeBottom      = core.EdgeBottom
	EdgeLeft        = core.EdgeLeft
	EdgeTopLeft     = core.EdgeTopLeft
	EdgeBottomLeft  = core.EdgeBottomLeft
	EdgeRight       = core.EdgeRight
	EdgeTopRight    = core.EdgeTopRight
	EdgeBottomRight = core.EdgeBottomRight
)

// Cursor shapes.
const (
	CursorDefault  = core.CursorDefault
	CursorPointer  = core.CursorPointer
	CursorText     = core.CursorText
	CursorResizeNS = core.CursorResizeNS
	CursorResizeEW = core.CursorResizeEW
	CursorResizeNW = core.CursorResizeNW
	CursorResizeNE = core.CursorResizeNE
)

// Horizontal text alignment modes.
const (
	AlignLeft   = widgets.AlignLeft
	AlignCenter = widgets.AlignCenter
	AlignRight  = widgets.AlignRight
)

// Toast notification kinds.
const (
	ToastInfo    = widgets.ToastInfo
	ToastSuccess = widgets.ToastSuccess
	ToastWarning = widgets.ToastWarning
	ToastError   = widgets.ToastError
)

// Log severity levels.
const (
	LogInfo  = widgets.LogInfo
	LogWarn  = widgets.LogWarn
	LogError = widgets.LogError
)

// Animation easing curves.
const (
	EaseLinear     = core.EaseLinear
	EaseOutCubic   = core.EaseOutCubicKind
	EaseInOutCubic = core.EaseInOutCubicKind
	EaseOutBack    = core.EaseOutBackKind
)

// Font slot IDs.
const (
	FontSans = core.FontSans
	FontBold = core.FontBold
	FontMono = core.FontMono
)

// Special key codes.
const (
	KeyNone      = core.KeyNone
	KeyEsc       = core.KeyEsc
	KeyBackspace = core.KeyBackspace
	KeyEnter     = core.KeyEnter
	KeyTab       = core.KeyTab
	KeyDelete    = core.KeyDelete
	KeyLeft      = core.KeyLeft
	KeyRight     = core.KeyRight
	KeyHome      = core.KeyHome
	KeyEnd       = core.KeyEnd
	KeyUp        = core.KeyUp
	KeyDown      = core.KeyDown
	KeyF12       = core.KeyF12
)

// Keyboard modifier bitmask.
const (
	ModNone  = core.ModNone
	ModShift = core.ModShift
	ModCtrl  = core.ModCtrl
	ModAlt   = core.ModAlt
	ModSuper = core.ModSuper
)

// ButtonVariant selects the semantic visual style for ButtonOpt.
type ButtonVariant uint8

const (
	ButtonSecondary ButtonVariant = iota
	ButtonPrimary
	ButtonDanger
	ButtonSuccess
)

// ButtonOptions configures optional icons, variant, disabled state, and radius for ButtonOpt.
type ButtonOptions struct {
	Variant      ButtonVariant
	LeadingIcon  string
	TrailingIcon string
	Disabled     bool
	Radius       float32
}

// DefaultDarkTheme returns a value copy of the built-in dark theme palette.
func DefaultDarkTheme() Theme { return core.DefaultDarkTheme() }

// DefaultLightTheme returns a value copy of the built-in light theme palette.
func DefaultLightTheme() Theme { return core.DefaultLightTheme() }

// TruncateText truncates s with "..." to fit within maxW DIPs (results are cached).
func TruncateText(s string, font FontID, pxSize int, maxW, scale float32) string {
	return widgets.TruncateText(s, font, pxSize, maxW, scale)
}

// WithAlpha returns col with its alpha channel replaced by a.
func WithAlpha(col Color, a uint8) Color {
	return core.WithAlpha(col, a)
}

// Lerp linearly interpolates between a and b for t.
func Lerp(a, b, t float32) float32 {
	return core.Lerp(a, b, t)
}

// LerpColor linearly interpolates ARGB channels between c1 and c2 for t.
func LerpColor(c1, c2 Color, t float32) Color {
	return core.LerpColor(c1, c2, t)
}
