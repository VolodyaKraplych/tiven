package widgets

import (
	"hash/maphash"
	"strconv"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

var nextTextFocusID atomic.Uint64

func allocTextFocusID(prefix string) string {
	return prefix + strconv.FormatUint(nextTextFocusID.Add(1), 10)
}

// Unicode Word-Boundary Helpers (Cyrillic + Latin + Digits)

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func prevWordIndex(runes []rune, idx int) int {
	if idx <= 0 {
		return 0
	}
	i := idx - 1
	for i > 0 && !isWordRune(runes[i]) {
		i--
	}
	for i > 0 && isWordRune(runes[i-1]) {
		i--
	}
	return i
}

func nextWordIndex(runes []rune, idx int) int {
	n := len(runes)
	if idx >= n {
		return n
	}
	i := idx
	for i < n && isWordRune(runes[i]) {
		i++
	}
	for i < n && !isWordRune(runes[i]) {
		i++
	}
	return i
}

func wordRangeAt(runes []rune, idx int) (int, int) {
	n := len(runes)
	if n == 0 {
		return 0, 0
	}
	if idx >= n {
		idx = n - 1
	}
	if idx < 0 {
		idx = 0
	}
	a, b := idx, idx
	if isWordRune(runes[idx]) {
		for a > 0 && isWordRune(runes[a-1]) {
			a--
		}
		for b < n && isWordRune(runes[b]) {
			b++
		}
	} else {
		for a > 0 && !isWordRune(runes[a-1]) && runes[a-1] != '\n' {
			a--
		}
		for b < n && !isWordRune(runes[b]) && runes[b] != '\n' {
			b++
		}
	}
	return a, b
}

type truncCacheEntry struct {
	src    string
	fontID core.FontID
	pxSize int
	maxWi  int
	scaleI int
	result string
	resW   float32
	resH   float32
}

var (
	truncCache    [1024]truncCacheEntry
	truncHashSeed = maphash.MakeSeed()
)

func truncateTextMeasured(s string, fontID core.FontID, pxSize int, maxW float32, scale float32) (string, float32, float32) {
	w, h := render.MeasureText(s, fontID, pxSize, scale)
	if w <= maxW || maxW <= 0 {
		return s, w, h
	}
	maxWi := int(maxW)
	scaleI := int(scale * 100)
	hval := maphash.String(truncHashSeed, s)
	slot := (hval ^ uint64(int(fontID)*31+pxSize*17+maxWi*7+scaleI*13)) & 1023
	ce := &truncCache[slot]
	if ce.src == s && ce.fontID == fontID && ce.pxSize == pxSize && ce.maxWi == maxWi && ce.scaleI == scaleI {
		return ce.result, ce.resW, ce.resH
	}
	var scratch [256]byte
	runes := []rune(s)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		b := scratch[:0]
		for i := range mid {
			b = utf8.AppendRune(b, runes[i])
		}
		b = append(b, '.', '.', '.')
		cw, _ := render.MeasureTextBytes(b, fontID, pxSize, scale)
		if cw <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	res := "..."
	if lo > 0 {
		res = string(runes[:lo]) + "..."
	}
	rw, rh := render.MeasureText(res, fontID, pxSize, scale)
	ce.src = s
	ce.fontID = fontID
	ce.pxSize = pxSize
	ce.maxWi = maxWi
	ce.scaleI = scaleI
	ce.result = res
	ce.resW = rw
	ce.resH = rh
	return res, rw, rh
}

// TruncateText truncates s with "..." to fit within maxW DIPs (results are cached).
func TruncateText(s string, fontID core.FontID, pxSize int, maxW float32, scale float32) string {
	res, _, _ := truncateTextMeasured(s, fontID, pxSize, maxW, scale)
	return res
}

func truncateText(s string, fontID core.FontID, pxSize int, maxW float32, scale float32) string {
	return TruncateText(s, fontID, pxSize, maxW, scale)
}
