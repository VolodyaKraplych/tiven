package platform

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// FileDialogResult is delivered asynchronously over a Go channel so the UI never blocks.
type FileDialogResult struct {
	IsSave bool
	Path   string
	Source string
	Err    error
}

// ParseDroppedPayload converts a Wayland text/uri-list or plain text drop payload
// into decoded local file paths (if file:// URIs) or plain text lines.
func ParseDroppedPayload(raw string) (files []string, plainText string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ""
	}
	lines := strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	for ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		if strings.HasPrefix(ln, "file://") {
			if u, err := url.Parse(ln); err == nil && u.Path != "" {
				if dec, derr := url.PathUnescape(u.Path); derr == nil {
					files = append(files, dec)
				} else {
					files = append(files, u.Path)
				}
			}
		}
	}
	if len(files) > 0 {
		return files, ""
	}
	return nil, raw
}

// OpenFileDialogAsync launches a native Linux file chooser (kdialog / zenity / XDG Portal)
// in a background goroutine and sends the result to resCh.
func OpenFileDialogAsync(title string, resCh chan<- FileDialogResult) {
	go func() {
		path, src, err := runNativeFileDialog(false, title, "")
		resCh <- FileDialogResult{IsSave: false, Path: path, Source: src, Err: err}
	}()
}

// SaveFileDialogAsync launches a native Linux save-file chooser in a background goroutine.
func SaveFileDialogAsync(title, defaultName string, resCh chan<- FileDialogResult) {
	go func() {
		path, src, err := runNativeFileDialog(true, title, defaultName)
		resCh <- FileDialogResult{IsSave: true, Path: path, Source: src, Err: err}
	}()
}

func runNativeFileDialog(isSave bool, title, defaultName string) (string, string, error) {
	if runtime.GOOS == "windows" {
		ps, err := exec.LookPath("powershell")
		if err != nil {
			return "", "win32", fmt.Errorf("powershell not found")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		var script string
		if isSave {
			script = "Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.SaveFileDialog; $d.FileName = '" + strings.ReplaceAll(defaultName, "'", "") + "'; $d.Filter = 'CSV Files (*.csv)|*.csv|All Files (*.*)|*.*'; if ($d.ShowDialog() -eq 'OK') { Write-Output $d.FileName }"
		} else {
			script = "Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.OpenFileDialog; $d.Filter = 'Supported|*.png;*.jpg;*.jpeg;*.csv;*.txt;*.md;*.go|All Files (*.*)|*.*'; if ($d.ShowDialog() -eq 'OK') { Write-Output $d.FileName }"
		}
		out, _ := exec.CommandContext(ctx, ps, "-NoProfile", "-STA", "-Command", script).Output()
		return strings.TrimSpace(string(out)), "win32-dialog", nil
	}
	home, _ := os.UserHomeDir()
	startPath := home
	if isSave && defaultName != "" {
		startPath = filepath.Join(home, defaultName)
	}
	desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	preferKDE := strings.Contains(desktop, "kde") || strings.Contains(desktop, "plasma")

	tryKDialog := func() (string, string, bool, error) {
		bin, err := exec.LookPath("kdialog")
		if err != nil {
			return "", "", false, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		var cmd *exec.Cmd
		if isSave {
			cmd = exec.CommandContext(ctx, bin, "--title", title, "--getsavefilename", startPath, "CSV Files (*.csv);;All Files (*)")
		} else {
			cmd = exec.CommandContext(ctx, bin, "--title", title, "--getopenfilename", startPath, "Supported (*.png *.jpg *.jpeg *.csv *.txt *.md *.go);;All Files (*)")
		}
		out, err := cmd.Output()
		if err != nil {
			return "", "kdialog", true, nil // user canceled
		}
		return strings.TrimSpace(string(out)), "kdialog", true, nil
	}

	tryZenity := func() (string, string, bool, error) {
		bin, err := exec.LookPath("zenity")
		if err != nil {
			return "", "", false, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		args := []string{"--file-selection", "--title=" + title}
		if isSave {
			args = append(args, "--save", "--confirm-overwrite", "--filename="+startPath)
		}
		out, err := exec.CommandContext(ctx, bin, args...).Output()
		if err != nil {
			return "", "zenity", true, nil // user canceled
		}
		return strings.TrimSpace(string(out)), "zenity", true, nil
	}

	tryXDGPortal := func() (string, string, bool, error) {
		if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
			return "", "", false, nil
		}
		py, err := exec.LookPath("python3")
		if err != nil {
			return "", "", false, nil
		}
		// Lightweight XDG Desktop Portal FileChooser call via gdbus if available
		gdbus, err := exec.LookPath("gdbus")
		if err != nil {
			_ = py
			return "", "", false, nil
		}
		method := "org.freedesktop.portal.FileChooser.OpenFile"
		if isSave {
			method = "org.freedesktop.portal.FileChooser.SaveFile"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, gdbus, "call", "--session",
			"--dest", "org.freedesktop.portal.Desktop",
			"--object-path", "/org/freedesktop/portal/desktop",
			"--method", method, "", title, "{}").Output()
		if err != nil {
			return "", "xdg-portal", false, err
		}
		_ = out
		return "", "xdg-portal", true, nil
	}

	if preferKDE {
		if p, src, found, err := tryKDialog(); found {
			return p, src, err
		}
		if p, src, found, err := tryZenity(); found {
			return p, src, err
		}
	} else {
		if p, src, found, err := tryZenity(); found {
			return p, src, err
		}
		if p, src, found, err := tryKDialog(); found {
			return p, src, err
		}
	}
	if p, src, found, err := tryXDGPortal(); found {
		return p, src, err
	}
	return "", "none", fmt.Errorf("не знайдено kdialog або zenity для системного діалогу")
}

// ExportCSV saves headers and rows to a UTF-8 CSV file.
func ExportCSV(headers []string, rows [][]string, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if err := w.Write(headers); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write(r); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
