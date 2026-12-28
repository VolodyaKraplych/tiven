//go:build !android

package main

import (
	"flag"
	"fmt"
	"log"
	"runtime"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/remote"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:7777", "Host mirror TCP address")
	backendFlag := flag.String("backend", "auto", "Backend: auto, wayland-vk, wayland-egl, wayland-shm, x11-shm, headless")
	width := flag.Int("width", 1040, "Initial window width")
	height := flag.Int("height", 650, "Initial window height")
	flag.Parse()

	render.FontInit()
	defer render.FontShutdown()

	cli := remote.DialAutoReconnect(*addr, 250*time.Millisecond)
	defer cli.Close()

	b, err := render.Open(render.OpenOptions{
		Backend:   *backendFlag,
		Width:     *width,
		Height:    *height,
		Title:     fmt.Sprintf("tiven mirror (%s)", *addr),
		Threads:   min(runtime.NumCPU(), 8),
		VSync:     true,
		Resizable: true,
		Decor:     core.DecorAuto,
	})
	if err != nil {
		log.Fatalf("mirror_client: %v", err)
	}
	defer b.Close()

	builder := render.NewUIBuilder(1.0)
	var in core.InputSnapshot
	hasFrame := false

	for !cli.Closed() {
		b.Poll(&in)
		if in.ShouldClose {
			break
		}

		_ = cli.SendSnapshot(&in)

		if _, ok := cli.TakeLatest(builder); ok {
			hasFrame = true
			b.Render(builder)
		} else if !hasFrame || !cli.Connected() {
			th := core.ResolveTheme(nil)
			msg := "Waiting for frame from host..."
			if hasFrame && !cli.Connected() {
				msg = "Reconnecting to host..."
			}
			builder.Reset(in.EffectiveScale())
			builder.FillRect(core.Rect{W: float32(in.Width), H: float32(in.Height)}, th.BgTop)
			builder.Text(24, 24, core.FontMono, 13, th.TextSecondary, msg)
			b.Render(builder)
		}
		b.WaitEvents(4)
	}
}
