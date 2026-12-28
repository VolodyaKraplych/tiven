package render

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"strconv"
	"sync"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

var pngExportMu sync.Mutex

// RenderBuilderImage renders the UIBuilder command list through the offscreen headless backend
// and returns an NRGBA image for golden visual regression tests or PNG export.
func RenderBuilderImage(u *UIBuilder, width, height int) (*image.NRGBA, error) {
	if u == nil || width <= 0 || height <= 0 {
		return nil, fmt.Errorf("RenderBuilderImage: invalid dimensions %dx%d", width, height)
	}
	be, err := Open(OpenOptions{
		Backend:       "headless",
		Width:         width,
		Height:        height,
		Title:         "screenshot",
		Threads:       2,
		ScaleOverride: u.Scale,
		Decor:         core.DecorAuto,
	})
	if err != nil {
		return nil, fmt.Errorf("RenderBuilderImage: %w", err)
	}
	defer be.Close()

	be.Render(u)

	tmpFile, err := os.CreateTemp("", "tiven_shot_*.ppm")
	if err != nil {
		return nil, err
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	if err := be.SaveScreenshotPPM(tmpPath); err != nil {
		return nil, fmt.Errorf("RenderBuilderImage: %w", err)
	}

	raw, err := os.ReadFile(tmpPath)
	if err != nil {
		return nil, err
	}
	return decodePPM6(raw)
}

// SaveBuilderPNG renders the current UIBuilder command list into an offscreen buffer
// and encodes a lossless PNG file using Go stdlib image/png (works identically on
// wayland-vk, wayland-egl, wayland-shm, x11-shm, and headless backends).
func SaveBuilderPNG(u *UIBuilder, width, height int, path string) error {
	img, err := RenderBuilderImage(u, width, height)
	if err != nil {
		return err
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	return png.Encode(out, img)
}

// SavePNGAsync copies cmds and text on the caller thread (<50 us) and executes
// headless CPU rasterization, PNG encoding, and disk I/O in a background goroutine so
// 60 FPS VSync UI loops never hitch. onDone is invoked from the worker goroutine if non-nil.
func (u *UIBuilder) SavePNGAsync(path string, width, height int, onDone func(error)) {
	if u == nil {
		if onDone != nil {
			go onDone(fmt.Errorf("SavePNGAsync: nil builder"))
		}
		return
	}
	SaveSnapshotPNGAsync(path, width, height, u.Scale, u.cmds, u.textBuf, onDone)
}

// SaveSnapshotPNGAsync copies cmds and text on the caller thread and writes a PNG asynchronously.
func SaveSnapshotPNGAsync(path string, width, height int, scale float32, cmds []DrawCmd, text []byte, onDone func(error)) {
	cmdsCopy := make([]DrawCmd, len(cmds))
	copy(cmdsCopy, cmds)
	textCopy := make([]byte, len(text))
	copy(textCopy, text)

	go func() {
		pngExportMu.Lock()
		u := NewUIBuilder(scale)
		u.LoadRaw(scale, cmdsCopy, textCopy)
		err := SaveBuilderPNG(u, width, height, path)
		pngExportMu.Unlock()
		if onDone != nil {
			onDone(err)
		}
	}()
}

func decodePPM6(data []byte) (*image.NRGBA, error) {
	if len(data) < 12 || data[0] != 'P' || data[1] != '6' {
		return nil, fmt.Errorf("invalid PPM P6 header")
	}
	pos := 2
	readTok := func() string {
		for pos < len(data) {
			c := data[pos]
			if c == '#' {
				for pos < len(data) && data[pos] != '\n' {
					pos++
				}
			} else if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				pos++
			} else {
				break
			}
		}
		start := pos
		for pos < len(data) {
			c := data[pos]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				break
			}
			pos++
		}
		return string(bytes.TrimSpace(data[start:pos]))
	}

	w, err := strconv.Atoi(readTok())
	if err != nil || w <= 0 {
		return nil, fmt.Errorf("invalid PPM width")
	}
	h, err := strconv.Atoi(readTok())
	if err != nil || h <= 0 {
		return nil, fmt.Errorf("invalid PPM height")
	}
	_ = readTok() // maxval (255)
	if pos < len(data) && (data[pos] == '\n' || data[pos] == ' ' || data[pos] == '\r') {
		pos++
	}
	pixels := data[pos:]
	if len(pixels) < w*h*3 {
		return nil, fmt.Errorf("truncated PPM pixel data")
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	dst := img.Pix
	di := 0
	si := 0
	total := w * h
	for range total {
		dst[di] = pixels[si]
		dst[di+1] = pixels[si+1]
		dst[di+2] = pixels[si+2]
		dst[di+3] = 255
		di += 4
		si += 3
	}
	return img, nil
}
