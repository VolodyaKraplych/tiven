# `examples/embed_zig`

Zero-dependency Zig example using `@cImport(@cInclude("tiven.h"))` with a `comptime` 40-byte `tiven_draw_cmd` ABI check, compiling `pkg/render/csrc/cpu/*.c` directly via `build.zig`.

## Build & Run (Nushell)

```nu
zig build --build-file examples/embed_zig/build.zig run
```
