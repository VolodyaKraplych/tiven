package ui

import (
	"io/fs"

	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// RegisterSVGIcon compiles a 24x24 SVG path `d` string under name.
func RegisterSVGIcon(name, pathData string) {
	render.RegisterSVGIcon(name, pathData)
}

// RegisterSVGIconBytes parses an SVG document into a compiled Path2D icon.
func RegisterSVGIconBytes(name string, svg []byte) error {
	return render.RegisterSVGIconBytes(name, svg)
}

// LoadSVGIconFile reads an SVG file from disk and registers it under name.
func LoadSVGIconFile(name, path string) error {
	return render.LoadSVGIconFile(name, path)
}

// LoadSVGIconsFS registers all .svg files inside dir of fsys (works with //go:embed).
func LoadSVGIconsFS(fsys fs.FS, dir string) (int, error) {
	return render.LoadSVGIconsFS(fsys, dir)
}

// LoadImageBytes decodes PNG/JPEG bytes and uploads them to the shared texture cache.
func LoadImageBytes(data []byte) (Texture, error) {
	return render.LoadImageBytes(data)
}

// LoadImageFile reads a PNG/JPEG file from disk and uploads it to the shared texture cache.
func LoadImageFile(path string) (Texture, error) {
	return render.LoadImageFile(path)
}
