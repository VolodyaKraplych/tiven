package widgets

import (
	"strings"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// RichSpanKind identifies inline styling inside a Markdown paragraph or list item.
type RichSpanKind uint8

const (
	SpanPlain RichSpanKind = iota
	SpanBold
	SpanCode
)

type richSpan struct {
	Kind RichSpanKind
	Text string
}

type richWrappedSeg struct {
	Kind RichSpanKind
	Text string
	X    float32
	W    float32
	H    float32
}

type richWrappedLine struct {
	Segs []richWrappedSeg
}

type richBlockKind uint8

const (
	blockParagraph richBlockKind = iota
	blockH1
	blockH2
	blockH3
	blockBullet
	blockQuote
	blockCode
	blockRule
)

type richBlock struct {
	Kind      richBlockKind
	Spans     []richSpan
	CodeLines []string
	Wrapped   []richWrappedLine
	Height    float32
}

// RichText is a Markdown and rich-text renderer.
// with cached word-wrapping and smooth inertial scrolling via ScrollView.
type RichText struct {
	blocks       []richBlock
	Scroll       *ScrollView
	TotalH       float32
	FontSize     int
	lastWrapW    float32
	lastScale    float32
	lastFontSize int
}

// NewRichText creates a RichText widget pre-parsed from Markdown source.
func NewRichText(markdown string) *RichText {
	rt := &RichText{
		Scroll:   NewScrollView(),
		FontSize: 13,
	}
	rt.SetMarkdown(markdown)
	return rt
}

func (rt *RichText) ensureScroll() *ScrollView {
	if rt.Scroll == nil {
		rt.Scroll = NewScrollView()
	}
	if rt.FontSize <= 0 {
		rt.FontSize = 13
	}
	return rt.Scroll
}

// BlockCount returns the number of parsed Markdown blocks.
func (rt *RichText) BlockCount() int {
	if rt == nil {
		return 0
	}
	return len(rt.blocks)
}

// SetMarkdown parses Markdown text into pre-built render blocks (allocates only on update).
func (rt *RichText) SetMarkdown(md string) {
	rt.blocks = rt.blocks[:0]
	rt.lastWrapW = 0
	inCode := false
	var codeBuf []string

	for raw := range strings.SplitSeq(md, "\n") {
		raw = strings.TrimSuffix(raw, "\r")
		trim := strings.TrimSpace(raw)
		if strings.HasPrefix(trim, "```") {
			if inCode {
				rt.blocks = append(rt.blocks, richBlock{
					Kind:      blockCode,
					CodeLines: codeBuf,
				})
				codeBuf = nil
				inCode = false
			} else {
				inCode = true
				codeBuf = nil
			}
			continue
		}
		if inCode {
			codeBuf = append(codeBuf, raw)
			continue
		}
		if trim == "" {
			continue
		}
		if trim == "---" || trim == "***" {
			rt.blocks = append(rt.blocks, richBlock{Kind: blockRule})
			continue
		}
		if strings.HasPrefix(trim, "### ") {
			rt.blocks = append(rt.blocks, richBlock{Kind: blockH3, Spans: parseInlineSpans(trim[4:])})
			continue
		}
		if strings.HasPrefix(trim, "## ") {
			rt.blocks = append(rt.blocks, richBlock{Kind: blockH2, Spans: parseInlineSpans(trim[3:])})
			continue
		}
		if strings.HasPrefix(trim, "# ") {
			rt.blocks = append(rt.blocks, richBlock{Kind: blockH1, Spans: parseInlineSpans(trim[2:])})
			continue
		}
		if strings.HasPrefix(trim, "> ") {
			rt.blocks = append(rt.blocks, richBlock{Kind: blockQuote, Spans: parseInlineSpans(trim[2:])})
			continue
		}
		if strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* ") {
			rt.blocks = append(rt.blocks, richBlock{Kind: blockBullet, Spans: parseInlineSpans(trim[2:])})
			continue
		}
		rt.blocks = append(rt.blocks, richBlock{Kind: blockParagraph, Spans: parseInlineSpans(trim)})
	}
	if inCode && len(codeBuf) > 0 {
		rt.blocks = append(rt.blocks, richBlock{Kind: blockCode, CodeLines: codeBuf})
	}
	rt.computeHeights()
}

func parseInlineSpans(s string) []richSpan {
	var out []richSpan
	i := 0
	n := len(s)
	plainStart := 0

	flushPlain := func(end int) {
		if end > plainStart {
			out = append(out, richSpan{Kind: SpanPlain, Text: s[plainStart:end]})
		}
	}

	for i < n {
		if i+1 < n && s[i] == '*' && s[i+1] == '*' {
			if closeIdx := strings.Index(s[i+2:], "**"); closeIdx >= 0 {
				flushPlain(i)
				out = append(out, richSpan{Kind: SpanBold, Text: s[i+2 : i+2+closeIdx]})
				i = i + 2 + closeIdx + 2
				plainStart = i
				continue
			}
		}
		if s[i] == '`' {
			if closeIdx := strings.IndexByte(s[i+1:], '`'); closeIdx >= 0 {
				flushPlain(i)
				out = append(out, richSpan{Kind: SpanCode, Text: s[i+1 : i+1+closeIdx]})
				i = i + 1 + closeIdx + 1
				plainStart = i
				continue
			}
		}
		i++
	}
	flushPlain(n)
	return out
}

