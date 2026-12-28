//go:build !android

package main

import (
	"log"

	"github.com/VolodyaKraplych/tiven/pkg/ui"
)

func main() {
	clicks := 0
	err := ui.Run(ui.Config{
		Title:  "tiven: Hello World",
		Width:  680,
		Height: 420,
		VSync:  true,
	}, func(c *ui.Context) {
		body := c.Card(c.ContentRect(24), "tiven")

		descR, rest := body.CutTop(28, 8)
		c.Text(descR.X, descR.Y, 14, c.Theme.TextSecondary, "Immediate-mode UI example. Press Tab to move focus.")

		countR, rest := rest.CutTop(36, 12)
		lbl := c.SB.Reset().Str("Click count: ").Int(clicks).StringUnsafe()
		c.BoldText(countR.X, countR.Y, 22, c.Accent, lbl)

		btnRow, rest := rest.CutTop(40, 12)
		incR, btnRow := btnRow.CutLeft(136, 12)
		resetR, btnRow := btnRow.CutLeft(116, 12)
		themeR, btnRow := btnRow.CutLeft(148, 12)
		winR, _ := btnRow.CutLeft(144, 0)

		if c.PrimaryButton(incR, "+1 Click") {
			clicks++
		}
		if c.Button(resetR, "Reset") {
			clicks = 0
		}
		if c.Button(themeR, "Light / Dark") {
			c.ToggleTheme()
		}
		if c.Button(winR, "New Window") {
			c.OpenWindow("about", "Child Window - tiven", 460, 260, func(w *ui.Context) {
				wb := w.Card(w.ContentRect(18), "Independent OS Window")
				txtR, wRest := wb.CutTop(24, 8)
				w.Text(txtR.X, txtR.Y, 13, w.Theme.TextSecondary, "Shares state with the main window without blocking its loop.")
				clR, wRest := wRest.CutTop(32, 10)
				cl := w.SB.Reset().Str("Current clicks: ").Int(clicks).StringUnsafe()
				w.BoldText(clR.X, clR.Y, 18, w.Accent, cl)
				wBtns, _ := wRest.CutTop(36, 0)
				addR, wBtns := wBtns.CutLeft(148, 12)
				closeR, _ := wBtns.CutLeft(116, 0)
				if w.PrimaryButton(addR, "+5 from Dialog") {
					clicks += 5
				}
				if w.Button(closeR, "Close") {
					w.Close()
				}
			})
		}

		footR, _ := rest.CutBottom(22, 0)
		info := c.SB.Reset().Str("Backend: ").Str(c.BackendName).
			Str("  |  Frame: ").Float32(float32(c.LastStats.RenderMs+c.LastStats.PresentMs), 2).
			Str(" ms  |  Windows: ").Int(1 + c.WindowCount()).StringUnsafe()
		c.MonoText(footR.X, footR.Y, 12, c.Theme.TextMuted, info)
	})
	if err != nil {
		log.Fatal(err)
	}
}
