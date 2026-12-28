package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestLiveChartNonNegativeYAxis(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	th := core.DefaultDarkTheme()
	lc := NewLiveChart(32)
	for i := 0; i < len(lc.Series[0].Values); i++ {
		lc.Series[0].Values[i] = 0.25 + float32(i%3)*0.1
	}
	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	lc.Draw(u, &th, core.Rect{X: 0, Y: 0, W: 420, H: 200})

	text := string(u.TextBuf())
	for _, cmd := range u.Cmds() {
		if cmd.Kind != render.CmdText {
			continue
		}
		off := int(cmd.Color2)
		n := int(cmd.BorderColor)
		if off >= 0 && off+n <= len(text) {
			s := text[off : off+n]
			if len(s) > 0 && s[0] == '-' {
				t.Fatalf("expected non-negative Y-axis label on LiveChart, got %q", s)
			}
		}
	}
}