func (rt *RichText) computeHeights() {
	total := float32(12)
	for i := range rt.blocks {
		b := &rt.blocks[i]
		nLines := max(len(b.Wrapped), 1)
		switch b.Kind {
		case blockH1:
			b.Height = float32(nLines)*24 + 12
		case blockH2:
			b.Height = float32(nLines)*22 + 8
		case blockH3:
			b.Height = float32(nLines)*20 + 5
		case blockRule:
			b.Height = 14
		case blockQuote:
			b.Height = float32(nLines)*20 + 12
		case blockCode:
			b.Height = float32(len(b.CodeLines))*18 + 18
		case blockBullet:
			b.Height = float32(nLines)*20 + 4
		default:
			b.Height = float32(nLines)*20 + 4
		}
		total += b.Height + 6
	}
	rt.TotalH = total + 12
}

// ensureWrapped caches word-wrapped lines for contentW, scale, and FontSize.
func (rt *RichText) ensureWrapped(contentW, scale float32) {
	dw := contentW - rt.lastWrapW
	if dw < 0 {
		dw = -dw
	}
	ds := scale - rt.lastScale
	if ds < 0 {
		ds = -ds
	}
	if dw < 1.0 && ds < 0.01 && rt.lastFontSize == rt.FontSize {
		return
	}
	rt.lastWrapW = contentW
	rt.lastScale = scale
	rt.lastFontSize = rt.FontSize
	for i := range rt.blocks {
		b := &rt.blocks[i]
		if b.Kind == blockRule || b.Kind == blockCode {
			b.Wrapped = nil
			continue
		}
		maxW := contentW
		baseFont := core.FontSans
		pxSize := rt.FontSize
		switch b.Kind {
		case blockH1:
			baseFont, pxSize = core.FontBold, 19
		case blockH2:
			baseFont, pxSize = core.FontBold, 16
		case blockH3:
			baseFont, pxSize = core.FontBold, 14
		case blockQuote:
			maxW = contentW - 18
		case blockBullet:
			maxW = contentW - 18
		}
		if maxW < 40 {
			maxW = 40
		}
		b.Wrapped = wrapRichSpans(b.Spans, maxW, baseFont, pxSize, scale)
	}
	rt.computeHeights()
}

func wrapRichSpans(spans []richSpan, maxW float32, baseFont core.FontID, pxSize int, scale float32) []richWrappedLine {
	var lines []richWrappedLine
	var cur []richWrappedSeg
	cx := float32(0)

	flush := func() {
		if len(cur) > 0 {
			lines = append(lines, richWrappedLine{Segs: cur})
			cur = nil
			cx = 0
		}
	}

	for _, sp := range spans {
		if sp.Kind == SpanCode {
			w, h := render.MeasureText(sp.Text, core.FontMono, pxSize-1, scale)
			adv := w + 8
			if cx > 0 && cx+w+4 > maxW {
				flush()
			}
			cur = append(cur, richWrappedSeg{Kind: SpanCode, Text: sp.Text, X: cx, W: w, H: h})
			cx += adv
			continue
		}
		font := baseFont
		if sp.Kind == SpanBold {
			font = core.FontBold
		}
		// Split by spaces while preserving word spacing (allocates only on resize/SetMarkdown)
		txt := sp.Text
		pos := 0
		for pos < len(txt) {
			nextSp := strings.IndexByte(txt[pos:], ' ')
			var word string
			if nextSp < 0 {
				word = txt[pos:]
				pos = len(txt)
			} else {
				word = txt[pos : pos+nextSp+1]
				pos += nextSp + 1
			}
			w, h := render.MeasureText(word, font, pxSize, scale)
			if cx > 0 && cx+w > maxW {
				flush()
				trimmed := strings.TrimLeft(word, " ")
				if trimmed != "" {
					word = trimmed
					w, h = render.MeasureText(word, font, pxSize, scale)
				}
			}
			// Merge adjacent segments of same kind on the same line for fewer draw calls
			gap := float32(0)
			if len(cur) > 0 {
				gap = cur[len(cur)-1].X + cur[len(cur)-1].W - cx
				if gap < 0 {
					gap = -gap
				}
			}
			if len(cur) > 0 && cur[len(cur)-1].Kind == sp.Kind && gap < 0.5 {
				cur[len(cur)-1].Text += word
				cur[len(cur)-1].W += w
			} else {
				cur = append(cur, richWrappedSeg{Kind: sp.Kind, Text: word, X: cx, W: w, H: h})
			}
			cx += w
		}
	}
	flush()
	if len(lines) == 0 {
		lines = append(lines, richWrappedLine{})
	}
	return lines
}

