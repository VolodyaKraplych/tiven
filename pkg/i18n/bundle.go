package i18n

import (
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

//go:embed locales/*.ftl
var embeddedLocales embed.FS

// Bundle stores pre-compiled localization catalogs with strictly zero allocations on T and Format.
type Bundle struct {
	active   string
	base     string
	fallback string
	catalogs map[string]map[string]message
}

var (
	defaultOnce   sync.Once
	defaultBundle *Bundle
)

// New creates an empty Bundle with the given fallback locale (default "en").
func New(fallback string) *Bundle {
	fb := normalizeLocale(fallback)
	if fb == "" {
		fb = "en"
	}
	return &Bundle{
		active:   fb,
		base:     baseLang(fb),
		fallback: fb,
		catalogs: make(map[string]map[string]message, 4),
	}
}

// NewDefault creates a mutable Bundle preloaded with the embedded en.ftl and uk.ftl catalogs.
func NewDefault() *Bundle {
	b := New("en")
	if err := b.LoadFS(embeddedLocales, "locales"); err != nil {
		panic("i18n: failed to load embedded locales: " + err.Error())
	}
	b.SetLocale("uk")
	return b
}

// DefaultBundle returns the shared read-only default Bundle (embedded en.ftl + uk.ftl, active "uk").
func DefaultBundle() *Bundle {
	defaultOnce.Do(func() {
		defaultBundle = NewDefault()
	})
	return defaultBundle
}

// Resolve returns b if non-nil, otherwise the read-only DefaultBundle.
func Resolve(b *Bundle) *Bundle {
	if b != nil {
		return b
	}
	return DefaultBundle()
}

// DetectSystemLocale inspects LC_ALL, LC_MESSAGES, and LANG and returns a normalized locale tag.
func DetectSystemLocale() string {
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := normalizeLocale(os.Getenv(env)); v != "" {
			return v
		}
	}
	return "en"
}

// SetLocale switches the active locale (e.g. "uk", "uk-UA", "en").
func (b *Bundle) SetLocale(locale string) {
	if b == nil {
		return
	}
	n := normalizeLocale(locale)
	if n == "" {
		n = b.fallback
	}
	b.active = n
	b.base = baseLang(n)
}

// Locale returns the currently active normalized locale tag.
func (b *Bundle) Locale() string {
	if b == nil {
		return "en"
	}
	return b.active
}

// Locales returns the sorted list of loaded locale tags.
func (b *Bundle) Locales() []string {
	if b == nil {
		return nil
	}
	out := make([]string, 0, len(b.catalogs))
	for k := range b.catalogs {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// LoadBytes parses and merges a localization catalog into locale.
func (b *Bundle) LoadBytes(locale string, format Format, data []byte) error {
	if b == nil {
		return fmt.Errorf("i18n: nil bundle")
	}
	loc := normalizeLocale(locale)
	if loc == "" {
		return fmt.Errorf("i18n: invalid locale %q", locale)
	}
	if format == FormatAuto {
		format = sniffFormat(data)
	}
	var cat parsedCatalog
	var err error
	switch format {
	case FormatFTL:
		cat, err = parseFTL(data)
	case FormatJSON:
		cat, err = parseJSON(data)
	case FormatYAML:
		cat, err = parseYAML(data)
	case FormatTOML:
		cat, err = parseTOML(data)
	default:
		return fmt.Errorf("i18n: unsupported format %d", format)
	}
	if err != nil {
		return err
	}
	dst, ok := b.catalogs[loc]
	if !ok {
		dst = make(map[string]message, len(cat.messages))
		b.catalogs[loc] = dst
	}
	maps.Copy(dst, cat.messages)
	return nil
}

// LoadFS loads all .ftl, .json, .yaml, .yml, and .toml files from dir inside fsys.
// The locale tag is taken from each file's basename without extension (e.g. "uk-UA.ftl" -> "uk-UA").
func (b *Bundle) LoadFS(fsys fs.FS, dir string) error {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return err
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		ext := strings.ToLower(path.Ext(name))
		var fmtKind Format
		switch ext {
		case ".ftl":
			fmtKind = FormatFTL
		case ".json":
			fmtKind = FormatJSON
		case ".yaml", ".yml":
			fmtKind = FormatYAML
		case ".toml":
			fmtKind = FormatTOML
		default:
			continue
		}
		locale := strings.TrimSuffix(name, path.Ext(name))
		raw, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return err
		}
		if err := b.LoadBytes(locale, fmtKind, raw); err != nil {
			return fmt.Errorf("i18n %s: %w", name, err)
		}
	}
	return nil
}

