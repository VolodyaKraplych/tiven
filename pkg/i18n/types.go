package i18n

// Format identifies a localization catalog file format.
type Format uint8

const (
	FormatAuto Format = iota
	FormatFTL
	FormatJSON
	FormatYAML
	FormatTOML
)

type argKind uint8

const (
	argString argKind = iota
	argInt
	argFloat
)

// Arg is a stack-allocated typed template argument avoiding any/interface boxing.
type Arg struct {
	Name   string
	kind   argKind
	strVal string
	intVal int
	fltVal float32
	dec    int
}

// Str constructs a string template argument.
func Str(name, v string) Arg {
	return Arg{Name: name, kind: argString, strVal: v}
}

// Int constructs an integer template argument (also used as plural selector).
func Int(name string, v int) Arg {
	return Arg{Name: name, kind: argInt, intVal: v}
}

// Float constructs a floating-point template argument formatted to dec decimal places.
func Float(name string, v float32, dec int) Arg {
	return Arg{Name: name, kind: argFloat, fltVal: v, dec: dec}
}

type partKind uint8

const (
	partLit partKind = iota
	partVar
	partTerm
	partSelect
)

type selectVariant struct {
	key       string
	isDefault bool
	parts     []msgPart
}

type msgPart struct {
	kind     partKind
	text     string // literal text, variable name, or term id
	variants []selectVariant
}

type message struct {
	static  string
	dynamic bool
	parts   []msgPart
}

type parsedCatalog struct {
	terms    map[string]string
	messages map[string]message
}
