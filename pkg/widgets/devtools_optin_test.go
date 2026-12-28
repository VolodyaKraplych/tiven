package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
)

func TestDevToolsOptInAndFallbackLabels(t *testing.T) {
	d := NewDevToolsOverlay()
	d.Enabled = false
	consumed := d.Update(1280, 720, &core.InputSnapshot{KeyPressed: core.KeyF12})
	if consumed || d.Open {
		t.Fatalf("disabled DevTools must ignore F12 (consumed=%v open=%v)", consumed, d.Open)
	}
	if pr := d.PanelRect(1280, 720); pr != (core.Rect{}) {
		t.Fatalf("disabled DevTools PanelRect must be empty, got %+v", pr)
	}

	d.Enabled = true
	consumed = d.Update(1280, 720, &core.InputSnapshot{KeyPressed: core.KeyF12})
	if !consumed || !d.Open {
		t.Fatalf("enabled DevTools must open on F12 (consumed=%v open=%v)", consumed, d.Open)
	}

	empty := i18n.New("en")
	for _, tc := range []struct {
		key, fallback string
	}{
		{"devtools.title", "DevTools"},
		{"devtools.record", "Rec"},
		{"devtools.pause", "Pause"},
		{"devtools.live", "Live"},
		{"devtools.export_trace", "Trace"},
		{"devtools.cmds_header", "Cmds"},
		{"devtools.exported", "Saved"},
		{"devtools.dirty_heatmap", "Heatmap"},
		{"devtools.flex_inspector", "Flex"},
	} {
		if got := dtLabel(empty, tc.key, tc.fallback); got != tc.fallback {
			t.Errorf("dtLabel(%q) = %q, want %q", tc.key, got, tc.fallback)
		}
	}
}