func sniffFormat(data []byte) Format {
	s := strings.TrimSpace(string(data))
	if strings.HasPrefix(s, "{") {
		return FormatJSON
	}
	if strings.HasPrefix(s, "[") {
		return FormatTOML
	}
	return FormatFTL
}

func (b *Bundle) lookup(key string) (message, string, bool) {
	if cat, ok := b.catalogs[b.active]; ok {
		if m, ok := cat[key]; ok {
			return m, b.active, true
		}
	}
	if b.base != b.active {
		if cat, ok := b.catalogs[b.base]; ok {
			if m, ok := cat[key]; ok {
				return m, b.base, true
			}
		}
	}
	if b.fallback != b.active && b.fallback != b.base {
		if cat, ok := b.catalogs[b.fallback]; ok {
			if m, ok := cat[key]; ok {
				return m, b.fallback, true
			}
		}
	}
	return message{}, b.active, false
}

// T returns the localized static string for key using the fallback chain
// (active -> base -> fallback -> key). Strictly zero allocations.
func (b *Bundle) T(key string) string {
	if b == nil {
		return key
	}
	m, _, ok := b.lookup(key)
	if !ok {
		return key
	}
	if m.dynamic {
		return key
	}
	return m.static
}

// Format interpolates a pre-compiled localized template into dst using typed Args.
// Returns dst.StringUnsafe() with strictly zero heap allocations.
func (b *Bundle) Format(dst *core.StrBuf, key string, args ...Arg) string {
	dst.Reset()
	if b == nil {
		return dst.Str(key).StringUnsafe()
	}
	m, lang, ok := b.lookup(key)
	if !ok {
		return dst.Str(key).StringUnsafe()
	}
	if !m.dynamic {
		return dst.Str(m.static).StringUnsafe()
	}
	writeParts(dst, lang, m.parts, args)
	return dst.StringUnsafe()
}

func writeParts(dst *core.StrBuf, lang string, parts []msgPart, args []Arg) {
	for i := range parts {
		p := &parts[i]
		switch p.kind {
		case partLit:
			dst.Str(p.text)
		case partVar:
			writeArg(dst, findArg(args, p.text))
		case partSelect:
			arg := findArg(args, p.text)
			if arg == nil || len(p.variants) == 0 {
				continue
			}
			chosen := selectVariantMatch(lang, p.variants, arg)
			if chosen != nil {
				writeParts(dst, lang, chosen.parts, args)
			}
		}
	}
}

func findArg(args []Arg, name string) *Arg {
	for i := range args {
		if args[i].Name == name {
			return &args[i]
		}
	}
	return nil
}

func writeArg(dst *core.StrBuf, a *Arg) {
	if a == nil {
		return
	}
	switch a.kind {
	case argString:
		dst.Str(a.strVal)
	case argInt:
		dst.Int(a.intVal)
	case argFloat:
		dst.Float32(a.fltVal, a.dec)
	}
}

func selectVariantMatch(lang string, variants []selectVariant, arg *Arg) *selectVariant {
	var def *selectVariant
	cat := ""
	if arg.kind == argInt {
		cat = PluralCategory(lang, arg.intVal)
	}
	for i := range variants {
		v := &variants[i]
		if v.isDefault {
			def = v
		}
		if arg.kind == argString && v.key == arg.strVal {
			return v
		}
		if arg.kind == argInt && v.key == cat {
			return v
		}
	}
	return def
}
