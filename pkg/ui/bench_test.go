package ui

import (
	"strconv"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

func buildStress500Fixtures() (
	sv *widgets.ScrollView,
	rowLabels []string,
	cbs []*widgets.Checkbox,
	btnLabels []string,
	md *widgets.ModalDialog,
) {
	sv = NewScrollView()
	sv.OffsetY = 960
	sv.TargetY = 960

	const listRows = 360
	rowLabels = make([]string, listRows)
	for i := range listRows {
		rowLabels[i] = "Français · Español · Українська — Рядок #" + strconv.Itoa(i+1)
	}

	const numCB = 90
	cbs = make([]*widgets.Checkbox, numCB)
	for i := range numCB {
		cbs[i] = NewCheckbox("Прапорець · Option "+strconv.Itoa(i+1), i%2 == 0)
	}

	const numBtns = 90
	btnLabels = make([]string, numBtns)
	for i := range numBtns {
		btnLabels[i] = "Дія " + strconv.Itoa(i+1)
	}

	md = NewModalDialog()
	md.Show(ModalOptions{Title: "Підтвердження · Confirmation", Body: "Застосувати зміни для 540 віджетів (Français · Español · Українська)?", ConfirmLabel: "Підтвердити", CancelLabel: "Скасувати", Danger: false, OnConfirm: nil})
	return sv, rowLabels, cbs, btnLabels, md
}

func drawStress500Frame(
	c *Context,
	sv *widgets.ScrollView,
	rowLabels []string,
	cbs []*widgets.Checkbox,
	btnLabels []string,
	md *widgets.ModalDialog,
) {
	c.Builder.Rect(0, 0, c.Width, c.Height, c.Theme.BgTop, c.Theme.BgBot, 0, 0, 0)

	listR := core.Rect{X: 16, Y: 16, W: 440, H: c.Height - 32}
	const rowH = float32(28)
	totalH := float32(len(rowLabels)) * rowH
	c.ScrollArea("stress_scroll", listR, sv, totalH, func(content core.Rect, _ float32) {
		for i, lbl := range rowLabels {
			ry := content.Y + float32(i)*rowH
			if ry+rowH < listR.Y-rowH || ry > listR.Y+listR.H+rowH {
				continue
			}
			bg := c.Theme.RowBg1
			if i%2 == 1 {
				bg = c.Theme.RowBg2
			}
			c.Builder.Rect(content.X, ry, content.W-8, rowH-2, bg, bg, c.Theme.RowBorder, 4, 1)
			c.Builder.Text(content.X+10, ry+6, core.FontSans, 12, c.Theme.TextPrimary, lbl)
		}
	})

	cbBaseX := float32(472)
	for i, cb := range cbs {
		col := i % 3
		row := i / 3
		r := core.Rect{
			X: cbBaseX + float32(col)*132,
			Y: 16 + float32(row)*22,
			W: 128,
			H: 20,
		}
		c.Checkbox(r, cb)
	}

	btnBaseX := float32(876)
	for i, lbl := range btnLabels {
		col := i % 3
		row := i / 3
		r := core.Rect{
			X: btnBaseX + float32(col)*128,
			Y: 16 + float32(row)*22,
			W: 122,
			H: 20,
		}
		if i%5 == 0 {
			c.PrimaryButton(r, lbl)
		} else {
			c.Button(r, lbl)
		}
	}

	c.Modal(md)
	if c.pendingModal != nil {
		c.pendingModal.Draw(c.Builder, c.Theme, c.Width, c.Height, c.Input, c.Accent)
		c.pendingModal = nil
	}
}

func BenchmarkComplexUI500Widgets(b *testing.B) {
	render.FontInit()
	defer render.FontShutdown()

	const (
		winW = 1280
		winH = 720
	)
	backend, err := render.Open(render.OpenOptions{Backend: "headless", Width: winW, Height: winH, Title: "stress-500", Threads: 4, ScaleOverride: 1.0, Decor: core.DecorCSD})
	if err != nil {
		b.Fatalf("headless Open failed: %v", err)
	}
	defer backend.Close()

	sv, rowLabels, cbs, btnLabels, md := buildStress500Fixtures()
	builder := render.NewUIBuilder(1.0)
	focus := &core.FocusManager{}
	in := &core.InputSnapshot{Width: winW, Height: winH, Scale: 1.0}
	ctx := &Context{
		Builder:     builder,
		Input:       in,
		Theme:       core.ResolveTheme(nil),
		Accent:      core.ResolveTheme(nil).AccentFill,
		Focus:       focus,
		Width:       winW,
		Height:      winH,
		Scale:       1.0,
		BackendName: "headless",
		deltaTime:   1.0 / 60.0,
	}

	// Warm up builder capacity, focus table, font glyph cache, and modal open animation.
	for range 30 {
		focus.BeginFrame(in, false)
		builder.Reset(1.0)
		drawStress500Frame(ctx, sv, rowLabels, cbs, btnLabels, md)
		focus.EndFrame()
		backend.Render(builder)
	}

	b.ReportAllocs()
	b.ResetTimer()
	i := 0
	for b.Loop() {
		// Alternate a subtle cursor hover move so real dirty tiles work.
		in.MouseX = 500 + (i%4)*32
		in.MouseY = 120 + (i%3)*22
		focus.BeginFrame(in, false)
		builder.Reset(1.0)
		drawStress500Frame(ctx, sv, rowLabels, cbs, btnLabels, md)
		focus.EndFrame()
		backend.Render(builder)
		i++
	}
	ns := float64(b.Elapsed().Nanoseconds()) / float64(b.N)
	b.ReportMetric(ns/1e6, "ms/frame")
	if ns > 0 {
		b.ReportMetric(1e9/ns, "fps")
	}
}