// Update handles wheel scroll and scrollbar dragging. Returns true if redraw needed.
func (rt *RichText) Update(r core.Rect, in *core.InputSnapshot, scale float32) bool {
	_ = scale
	if rt == nil || in == nil {
		return false
	}
	rt.ensureScroll()
	rt.Scroll.ContentHeight = rt.TotalH
	return rt.Scroll.Update(r, in, 1.0)
}

// StepAnim advances smooth scroll inertia. Returns true while animating.
func (rt *RichText) StepAnim(r core.Rect, dt float32) bool {
	if rt == nil || rt.Scroll == nil {
		return false
	}
	return rt.Scroll.StepAnim(r.H, dt)
}

// Draw renders the pre-parsed & cached word-wrapped Markdown blocks with strictly 0 heap allocations.
func (rt *RichText) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if rt == nil || u == nil {
		return
	}
	rt.ensureScroll()
	th = core.ResolveTheme(th)
	if accent == 0 {
		accent = th.Accent
	}
	u.Rect(r.X, r.Y, r.W, r.H, th.Surface, th.Surface, th.Border, 8, 1.0)

	inner := core.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}
	padX := float32(14)
	contentW := inner.W - rt.Scroll.ScrollbarW - padX*2 - 6
	if contentW < 40 {
		contentW = 40
	}
	rt.ensureWrapped(contentW, u.Scale)

	rt.Scroll.ContentHeight = rt.TotalH
	rt.Scroll.Begin(u, inner, true)

	cy := inner.Y + 10 - rt.Scroll.OffsetY

	for i := range rt.blocks {
		b := &rt.blocks[i]
		if cy > inner.Y+inner.H+16 {
			break
		}
		if cy+b.Height >= inner.Y-16 {
			switch b.Kind {
			case blockH1:
				rt.drawWrapped(u, th, inner.X+padX, cy, 24, core.FontBold, 19, th.TextPrimary, accent, b.Wrapped)
				u.Rect(inner.X+padX, cy+b.Height-8, contentW, 1.0, th.Border, 0, 0, 0, 0)
			case blockH2:
				rt.drawWrapped(u, th, inner.X+padX, cy+2, 22, core.FontBold, 16, accent, accent, b.Wrapped)
			case blockH3:
				rt.drawWrapped(u, th, inner.X+padX, cy+2, 20, core.FontBold, 14, th.TextPrimary, accent, b.Wrapped)
			case blockRule:
				u.Rect(inner.X+padX, cy+6, contentW, 1, th.Border, th.Border, 0, 0, 0)
			case blockQuote:
				u.Rect(inner.X+padX, cy, contentW, b.Height, th.SurfaceSub, th.SurfaceSub, 0, 6, 0)
				u.Rect(inner.X+padX, cy+3, 3, b.Height-6, accent, accent, 0, 2, 0)
				rt.drawWrapped(u, th, inner.X+padX+12, cy+6, 20, core.FontSans, rt.FontSize, th.TextSecondary, accent, b.Wrapped)
			case blockBullet:
				u.Rect(inner.X+padX+4, cy+8, 5, 5, accent, accent, 0, 2.5, 0)
				rt.drawWrapped(u, th, inner.X+padX+18, cy+2, 20, core.FontSans, rt.FontSize, th.TextPrimary, accent, b.Wrapped)
			case blockCode:
				codeX := inner.X + padX
				u.Rect(codeX, cy, contentW, b.Height, th.CodeBlockBg, th.CodeBlockBg, th.Border, 6, 1)
				u.PushClip(codeX+6, cy+2, contentW-12, b.Height-4)
				ly := cy + 9
				for _, cl := range b.CodeLines {
					u.Text(codeX+12, ly, core.FontMono, 12, th.TextPrimary, cl)
					ly += 18
				}
				u.PopClip()
			default:
				rt.drawWrapped(u, th, inner.X+padX, cy+2, 20, core.FontSans, rt.FontSize, th.TextPrimary, accent, b.Wrapped)
			}
		}
		cy += b.Height + 6
	}

	rt.Scroll.End(u, th, inner, accent)
}

func (rt *RichText) drawWrapped(u *render.UIBuilder, th *core.ThemePalette, x, y, lineH float32, baseFont core.FontID, pxSize int, baseCol, accent uint32, lines []richWrappedLine) {
	pillBg := th.InlineCodeBg
	ly := y
	for i := range lines {
		segs := lines[i].Segs
		for j := range segs {
			seg := &segs[j]
			sx := x + seg.X
			switch seg.Kind {
			case SpanBold:
				u.Text(sx, ly, core.FontBold, pxSize, th.TextPrimary, seg.Text)
			case SpanCode:
				u.Rect(sx-3, ly-1, seg.W+6, seg.H+3, pillBg, pillBg, th.Border, 4, 0.8)
				u.Text(sx, ly+1, core.FontMono, pxSize-1, accent, seg.Text)
			default:
				u.Text(sx, ly, baseFont, pxSize, baseCol, seg.Text)
			}
		}
		ly += lineH
	}
}
