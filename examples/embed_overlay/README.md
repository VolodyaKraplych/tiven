# `examples/embed_overlay`

Interactive HUD and debug panel composited over a rotating 3D scene framebuffer via `include/tiven.h` (zero Go runtime, zero `-dev` headers).

Exercises:
- `tiven_rect_inset`, `tiven_rect_split_v`, `tiven_input`, `tiven_button`
- Mode 1 (`tiven_get_cmds` flat 40-byte command buffer)
- Mode 2 (`tiven_render_rgba` composited onto the 3D scene buffer)

## Build & Run (Nushell)

```nu
gcc -O2 -Wall -Wextra -Werror -Iinclude -Ipkg/render/csrc/common -Ipkg/render/csrc/cpu examples/embed_overlay/main.c pkg/render/csrc/cpu/tiven_capi.c pkg/render/csrc/cpu/renderer_cpu.c pkg/render/csrc/cpu/font_engine.c pkg/render/csrc/cpu/texture_cache.c -lm -ldl -lpthread -o /tmp/tiven_embed_overlay
/tmp/tiven_embed_overlay --out /tmp/tiven_embed_overlay.ppm
```
