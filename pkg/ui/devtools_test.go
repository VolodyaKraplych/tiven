package ui

import "testing"

func TestDevToolsEnabledConfigAndEnv(t *testing.T) {
	t.Setenv("TIVEN_DEVTOOLS", "")
	if devToolsEnabled(Config{}) {
		t.Fatal("expected DevTools disabled by default")
	}
	if !devToolsEnabled(Config{EnableDevTools: true}) {
		t.Fatal("expected DevTools enabled when Config.EnableDevTools=true")
	}
	t.Setenv("TIVEN_DEVTOOLS", "1")
	if !devToolsEnabled(Config{}) {
		t.Fatal("expected DevTools enabled when TIVEN_DEVTOOLS=1")
	}
}
