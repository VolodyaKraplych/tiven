//go:build !android

package main

import (
	"log"

	"github.com/VolodyaKraplych/tiven/pkg/ui"
)

func main() {
	cpuSlider := &ui.Slider{Label: "Target CPU Load", Min: 10, Max: 100, Value: 42, Unit: "%", Decimals: 0}
	gpuSlider := &ui.Slider{Label: "GPU Load", Min: 10, Max: 100, Value: 68, Unit: "%", Decimals: 0}
	showDev := false

	err := ui.Run(ui.Config{
		Title:  "tiven: Telemetry Dashboard",
		Width:  860,
		Height: 520,
		VSync:  true,
	}, func(c *ui.Context) {
		area := c.ContentRect(20)
		hdrR, bodyR := area.CutTop(44, 12)
		c.BoldText(hdrR.X, hdrR.Y+8, 20, c.Theme.TextPrimary, "Telemetry Dashboard")

		themeBtnR, hdrRight := hdrR.CutRight(140, 12)
		logBtnR, _ := hdrRight.CutRight(144, 0)
		themeBtnR = themeBtnR.InsetXY(0, 5)
		logBtnR = logBtnR.InsetXY(0, 5)

		if c.Button(logBtnR, "Logs Window") {
			c.OpenWindow("telemetry_popout", "Live Telemetry Pop-out", 440, 260, func(w *ui.Context) {
				wb := w.Card(w.ContentRect(16), "Synchronized Telemetry")
				lbl1, wr := wb.CutTop(20, 4)
				w.Text(lbl1.X, lbl1.Y, 13, w.Theme.TextSecondary, "CPU Pipeline Load")
				bar1, wr := wr.CutTop(12, 14)
				w.ProgressBar(bar1, cpuSlider.Value/100.0, w.Accent)
				lbl2, wr := wr.CutTop(20, 4)
				w.Text(lbl2.X, lbl2.Y, 13, w.Theme.TextSecondary, "GPU Load")
				bar2, wr := wr.CutTop(12, 18)
				w.ProgressBar(bar2, gpuSlider.Value/100.0, w.Theme.Success)
				closeR, _ := wr.CutTop(34, 0)
				closeR, _ = closeR.CutLeft(120, 0)
				if w.Button(closeR, "Close") {
					w.Close()
				}
			})
		}
		if c.Button(themeBtnR, "Light / Dark") {
			c.ToggleTheme()
		}

		leftPane, rightPane := bodyR.SplitX(0.5, 16)

		left := c.Card(leftPane, "Parameters")
		cpuR, lRest := left.CutTop(48, 16)
		cpuSlider.Update(cpuR, c.Input)
		cpuSlider.Draw(c.Builder, c.Theme, cpuR, c.Accent)

		gpuR, lRest := lRest.CutTop(48, 24)
		gpuSlider.Update(gpuR, c.Input)
		gpuSlider.Draw(c.Builder, c.Theme, gpuR, c.Theme.Success)

		devR, _ := lRest.CutTop(32, 0)
		if c.Toggle(devR, "Show F12 DevTools", &showDev) {
			c.DevTools.Open = showDev
		}

		right := c.Card(rightPane, "Live Renderer Telemetry")
		rLbl1, rRest := right.CutTop(20, 4)
		c.Text(rLbl1.X, rLbl1.Y, 13, c.Theme.TextSecondary, "CPU Pipeline")
		rBar1, rRest := rRest.CutTop(14, 20)
		c.ProgressBar(rBar1, cpuSlider.Value/100.0, c.Accent)

		rLbl2, rRest := rRest.CutTop(20, 4)
		c.Text(rLbl2.X, rLbl2.Y, 13, c.Theme.TextSecondary, "GPU Pipeline")
		rBar2, rRest := rRest.CutTop(14, 32)
		c.ProgressBar(rBar2, gpuSlider.Value/100.0, c.Theme.Success)

		s1R, rRest := rRest.CutTop(24, 0)
		stat1 := c.SB.Reset().Str("Backend: ").Str(c.BackendName).StringUnsafe()
		c.MonoText(s1R.X, s1R.Y, 12, c.Theme.TextPrimary, stat1)
		s2R, rRest := rRest.CutTop(24, 0)
		stat2 := c.SB.Reset().Str("Render: ").Float32(float32(c.LastStats.RenderMs), 2).
			Str(" ms  |  Present: ").Float32(float32(c.LastStats.PresentMs), 2).Str(" ms").StringUnsafe()
		c.MonoText(s2R.X, s2R.Y, 12, c.Theme.Success, stat2)
		s3R, _ := rRest.CutTop(24, 0)
		stat3 := c.SB.Reset().Str("Dirty Tiles: ").Int(c.LastStats.DirtyTiles).Byte('/').Int(c.LastStats.TotalTiles).
			Str("  |  Windows: ").Int(1 + c.WindowCount()).StringUnsafe()
		c.MonoText(s3R.X, s3R.Y, 12, c.Theme.TextMuted, stat3)
	})
	if err != nil {
		log.Fatal(err)
	}
}
