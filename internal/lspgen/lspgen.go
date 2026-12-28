package lspgen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// CompileCommand represents one entry in a standard clangd compile_commands.json file.
type CompileCommand struct {
	Directory string   `json:"directory"`
	File      string   `json:"file"`
	Arguments []string `json:"arguments"`
}

// Options controls LSP config generation.
type Options struct {
	RootDir string
	GOOS    string // defaults to runtime.GOOS
}

// Result reports generated file paths and entry counts.
type Result struct {
	CompileCommandsPath string
	ClangdPath          string
	Entries             int
}

func detectAndroidNDK() (cc string, glueInc string) {
	candidates := []string{
		os.Getenv("ANDROID_NDK_HOME"),
		os.Getenv("ANDROID_NDK_ROOT"),
		"/opt/android-ndk",
	}
	for _, ndk := range candidates {
		if ndk == "" {
			continue
		}
		clang := filepath.Join(ndk, "toolchains", "llvm", "prebuilt", "linux-x86_64", "bin", "aarch64-linux-android26-clang")
		glue := filepath.Join(ndk, "sources", "android", "native_app_glue")
		if _, err := os.Stat(clang); err == nil {
			return clang, glue
		}
	}
	return "", ""
}

// Generate writes compile_commands.json and .clangd under opts.RootDir.
func Generate(opts Options) (Result, error) {
	root := opts.RootDir
	if root == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Result{}, err
	}
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}

	incRoot := filepath.Join(absRoot, "include")
	renderDir := filepath.Join(absRoot, "pkg", "render")
	commonDir := filepath.Join(renderDir, "csrc", "common")
	cpuDir := filepath.Join(renderDir, "csrc", "cpu")
	wlDir := filepath.Join(renderDir, "csrc", "wayland")
	vkDir := filepath.Join(renderDir, "csrc", "vulkan")

	baseArgs := func(cc string, extra ...string) []string {
		args := []string{
			cc,
			"-std=c11",
			"-O2",
			"-Wall",
			"-Wextra",
			"-Wno-unused-parameter",
			"-Wno-unused-variable",
			"-D_GNU_SOURCE",
			"-I" + incRoot,
			"-I" + renderDir,
			"-I" + commonDir,
			"-I" + cpuDir,
		}
		args = append(args, extra...)
		return args
	}

	var entries []CompileCommand
	addEntry := func(relFile string, args []string, fileArg bool) {
		full := filepath.Join(absRoot, filepath.FromSlash(relFile))
		if _, err := os.Stat(full); err != nil {
			return
		}
		cmdArgs := make([]string, len(args), len(args)+2)
		copy(cmdArgs, args)
		if fileArg {
			cmdArgs = append(cmdArgs, "-c", full)
		}
		entries = append(entries, CompileCommand{
			Directory: absRoot,
			File:      full,
			Arguments: cmdArgs,
		})
	}

	// Scan pkg/render/cgo_*.c for active platform wrappers.
	cgoMatches, _ := filepath.Glob(filepath.Join(renderDir, "cgo_*.c"))
	sort.Strings(cgoMatches)
	for _, full := range cgoMatches {
		base := filepath.Base(full)
		if goos == "linux" {
			if strings.Contains(base, "_windows") || strings.Contains(base, "_android") {
				continue
			}
		} else if goos == "windows" {
			if strings.Contains(base, "_linux") || strings.Contains(base, "_android") {
				continue
			}
		} else if goos == "darwin" {
			if strings.Contains(base, "_linux") || strings.Contains(base, "_windows") || strings.Contains(base, "_android") {
				continue
			}
		}
		rel, _ := filepath.Rel(absRoot, full)
		addEntry(filepath.ToSlash(rel), baseArgs("cc"), true)
	}

	// Add core C modules under pkg/render/csrc/cpu/.
	cpuFiles, _ := filepath.Glob(filepath.Join(cpuDir, "*.c"))
	sort.Strings(cpuFiles)
	for _, full := range cpuFiles {
		rel, _ := filepath.Rel(absRoot, full)
		addEntry(filepath.ToSlash(rel), baseArgs("cc"), true)
	}

	if goos == "linux" {
		// Unity-included wayland/vulkan fragments get -include headers so clangd parses them standalone.
		wlFiles, _ := filepath.Glob(filepath.Join(wlDir, "*.c"))
		sort.Strings(wlFiles)
		for _, full := range wlFiles {
			rel, _ := filepath.Rel(absRoot, full)
			addEntry(filepath.ToSlash(rel), baseArgs("cc", "-I"+wlDir, "-include", filepath.Join(wlDir, "wl_abi.h")), true)
		}
		vkFiles, _ := filepath.Glob(filepath.Join(vkDir, "*.c"))
		sort.Strings(vkFiles)
		for _, full := range vkFiles {
			rel, _ := filepath.Rel(absRoot, full)
			addEntry(filepath.ToSlash(rel), baseArgs("cc", "-I"+vkDir, "-include", filepath.Join(commonDir, "ui_helpers.h"), "-include", filepath.Join(vkDir, "vk_abi.h")), true)
		}
		addEntry("pkg/render/csrc/x11/backend_x11_linux.c", baseArgs("cc"), true)
		addEntry("pkg/render/csrc/drm/backend_drm_linux.c", baseArgs("cc"), true)
	}

	// Pure-C embedding examples.
	addEntry("examples/embed_c/main.c", baseArgs("cc"), true)
	addEntry("examples/embed_overlay/main.c", baseArgs("cc"), true)

	// Android JNI glue (use detected NDK clang if installed).
	if ndkCC, glueInc := detectAndroidNDK(); ndkCC != "" {
		addEntry("android/app/src/main/cpp/android_main.c", []string{
			ndkCC,
			"-O2",
			"-fPIC",
			"-I" + glueInc,
			"-I" + incRoot,
		}, true)
	}

	ccPath := filepath.Join(absRoot, "compile_commands.json")
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return Result{}, err
	}
	if err := os.WriteFile(ccPath, append(data, '\n'), 0o644); err != nil {
		return Result{}, err
	}

	clangdPath := filepath.Join(absRoot, ".clangd")
	clangdCfg := buildClangdConfig(goos)
	if err := os.WriteFile(clangdPath, []byte(clangdCfg), 0o644); err != nil {
		return Result{}, err
	}

	return Result{
		CompileCommandsPath: ccPath,
		ClangdPath:          clangdPath,
		Entries:             len(entries),
	}, nil
}

