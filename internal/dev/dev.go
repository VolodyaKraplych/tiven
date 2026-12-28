//go:build !android

package dev

import (
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Options configures the state-preserving hot-reload runner.
type Options struct {
	TargetPkg  string
	WatchDir   string
	MirrorAddr string
	Backend    string
	ExtraArgs  []string
	Debounce   time.Duration
	PollEvery  time.Duration
	Out        io.Writer
}

// FileStamp records file modification time and byte size for pure-Go change detection.
type FileStamp struct {
	ModUnixNano int64
	Size        int64
}

func watchedExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".go", ".ftl", ".json", ".yaml", ".toml":
		return true
	default:
		return false
	}
}

func ignoredDir(name string) bool {
	switch name {
	case ".git", "vendor", "testdata", "build", "node_modules":
		return true
	default:
		return strings.HasPrefix(name, ".") && name != "."
	}
}

// ScanFiles walks root and returns timestamps for all watched source and localization files.
func ScanFiles(root string) (map[string]FileStamp, error) {
	out := make(map[string]FileStamp)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && ignoredDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !watchedExt(d.Name()) {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		out[path] = FileStamp{
			ModUnixNano: info.ModTime().UnixNano(),
			Size:        info.Size(),
		}
		return nil
	})
	return out, err
}

// DiffFiles reports whether two FileStamp snapshots differ.
func DiffFiles(prev, next map[string]FileStamp) (changed bool, firstPath string) {
	if len(prev) != len(next) {
		for k := range next {
			if _, ok := prev[k]; !ok {
				return true, k
			}
		}
		for k := range prev {
			if _, ok := next[k]; !ok {
				return true, k
			}
		}
	}
	for k, nv := range next {
		if pv, ok := prev[k]; !ok || pv != nv {
			return true, k
		}
	}
	return false, ""
}

func hashTarget(pkg string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(pkg))
	return fmt.Sprintf("%08x", h.Sum32())
}

// StopProcess sends SIGTERM and waits up to grace before falling back to SIGKILL.
func StopProcess(cmd *exec.Cmd, grace time.Duration) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		_, _ = cmd.Process.Wait()
		close(done)
	}()
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(grace):
		_ = cmd.Process.Kill()
		<-done
	}
}

// Run builds TargetPkg into /tmp, runs it with TIVEN_STATE_FILE, watches files,
// and performs clean SIGTERM hot-reloads on change until ctx stops or exit.
func Run(opts Options) error {
	if opts.TargetPkg == "" {
		return fmt.Errorf("dev: target package is required")
	}
	if opts.WatchDir == "" {
		opts.WatchDir = "."
	}
	if opts.Debounce <= 0 {
		opts.Debounce = 150 * time.Millisecond
	}
	if opts.PollEvery <= 0 {
		opts.PollEvery = 150 * time.Millisecond
	}
	if opts.Out == nil {
		opts.Out = os.Stdout
	}

	tag := hashTarget(opts.TargetPkg)
	binPath := filepath.Join(os.TempDir(), "tiven-dev-"+tag)
	statePath := filepath.Join(os.TempDir(), "tiven-state-"+tag+".json")

	build := func() error {
		t0 := time.Now()
		cmd := exec.Command("go", "build", "-o", binPath, opts.TargetPkg)
		cmd.Stdout = opts.Out
		cmd.Stderr = opts.Out
		if err := cmd.Run(); err != nil {
			return err
		}
		fmt.Fprintf(opts.Out, "[tiven dev] built %s in %s\n", opts.TargetPkg, time.Since(t0).Round(time.Millisecond))
		return nil
	}

	startChild := func() (*exec.Cmd, error) {
		var args []string
		if opts.MirrorAddr != "" {
			args = append(args, "--mirror", opts.MirrorAddr)
		}
		if opts.Backend != "" {
			args = append(args, "--backend", opts.Backend)
		}
		args = append(args, opts.ExtraArgs...)

		cmd := exec.Command(binPath, args...)
		cmd.Stdout = opts.Out
		cmd.Stderr = opts.Out
		cmd.Env = append(os.Environ(), "TIVEN_STATE_FILE="+statePath)
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		fmt.Fprintf(opts.Out, "[tiven dev] running pid=%d state=%s\n", cmd.Process.Pid, statePath)
		return cmd, nil
	}

	if err := build(); err != nil {
		return fmt.Errorf("dev: initial build failed: %w", err)
	}
	child, err := startChild()
	if err != nil {
		return err
	}
	defer func() {
		StopProcess(child, 1500*time.Millisecond)
		_ = os.Remove(binPath)
	}()

	prevSnap, err := ScanFiles(opts.WatchDir)
	if err != nil {
		return err
	}

	var pendingChange bool
	var lastChangeAt time.Time
	ticker := time.NewTicker(opts.PollEvery)
	defer ticker.Stop()

	for range ticker.C {
		nextSnap, serr := ScanFiles(opts.WatchDir)
		if serr != nil {
			continue
		}
		if changed, first := DiffFiles(prevSnap, nextSnap); changed {
			prevSnap = nextSnap
			pendingChange = true
			lastChangeAt = time.Now()
			fmt.Fprintf(opts.Out, "[tiven dev] change detected: %s\n", first)
		}
		if pendingChange && time.Since(lastChangeAt) >= opts.Debounce {
			pendingChange = false
			if berr := build(); berr != nil {
				fmt.Fprintf(opts.Out, "[tiven dev] build error (keeping previous process): %v\n", berr)
				continue
			}
			StopProcess(child, 1500*time.Millisecond)
			nc, serr := startChild()
			if serr != nil {
				fmt.Fprintf(opts.Out, "[tiven dev] restart failed: %v\n", serr)
				child = nil
				continue
			}
			child = nc
		}
	}
	return nil
}
