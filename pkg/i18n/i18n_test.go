package i18n

import (
	"testing"
	"testing/fstest"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func TestPluralCategories(t *testing.T) {
	ukCases := []struct {
		n    int
		want string
	}{
		{0, "many"}, {1, "one"}, {2, "few"}, {3, "few"}, {4, "few"},
		{5, "many"}, {10, "many"}, {11, "many"}, {12, "many"}, {14, "many"},
		{20, "many"}, {21, "one"}, {22, "few"}, {25, "many"}, {101, "one"},
		{111, "many"}, {112, "many"},
	}
	for _, tc := range ukCases {
		if got := PluralCategory("uk-UA", tc.n); got != tc.want {
			t.Fatalf("uk-UA(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
	if got := PluralCategory("en", 0); got != "other" {
		t.Fatalf("en(0) = %q, want other", got)
	}
	if got := PluralCategory("en", 1); got != "one" {
		t.Fatalf("en(1) = %q, want one", got)
	}
	if got := PluralCategory("en", 2); got != "other" {
		t.Fatalf("en(2) = %q, want other", got)
	}
	if got := PluralCategory("pl", 1); got != "one" {
		t.Fatalf("pl(1) = %q, want one", got)
	}
	if got := PluralCategory("pl", 3); got != "few" {
		t.Fatalf("pl(3) = %q, want few", got)
	}
	if got := PluralCategory("pl", 5); got != "many" {
		t.Fatalf("pl(5) = %q, want many", got)
	}
}

func TestParseFTLAndPlurals(t *testing.T) {
	ftl := []byte(`
# Sample Fluent catalog
-brand = tiven

app.title = { -brand } Studio
app.greet =
    Привіт, { $name }!
files.count = { $count ->
    [one] { $count } файл
    [few] { $count } файли
    [many] { $count } файлів
   *[other] { $count } файлу
}
`)
	b := New("en")
	if err := b.LoadBytes("uk", FormatFTL, ftl); err != nil {
		t.Fatalf("LoadBytes FTL: %v", err)
	}
	b.SetLocale("uk")
	if got := b.T("app.title"); got != "tiven Studio" {
		t.Fatalf("term resolution got %q, want %q", got, "tiven Studio")
	}
	var sb core.StrBuf
	if got := b.Format(&sb, "app.greet", Str("name", "Світ")); got != "Привіт, Світ!" {
		t.Fatalf("greet got %q", got)
	}
	checks := map[int]string{
		0:  "0 файлів",
		1:  "1 файл",
		2:  "2 файли",
		4:  "4 файли",
		5:  "5 файлів",
		11: "11 файлів",
		12: "12 файлів",
		21: "21 файл",
		22: "22 файли",
		25: "25 файлів",
	}
	for n, want := range checks {
		if got := b.Format(&sb, "files.count", Int("count", n)); got != want {
			t.Fatalf("files.count(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestParseJSONYAMLTOML(t *testing.T) {
	b := New("en")

	jsonData := []byte(`{
		"dialog": {"close": "Close JSON", "confirm": "OK"},
		"hello": "Hi, {name}!"
	}`)
	if err := b.LoadBytes("en", FormatJSON, jsonData); err != nil {
		t.Fatalf("LoadBytes JSON: %v", err)
	}

	yamlData := []byte(`
# YAML catalog
dialog:
  close: "Закрити YAML"
  note: 'line one'
status:
  fps: "FPS: { $fps }"
`)
	if err := b.LoadBytes("uk", FormatYAML, yamlData); err != nil {
		t.Fatalf("LoadBytes YAML: %v", err)
	}

	tomlData := []byte(`
# TOML catalog
[menu]
open = "Open TOML"
escape = "Line1\nLine2"

[menu.sub]
help = 'Need { $topic }?'
`)
	if err := b.LoadBytes("de", FormatTOML, tomlData); err != nil {
		t.Fatalf("LoadBytes TOML: %v", err)
	}

	var sb core.StrBuf
	b.SetLocale("en")
	if got := b.T("dialog.close"); got != "Close JSON" {
		t.Fatalf("JSON close = %q", got)
	}
	if got := b.Format(&sb, "hello", Str("name", "tiven")); got != "Hi, tiven!" {
		t.Fatalf("JSON hello = %q", got)
	}

	b.SetLocale("uk")
	if got := b.T("dialog.close"); got != "Закрити YAML" {
		t.Fatalf("YAML close = %q", got)
	}
	if got := b.T("dialog.note"); got != "line one" {
		t.Fatalf("YAML note = %q", got)
	}
	if got := b.Format(&sb, "status.fps", Float("fps", 60.5, 1)); got != "FPS: 60.5" {
		t.Fatalf("YAML fps = %q", got)
	}

	b.SetLocale("de")
	if got := b.T("menu.open"); got != "Open TOML" {
		t.Fatalf("TOML open = %q", got)
	}
	if got := b.T("menu.escape"); got != "Line1\nLine2" {
		t.Fatalf("TOML escape = %q", got)
	}
	if got := b.Format(&sb, "menu.sub.help", Str("topic", "i18n")); got != "Need i18n?" {
		t.Fatalf("TOML help = %q", got)
	}
}

func TestLoadFSAndFallbackChain(t *testing.T) {
	fsys := fstest.MapFS{
		"locales/en.ftl":     {Data: []byte("only.en = From EN\nonly.base = EN base\n")},
		"locales/uk.ftl":     {Data: []byte("only.base = UK base\nonly.region = UK base region\n")},
		"locales/uk-UA.json": {Data: []byte(`{"only": {"region": "UK-UA exact"}}`)},
		"locales/fr.yaml":    {Data: []byte("only:\n  fr: Bonjour\n")},
		"locales/pl.toml":    {Data: []byte("[only]\npl = \"Cześć\"\n")},
	}
	b := New("en")
	if err := b.LoadFS(fsys, "locales"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	b.SetLocale("uk-UA")
	if got := b.T("only.region"); got != "UK-UA exact" {
		t.Fatalf("exact match got %q", got)
	}
	if got := b.T("only.base"); got != "UK base" {
		t.Fatalf("base fallback got %q", got)
	}
	if got := b.T("only.en"); got != "From EN" {
		t.Fatalf("bundle fallback got %q", got)
	}
	if got := b.T("missing.key"); got != "missing.key" {
		t.Fatalf("missing key fallback got %q", got)
	}
	b.SetLocale("fr")
	if got := b.T("only.fr"); got != "Bonjour" {
		t.Fatalf("fr yaml got %q", got)
	}
	b.SetLocale("pl")
	if got := b.T("only.pl"); got != "Cześć" {
		t.Fatalf("pl toml got %q", got)
	}
}

func TestDetectSystemLocale(t *testing.T) {
	t.Setenv("LC_ALL", "uk_UA.UTF-8")
	t.Setenv("LC_MESSAGES", "en_US.UTF-8")
	t.Setenv("LANG", "C")
	if got := DetectSystemLocale(); got != "uk-UA" {
		t.Fatalf("LC_ALL uk_UA.UTF-8 -> %q, want uk-UA", got)
	}
	t.Setenv("LC_ALL", "C")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "POSIX")
	if got := DetectSystemLocale(); got != "en" {
		t.Fatalf("POSIX -> %q, want en", got)
	}
}

func TestFTLMultilineAttributesAndZeroAlloc(t *testing.T) {
	ftl := `
# Header comment
disk-plan =
    Erase { $device }
    and create GPT layout
    .tooltip = Destructive disk action

# Following message after comment
item-count = { $count ->
    [one] { $count } item
   *[other] { $count } items
}
`
	b := New("en")
	if err := b.LoadBytes("en", FormatFTL, []byte(ftl)); err != nil {
		t.Fatalf("LoadBytes: %v", err)
	}
	b.SetLocale("en")
	var sb core.StrBuf
	got := b.Format(&sb, "disk-plan", Str("device", "/dev/nvme0n1"))
	want := "Erase /dev/nvme0n1\nand create GPT layout"
	if got != want {
		t.Fatalf("multiline got %q, want %q", got, want)
	}
	if attr := b.T("disk-plan.tooltip"); attr != "Destructive disk action" {
		t.Fatalf("attr got %q", attr)
	}
	if p := b.Format(&sb, "item-count", Int("count", 3)); p != "3 items" {
		t.Fatalf("plural got %q", p)
	}
	allocs := testing.AllocsPerRun(200, func() {
		benchSink = b.T("disk-plan.tooltip")
		benchSink = b.Format(&sb, "disk-plan", Str("device", "/dev/nvme0n1"))
	})
	if allocs != 0 {
		t.Fatalf("FTL T/Format allocated %.2f times/run, expected 0", allocs)
	}
}

var benchSink string

func BenchmarkI18nT(b *testing.B) {
	loc := DefaultBundle()
	b.ReportAllocs()
	for b.Loop() {
		benchSink = loc.T("datepicker.month.10")
	}
}

func BenchmarkI18nFormatPlural(b *testing.B) {
	loc := DefaultBundle()
	var sb core.StrBuf
	counts := [4]int{1, 2, 5, 21}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		n := counts[i&3]
		benchSink = loc.Format(&sb, "nodegraph.status",
			Int("zoom", 100),
			Int("nodes", n),
			Int("edges", n+1),
		)
		i++
	}
}
