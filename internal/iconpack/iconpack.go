package iconpack

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
)

// Options configures cross-platform icon pack generation from a single PNG/JPEG source.
type Options struct {
	InputPath string
	OutDir    string
	Name      string // binary / display name (default "tiven")
	AppID     string // desktop / Android app id (default "dev.tiven.app")
	Exec      string // Linux .desktop Exec= value (default Name)
}

// ResizeRGBA resizes src into a w x h NRGBA/RGBA image using bilinear filtering.
func ResizeRGBA(src *image.RGBA, dstW, dstH int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	if sw <= 0 || sh <= 0 || dstW <= 0 || dstH <= 0 {
		return dst
	}
	if sw == dstW && sh == dstH {
		copy(dst.Pix, src.Pix)
		return dst
	}
	sxScale := float64(sw) / float64(dstW)
	syScale := float64(sh) / float64(dstH)
	for y := range dstH {
		sy := (float64(y)+0.5)*syScale - 0.5
		if sy < 0 {
			sy = 0
		}
		if sy > float64(sh-1) {
			sy = float64(sh - 1)
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		fy := sy - float64(y0)
		for x := range dstW {
			sx := (float64(x)+0.5)*sxScale - 0.5
			if sx < 0 {
				sx = 0
			}
			if sx > float64(sw-1) {
				sx = float64(sw - 1)
			}
			x0 := int(sx)
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			fx := sx - float64(x0)

			i00 := y0*src.Stride + x0*4
			i10 := y0*src.Stride + x1*4
			i01 := y1*src.Stride + x0*4
			i11 := y1*src.Stride + x1*4
			di := y*dst.Stride + x*4

			for c := range 4 {
				top := float64(src.Pix[i00+c])*(1-fx) + float64(src.Pix[i10+c])*fx
				bot := float64(src.Pix[i01+c])*(1-fx) + float64(src.Pix[i11+c])*fx
				v := top*(1-fy) + bot*fy + 0.5
				if v < 0 {
					v = 0
				} else if v > 255 {
					v = 255
				}
				dst.Pix[di+c] = uint8(v)
			}
		}
	}
	return dst
}

// EncodeICO builds a multi-size PNG-in-ICO file (0 external dependencies).
func EncodeICO(src *image.RGBA, sizes []int) ([]byte, error) {
	if len(sizes) == 0 {
		sizes = []int{16, 32, 48, 256}
	}
	pngs := make([][]byte, len(sizes))
	for i, sz := range sizes {
		if sz <= 0 || sz > 256 {
			return nil, fmt.Errorf("iconpack: invalid ICO size %d (must be 1..256)", sz)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, ResizeRGBA(src, sz, sz)); err != nil {
			return nil, err
		}
		pngs[i] = buf.Bytes()
	}

	var out bytes.Buffer
	// ICONDIR header: reserved(0), type(1=icon), count
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(sizes)))

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		dimByte := uint8(sz)
		if sz == 256 {
			dimByte = 0
		}
		out.WriteByte(dimByte)
		out.WriteByte(dimByte)
		out.WriteByte(0)                                        // palette colors
		out.WriteByte(0)                                        // reserved
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))  // color planes
		_ = binary.Write(&out, binary.LittleEndian, uint16(32)) // bits per pixel
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(pngs[i])))
		_ = binary.Write(&out, binary.LittleEndian, offset)
		offset += uint32(len(pngs[i]))
	}
	for _, p := range pngs {
		out.Write(p)
	}
	return out.Bytes(), nil
}

// Generate writes Windows (.ico/.rc), Linux (hicolor PNGs + .desktop), and Android (mipmap PNGs/XML).
func Generate(opts Options) ([]string, error) {
	if opts.InputPath == "" || opts.OutDir == "" {
		return nil, fmt.Errorf("iconpack: InputPath and OutDir are required")
	}
	if opts.Name == "" {
		opts.Name = "tiven"
	}
	if opts.AppID == "" {
		opts.AppID = "dev.tiven.app"
	}
	if opts.Exec == "" {
		opts.Exec = opts.Name
	}

	raw, err := os.ReadFile(opts.InputPath)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("iconpack: decode %s: %w", opts.InputPath, err)
	}
	b := img.Bounds()
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)

	var written []string
	writeFile := func(rel string, data []byte) error {
		full := filepath.Join(opts.OutDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			return err
		}
		written = append(written, full)
		return nil
	}
	writePNG := func(rel string, sz int) error {
		var buf bytes.Buffer
		if err := png.Encode(&buf, ResizeRGBA(src, sz, sz)); err != nil {
			return err
		}
		return writeFile(rel, buf.Bytes())
	}

	// Windows .ico + .rc + .syso instructions
	ico, err := EncodeICO(src, []int{16, 32, 48, 256})
	if err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join("windows", opts.Name+".ico"), ico); err != nil {
		return nil, err
	}
	rc := fmt.Sprintf("IDI_ICON1 ICON \"%s.ico\"\n", opts.Name)
	if err := writeFile(filepath.Join("windows", opts.Name+".rc"), []byte(rc)); err != nil {
		return nil, err
	}
	readme := fmt.Sprintf("To embed the icon into a Windows .exe:\n\n"+
		"  windres -i windows/%s.rc -O coff -o resource_windows_amd64.syso\n"+
		"  go build -o %s.exe .\n", opts.Name, opts.Name)
	if err := writeFile(filepath.Join("windows", "README.txt"), []byte(readme)); err != nil {
		return nil, err
	}

	// Linux hicolor PNGs + .desktop
	for _, sz := range []int{32, 64, 128, 256} {
		rel := filepath.Join("linux", "hicolor", fmt.Sprintf("%dx%d", sz, sz), "apps", opts.AppID+".png")
		if err := writePNG(rel, sz); err != nil {
			return nil, err
		}
	}
	desktop := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nExec=%s\nIcon=%s\nTerminal=false\nCategories=Utility;\n",
		opts.Name, opts.Exec, opts.AppID)
	if err := writeFile(filepath.Join("linux", opts.AppID+".desktop"), []byte(desktop)); err != nil {
		return nil, err
	}

	// Android mipmap PNGs + adaptive fallback XML
	androidSizes := []struct {
		dir string
		sz  int
	}{
		{"mipmap-mdpi", 48},
		{"mipmap-hdpi", 72},
		{"mipmap-xhdpi", 96},
		{"mipmap-xxhdpi", 144},
		{"mipmap-xxxhdpi", 192},
	}
	for _, entry := range androidSizes {
		rel := filepath.Join("android", entry.dir, "ic_launcher.png")
		if err := writePNG(rel, entry.sz); err != nil {
			return nil, err
		}
	}
	adaptiveXML := "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n" +
		"<adaptive-icon xmlns:android=\"http://schemas.android.com/apk/res/android\">\n" +
		"    <background android:drawable=\"@color/ic_launcher_background\" />\n" +
		"    <foreground android:drawable=\"@mipmap/ic_launcher\" />\n" +
		"</adaptive-icon>\n"
	if err := writeFile(filepath.Join("android", "mipmap-anydpi-v26", "ic_launcher.xml"), []byte(adaptiveXML)); err != nil {
		return nil, err
	}

	return written, nil
}