func buildClangdConfig(goos string) string {
	suppressPattern := `pkg/render/csrc/(win32|darwin)/.*`
	if goos == "windows" {
		suppressPattern = `pkg/render/csrc/(wayland|vulkan|x11|darwin|android)/.*`
	} else if goos == "darwin" {
		suppressPattern = `pkg/render/csrc/(wayland|vulkan|x11|win32|android)/.*`
	}
	return fmt.Sprintf(`CompileFlags:
  CompilationDatabase: .
  Add:
    - -Wno-unused-parameter
    - -Wno-unused-variable
---
If:
  PathMatch: %s
Diagnostics:
  Suppress: "*"
---
If:
  PathMatch: pkg/render/cgo_(win32_windows|darwin|android)\.(c|m)
Diagnostics:
  Suppress: "*"
---
If:
  PathMatch: pkg/render/csrc/(wayland|vulkan)/.*\.c
Diagnostics:
  UnusedIncludes: None
`, suppressPattern)
}

// GoplsHint returns concise configuration guidance for zero-diagnostic gopls setups.
func GoplsHint() string {
	return `gopls check (Nushell):
  gopls check main.go ...(glob pkg/**/*.go)
Recommended editor settings (settings.json):
  "gopls": {
    "build.buildFlags": ["-tags="],
    "ui.diagnostic.staticcheck": true
  }`
}
