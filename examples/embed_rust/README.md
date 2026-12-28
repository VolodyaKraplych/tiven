# `examples/embed_rust`

Zero-crate pure `rustc` FFI example linking `libtiven.a` directly with a compile-time 40-byte `TivenDrawCmd` layout assertion.

## Build & Run (Nushell)

```nu
rustc -O examples/embed_rust/main.rs -L native=/tmp -l static=tiven -l m -l dl -l pthread -o /tmp/tiven_embed_rust
/tmp/tiven_embed_rust
```
