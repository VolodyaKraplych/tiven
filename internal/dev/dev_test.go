//go:build !android

package dev

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanFilesAndDiff(t *testing.T) {
	dir := t.TempDir()
	goFile := filepath.Join(dir, "main.go")
	ftlFile := filepath.Join(dir, "en.ftl")
	txtFile := filepath.Join(dir, "notes.txt")
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ignored := filepath.Join(gitDir, "config.go")

	if err := os.WriteFile(goFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ftlFile, []byte("k = v\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtFile, []byte("ignore\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ignored, []byte("ignore\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	snap1, err := ScanFiles(dir)
	if err != nil {
		t.Fatalf("ScanFiles 1: %v", err)
	}
	if len(snap1) != 2 {
		t.Fatalf("expected 2 watched files (.go, .ftl), got %d: %+v", len(snap1), snap1)
	}
	if changed, _ := DiffFiles(snap1, snap1); changed {
		t.Fatal("identical snapshots reported as changed")
	}

	// Update file mtime and content.
	time.Sleep(15 * time.Millisecond)
	if err := os.WriteFile(goFile, []byte("package main\n// edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap2, err := ScanFiles(dir)
	if err != nil {
		t.Fatalf("ScanFiles 2: %v", err)
	}
	changed, first := DiffFiles(snap1, snap2)
	if !changed || first != goFile {
		t.Fatalf("expected change on %s, got changed=%v first=%q", goFile, changed, first)
	}
}
