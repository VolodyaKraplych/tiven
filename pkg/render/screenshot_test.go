//go:build cgo

package render

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func TestSaveBuilderPNGAsync(t *testing.T) {
	FontInit()
	defer FontShutdown()

	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	th := core.DefaultDarkTheme()
	u.Rect(0, 0, 160, 90, th.BgTop, th.BgBot, 0, 0, 0)
	u.Rect(12, 12, 80, 32, th.AccentFill, th.AccentFill, 0, 6, 0)
	u.Text(20, 20, core.FontBold, 12, th.AccentText, "async")

	outPath := filepath.Join(t.TempDir(), "async_shot.png")
	done := make(chan error, 1)
	u.SavePNGAsync(outPath, 160, 90, func(err error) {
		done <- err
	})

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("SaveBuilderPNGAsync error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SaveBuilderPNGAsync timed out")
	}

	raw, err := os.ReadFile(outPath)
	if err != nil || len(raw) < 16 || string(raw[:4]) != "\x89PNG" {
		t.Fatalf("invalid async PNG output: err=%v len=%d", err, len(raw))
	}
}
