# `examples/embed_c`: Pure-C ABI Embedding Example

Minimal C99/C11 host demonstrating both `include/tiven.h` integration modes without the Go runtime or any `-dev` system headers:

1. **Mode 1 (`tiven_get_cmds`)**: Reads the flat 40-byte `tiven_draw_cmd` command buffer and UTF-8 text buffer for custom Vulkan, OpenGL, or DirectX 12 renderers.
2. **Mode 2 (`tiven_render_rgba`)**: Renders the frame with the built-in CPU renderer and returns a pixel buffer ready for Raylib `UpdateTexture` or texture uploads.

## Build & Run (Nushell)

Each command is on its own line:

```nu
gcc -O2 -Wall -Wextra -Iinclude -Ipkg/render/csrc/common -Ipkg/render/csrc/cpu examples/embed_c/main.c pkg/render/csrc/cpu/tiven_capi.c pkg/render/csrc/cpu/renderer_cpu.c pkg/render/csrc/cpu/font_engine.c pkg/render/csrc/cpu/texture_cache.c -lm -ldl -lpthread -o /tmp/tiven_embed_c
/tmp/tiven_embed_c --out /tmp/tiven_embed_c.ppm
```
