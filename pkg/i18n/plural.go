package i18n

import "strings"

// baseLang normalizes a locale tag like "uk_UA.UTF-8" or "uk-UA" to its lowercase base ("uk").
func baseLang(locale string) string {
	s := strings.ToLower(strings.TrimSpace(locale))
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexAny(s, "-_"); i >= 0 {
		s = s[:i]
	}
	return s
}

// normalizeLocale converts "uk_UA.UTF-8" -> "uk-UA" while keeping base tags lowercase ("uk").
func normalizeLocale(locale string) string {
	s := strings.TrimSpace(locale)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	if s == "" || strings.EqualFold(s, "C") || strings.EqualFold(s, "POSIX") {
		return ""
	}
	s = strings.ReplaceAll(s, "_", "-")
	if i := strings.IndexByte(s, '-'); i >= 0 {
		return strings.ToLower(s[:i]) + "-" + strings.ToUpper(s[i+1:])
	}
	return strings.ToLower(s)
}

// PluralCategory returns the CLDR cardinal plural category for integer n in the given locale.
// Categories: "one", "few", "many", "other". Strictly zero allocations.
func PluralCategory(lang string, n int) string {
	if n < 0 {
		n = -n
	}
	switch baseLang(lang) {
	case "uk", "ru", "be":
		mod10 := n % 10
		mod100 := n % 100
		if mod10 == 1 && mod100 != 11 {
			return "one"
		}
		if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
			return "few"
		}
		if mod10 == 0 || (mod10 >= 5 && mod10 <= 9) || (mod100 >= 11 && mod100 <= 14) {
			return "many"
		}
		return "other"
	case "pl":
		if n == 1 {
			return "one"
		}
		mod10 := n % 10
		mod100 := n % 100
		if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
			return "few"
		}
		return "many"
	default: // en, de, es, fr, etc.
		if n == 1 {
			return "one"
		}
		return "other"
	}
}
