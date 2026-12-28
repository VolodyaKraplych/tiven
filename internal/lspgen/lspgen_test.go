package lspgen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateCompileCommands(t *testing.T) {
	// Locate repo root (two levels up from pkg/lspgen).
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	// Copy nothing: generate targeting repo root isn't desired in temp test,
	// so create a minimal fixture matching repo layout.
	mustWrite := func(rel string) {
		full := filepath.Join(outDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("int x;\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("pkg/render/cgo_renderer_cpu.c")
	mustWrite("pkg/render/cgo_wayland_linux.c")
	mustWrite("pkg/render/csrc/cpu/renderer_cpu.c")
	mustWrite("pkg/render/csrc/wayland/wl_window.c")
	mustWrite("examples/embed_c/main.c")

	res, err := Generate(Options{RootDir: outDir, GOOS: "linux"})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if res.Entries < 5 {
		t.Fatalf("expected >=5 entries, got %d", res.Entries)
	}
	raw, err := os.ReadFile(res.CompileCommandsPath)
	if err != nil {
		t.Fatal(err)
	}
	var cmds []CompileCommand
	if err := json.Unmarshal(raw, &cmds); err != nil {
		t.Fatalf("invalid compile_commands.json: %v", err)
	}
	for _, c := range cmds {
		if _, err := os.Stat(c.File); err != nil {
			t.Fatalf("compile_commands entry references missing file %s: %v", c.File, err)
		}
		if len(c.Arguments) < 3 {
			t.Fatalf("entry for %s has too few arguments: %v", c.File, c.Arguments)
		}
	}
	if _, err := os.Stat(res.ClangdPath); err != nil {
		t.Fatalf("expected .clangd file: %v", err)
	}
	_ = root
}
