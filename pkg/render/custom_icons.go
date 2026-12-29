package render

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

// RegisterSVGIcon compiles a 24x24 SVG path `d` string under name.
func RegisterSVGIcon(name, pathData string) {
	RegisterSVGIconViewBox(name, pathData, 24, 24)
}

// RegisterSVGIconViewBox compiles an SVG path `d` string with a custom viewBox.
func RegisterSVGIconViewBox(name, pathData string, vbW, vbH float32) {
	if name == "" {
		return
	}
	if vbW <= 0 {
		vbW = 24
	}
	if vbH <= 0 {
		vbH = 24
	}
	p := ParseSVGPath(pathData)
	svgIconMu.Lock()
	next := maps.Clone(initSVGIconsLocked())
	next[name] = svgIconEntry{path: p, vbW: vbW, vbH: vbH}
	compiledSVGIcons.Store(&next)
	hasCustomIcons.Store(true)
	svgIconMu.Unlock()
}

// RegisterSVGIconBytes parses an SVG document (stdlib encoding/xml) into a compiled Path2D icon.
// Supports viewBox and <path>, <line>, <rect>, <circle>, <polyline>, and <polygon> primitives.
func RegisterSVGIconBytes(name string, svg []byte) error {
	if name == "" {
		return fmt.Errorf("render: icon name is empty")
	}
	if len(svg) == 0 {
		return fmt.Errorf("render: empty SVG data for %q", name)
	}
	vbW, vbH := float32(24), float32(24)
	combined := &Path2D{}

	dec := xml.NewDecoder(bytes.NewReader(svg))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("render: parse SVG %q: %w", name, err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attr := func(k string) string {
			for _, a := range se.Attr {
				if a.Name.Local == k {
					return a.Value
				}
			}
			return ""
		}
		attrF := func(k string) float32 {
			v, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(attr(k), "px")), 32)
			return float32(v)
		}

		switch se.Name.Local {
		case "svg":
			if vb := attr("viewBox"); vb != "" {
				fields := strings.Fields(strings.ReplaceAll(vb, ",", " "))
				if len(fields) == 4 {
					if w, err := strconv.ParseFloat(fields[2], 32); err == nil && w > 0 {
						vbW = float32(w)
					}
					if h, err := strconv.ParseFloat(fields[3], 32); err == nil && h > 0 {
						vbH = float32(h)
					}
				}
			} else {
				if w := attrF("width"); w > 0 {
					vbW = w
				}
				if h := attrF("height"); h > 0 {
					vbH = h
				}
			}
		case "path":
			if d := attr("d"); d != "" {
				sub := ParseSVGPath(d)
				combined.segs = append(combined.segs, sub.segs...)
			}
		case "line":
			combined.MoveTo(attrF("x1"), attrF("y1"))
			combined.LineTo(attrF("x2"), attrF("y2"))
		case "rect":
			x, y, w, h := attrF("x"), attrF("y"), attrF("width"), attrF("height")
			if w > 0 && h > 0 {
				combined.MoveTo(x, y)
				combined.LineTo(x+w, y)
				combined.LineTo(x+w, y+h)
				combined.LineTo(x, y+h)
				combined.Close()
			}
		case "circle":
			cx, cy, r := attrF("cx"), attrF("cy"), attrF("r")
			if r > 0 {
				combined.hasCur = false
				combined.Arc(cx, cy, r, 0, float32(2*math.Pi))
				combined.Close()
			}
		case "polyline", "polygon":
			pts := parseSVGPoints(attr("points"))
			if len(pts) >= 2 {
				combined.MoveTo(pts[0].X, pts[0].Y)
				for i := 1; i < len(pts); i++ {
					combined.LineTo(pts[i].X, pts[i].Y)
				}
				if se.Name.Local == "polygon" {
					combined.Close()
				}
			}
		}
	}

	if len(combined.segs) == 0 {
		return fmt.Errorf("render: SVG %q contains no drawable geometry", name)
	}
	svgIconMu.Lock()
	next := maps.Clone(initSVGIconsLocked())
	next[name] = svgIconEntry{path: combined, vbW: vbW, vbH: vbH}
	compiledSVGIcons.Store(&next)
	hasCustomIcons.Store(true)
	svgIconMu.Unlock()
	return nil
}

func parseSVGPoints(s string) []core.Point {
	fields := strings.Fields(strings.ReplaceAll(s, ",", " "))
	out := make([]core.Point, 0, len(fields)/2)
	for i := 0; i+1 < len(fields); i += 2 {
		x, err1 := strconv.ParseFloat(fields[i], 32)
		y, err2 := strconv.ParseFloat(fields[i+1], 32)
		if err1 == nil && err2 == nil {
			out = append(out, core.Point{X: float32(x), Y: float32(y)})
		}
	}
	return out
}

// LoadSVGIconFile reads an SVG file from disk and registers it under name.
func LoadSVGIconFile(name, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return RegisterSVGIconBytes(name, data)
}

// LoadSVGIconsFS registers all .svg files inside dir of fsys (ideal for //go:embed).
// Each icon is registered by its filename without the .svg extension.
func LoadSVGIconsFS(fsys fs.FS, dir string) (int, error) {
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return 0, err
	}
	loaded := 0
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".svg") {
			continue
		}
		p := e.Name()
		if dir != "." {
			p = dir + "/" + e.Name()
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return loaded, err
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if err := RegisterSVGIconBytes(name, data); err != nil {
			return loaded, err
		}
		loaded++
	}
	return loaded, nil
}

// DecodeImageBytes decodes PNG or JPEG bytes into tightly packed RGBA pixels (0 external deps).
func DecodeImageBytes(data []byte) (w, h int, rgba []byte, err error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, nil, err
	}
	b := img.Bounds()
	w, h = b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return 0, 0, nil, fmt.Errorf("render: invalid image dimensions %dx%d", w, h)
	}
	if nrgba, ok := img.(*image.RGBA); ok && nrgba.Stride == w*4 && b.Min.X == 0 && b.Min.Y == 0 {
		return w, h, nrgba.Pix, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return w, h, dst.Pix, nil
}

// Texture identifies an uploaded RGBA image texture in the shared CPU+GPU texture cache.
type Texture struct {
	ID     uint32
	Width  int
	Height int
}

// LoadImageBytes decodes PNG/JPEG bytes and uploads them into the shared texture cache.
func LoadImageBytes(data []byte) (Texture, error) {
	w, h, rgba, err := DecodeImageBytes(data)
	if err != nil {
		return Texture{}, err
	}
	tid := TextureCreate(w, h, rgba)
	if tid == 0 {
		return Texture{}, fmt.Errorf("render: failed to upload texture (%dx%d)", w, h)
	}
	return Texture{ID: tid, Width: w, Height: h}, nil
}

// LoadImageFile reads a PNG/JPEG file from disk and uploads it into the shared texture cache.
func LoadImageFile(path string) (Texture, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Texture{}, err
	}
	return LoadImageBytes(data)
}
