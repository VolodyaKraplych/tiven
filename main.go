//go:build !android

package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/VolodyaKraplych/tiven/internal/dev"
	"github.com/VolodyaKraplych/tiven/internal/iconpack"
	"github.com/VolodyaKraplych/tiven/internal/lspgen"
	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/ui"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

func runIconPackCLI(args []string) {
	fs := flag.NewFlagSet("icon-pack", flag.ExitOnError)
	inPath := fs.String("in", "", "Input PNG or JPEG icon file")
	outDir := fs.String("out", "./assets", "Output directory")
	name := fs.String("name", "tiven", "Application/binary name")
	appID := fs.String("app-id", "dev.tiven.app", "Reverse-DNS app ID for Linux/Android")
	execCmd := fs.String("exec", "", "Linux .desktop Exec= command (defaults to --name)")
	_ = fs.Parse(args)
	if *inPath == "" {
		log.Fatal("icon-pack: --in <icon.png> is required")
	}
	files, err := iconpack.Generate(iconpack.Options{
		InputPath: *inPath,
		OutDir:    *outDir,
		Name:      *name,
		AppID:     *appID,
		Exec:      *execCmd,
	})
	if err != nil {
		log.Fatalf("icon-pack failed: %v", err)
	}
	fmt.Printf("Generated %d icon assets in %s:\n", len(files), *outDir)
	for _, f := range files {
		fmt.Printf("  %s\n", f)
	}
}

func runLSPGenCLI(args []string) {
	fs := flag.NewFlagSet("lsp-gen", flag.ExitOnError)
	rootDir := fs.String("root", ".", "Project root directory")
	_ = fs.Parse(args)
	res, err := lspgen.Generate(lspgen.Options{RootDir: *rootDir})
	if err != nil {
		log.Fatalf("lsp-gen failed: %v", err)
	}
	fmt.Printf("Generated %s (%d entries)\n", res.CompileCommandsPath, res.Entries)
	fmt.Printf("Generated %s\n", res.ClangdPath)
	fmt.Println(lspgen.GoplsHint())
}

func runDevCLI(args []string) {
	fs := flag.NewFlagSet("dev", flag.ExitOnError)
	mirrorAddr := fs.String("mirror", "", "Optional mirror TCP address passed to child (e.g. :7777)")
	backend := fs.String("backend", "", "Optional backend passed to child")
	watchDir := fs.String("watch", ".", "Directory to watch for .go/.ftl/.json/.yaml/.toml changes")
	debounceMs := fs.Int("debounce", 150, "Debounce interval in milliseconds")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		log.Fatal("dev: usage: tiven dev <pkg> [--mirror :7777] [--backend ...] [--watch .]")
	}
	err := dev.Run(dev.Options{
		TargetPkg:  fs.Arg(0),
		WatchDir:   *watchDir,
		MirrorAddr: *mirrorAddr,
		Backend:    *backend,
		ExtraArgs:  fs.Args()[1:],
		Debounce:   time.Duration(*debounceMs) * time.Millisecond,
		Out:        os.Stdout,
	})
	if err != nil {
		log.Fatalf("dev failed: %v", err)
	}
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "icon-pack":
			runIconPackCLI(os.Args[2:])
			return
		case "lsp-gen":
			runLSPGenCLI(os.Args[2:])
			return
		case "dev":
			runDevCLI(os.Args[2:])
			return
		}
	}
	backendFlag := flag.String("backend", "auto", "Backend: auto, wayland-vk, wayland-egl, wayland-shm, x11-shm, drm, headless")
	width := flag.Int("width", 1040, "Window width (logical DIP)")
	height := flag.Int("height", 660, "Window height (logical DIP)")
	threads := flag.Int("threads", 4, "CPU renderer worker threads")
	vsync := flag.Bool("vsync", true, "Enable VSync")
	themeFlag := flag.String("theme", "auto", "Theme: auto, dark, light")
	mirrorFlag := flag.String("mirror", "", "Optional TCP listen address for live mirror streaming (e.g. :7777)")
	flag.Parse()

	isLight, _ := core.DetectOSTheme(*themeFlag)
	clicks := 0
	slider := &widgets.Slider{Label: "Target FPS Hint", Min: 30, Max: 240, Value: 60, Unit: "Hz"}
	docs := ui.NewRichText("# tiven CLI\n\nImmediate-mode Go + C UI library.\n\n- Studio example: `go run ./examples/studio`\n- Wizard example: `go run ./examples/wizard`\n- Pure-C embed: `examples/embed_c/main.c`")

	err := ui.Run(ui.Config{
		Title:      "tiven",
		Backend:    *backendFlag,
		Width:      *width,
		Height:     *height,
		Threads:    *threads,
		VSync:      *vsync,
		Light:      isLight,
		MirrorAddr: *mirrorFlag,
	}, func(c *ui.Context) {
		area := c.ContentRect(20)
		card := c.Card(area, "tiven: Native Cross-Platform UI Engine")
		c.RichText("cli_docs", core.Rect{X: card.X, Y: card.Y, W: card.W, H: 180}, docs)

		slR := core.Rect{X: card.X, Y: card.Y + 190, W: 320, H: 48}
		slider.Update(slR, c.Input)
		slider.Draw(c.Builder, c.Theme, slR, c.Accent)

		btnY := card.Y + 256
		if c.PrimaryButton(ui.Rect{X: card.X, Y: btnY, W: 140, H: 38}, "+1 Click") {
			clicks++
		}
		if c.Button(ui.Rect{X: card.X + 152, Y: btnY, W: 150, H: 38}, "Toggle Theme") {
			c.ToggleTheme()
		}
		stat := c.SB.Reset().Str("Backend: ").Str(c.BackendName).
			Str("  |  Work: ").Float32(float32(c.LastStats.RenderMs), 2).
			Str(" ms  |  Clicks: ").Int(clicks).StringUnsafe()
		c.MonoText(card.X, card.Y+card.H-24, 12, c.Theme.TextMuted, stat)
	})
	if err != nil {
		log.Fatal(err)
	}
}
