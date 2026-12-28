# tiven

tiven is an immediate-mode UI library written in Go and C with zero external Go dependencies. Platform libraries (Wayland, X11, Vulkan, EGL, DRM, libdbus, FreeType, HarfBuzz) are loaded at runtime via `dlopen`, so builds do not require `-dev` C header packages. Frame loops reuse preallocated command and text buffers to avoid heap allocations in steady state.

Module: `github.com/VolodyaKraplych/tiven` (Go `1.27`).

| Dark | Light |
| --- | --- |
| ![tiven Studio Dark](docs/assets/studio-dark.png) | ![tiven Studio Light](docs/assets/studio-light.png) |

## Minimal Example

```go
package main

import (
  "fmt"
  "log"

  "github.com/VolodyaKraplych/tiven/pkg/ui"
)

func main() {
  clicks := 0
  cfg := ui.Config{Title: "tiven", Width: 640, Height: 360}

  err := ui.Run(cfg, func(c *ui.Context) {
    body := c.Card(c.ContentRect(24), "Counter")
    textRow, rest := body.CutTop(32, 12)
    c.Text(textRow.X, textRow.Y, 16, c.Theme.TextPrimary, fmt.Sprintf("Clicks: %d", clicks))

    buttonRow, _ := rest.CutTop(36, 0)
    button, _ := buttonRow.CutLeft(120, 0)
    if c.PrimaryButton(button, "Increment") {
      clicks++
    }
  })
  if err != nil {
    log.Fatal(err)
  }
}
```

## Supported Backends

| Platform | Backends | Notes |
| --- | --- | --- |
| Linux | `wayland-vk`, `wayland-egl`, `wayland-shm`, `x11-shm`, `drm`, `headless` | Runtime `dlopen`; custom CSD bar when compositor lacks SSD |
| Windows | `win32-gdi` | Standard `gdi32`, `user32`, `dwmapi` |
| macOS | `cocoa` | Skeleton backend (`NSWindow` and `CGImage`) |
| Android | `arm64-v8a` (`GLES3` / CPU) | Build helper in `android/build_android.sh` |
| C ABI | `include/tiven.h` | Flat 40-byte `tiven_draw_cmd` buffer or CPU RGBA surface |

## Build Requirements

- Go 1.27
- C compiler (gcc or clang) for cgo backends and `include/tiven.h` embedding
- `CGO_ENABLED=0` builds pure-Go packages (`pkg/...`, `internal/...`) without a C toolchain

## Commands

```sh
go test -race -count=1 ./...
go test -bench=. -benchmem ./pkg/...
go run ./examples/hello
go run ./examples/studio
```

Pure-C embedding (`examples/embed_c`):

```sh
gcc -O2 -Wall -Wextra -Werror -Iinclude -Ipkg/render/csrc/common -Ipkg/render/csrc/cpu examples/embed_c/main.c pkg/render/csrc/cpu/tiven_capi.c pkg/render/csrc/cpu/renderer_cpu.c pkg/render/csrc/cpu/font_engine.c pkg/render/csrc/cpu/texture_cache.c -lm -ldl -lpthread -o /tmp/tiven_embed_c
```

## Layout

- `pkg/core`: geometry, flex layout, theme palettes, focus manager, `StrBuf`, animation primitives
- `pkg/render`: `DrawCmd`, `UIBuilder`, SVG/image loaders, C backends under `csrc/`
- `pkg/widgets`: buttons, text inputs, code editor, tables, trees, dialogs, log view, DevTools
- `pkg/ui`: immediate-mode `ui.Run` and `ui.Context` entrypoints
- `pkg/i18n`: Fluent (`.ftl`), JSON, YAML, and TOML localization
- `pkg/platform`: desktop notifications, portal queries, system tray
- `pkg/remote`: optional TCP command-buffer mirroring and frame tracing
- `include/tiven.h`: public C ABI header
- `examples/`: Go and C/C++/Rust/Zig usage examples

## Links

- Repository: https://github.com/VolodyaKraplych/tiven
- Design notes: [docs/DESIGN.md](docs/DESIGN.md)
- Contributing: [CONTRIBUTING.md](CONTRIBUTING.md)
- AI policy: [AI_POLICY.md](AI_POLICY.md)
- License: [LICENSE](LICENSE)
