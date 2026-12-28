//go:build !android

package main

import (
	"flag"
	"log"

	"github.com/VolodyaKraplych/tiven/pkg/ui"
)

func main() {
	backendFlag := flag.String("backend", "auto", "Backend: auto, wayland-vk, wayland-egl, wayland-shm, x11-shm, headless")
	flag.Parse()

	wiz := NewWizardDemo()
	err := ui.Run(ui.Config{
		Title:   "tiven: Wizard Example",
		Backend: *backendFlag,
		Width:   980,
		Height:  640,
		VSync:   true,
	}, func(c *ui.Context) {
		wiz.Render(c, c.ContentRect(12))
	})
	if err != nil {
		log.Fatal(err)
	}
}
