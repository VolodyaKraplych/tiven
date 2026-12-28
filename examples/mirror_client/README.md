# `examples/mirror_client`

Thin TCP client that renders live `render.DrawCmd` frames streamed by any `tiven` host running with `--mirror :7777` and forwards mouse/keyboard/scroll/UTF-8 input back to the host.

## Desktop Local Test (Nushell)

Run host in terminal 1:

```nu
go run ./examples/studio --mirror :7777
```

Run client in terminal 2:

```nu
go run ./examples/mirror_client --addr 127.0.0.1:7777
```

## Android Live Preview via ADB (Nushell)

```nu
adb reverse tcp:7777 tcp:7777
go run ./examples/studio --mirror :7777
```

Tap **Mirror** in the Android demo header to connect to `127.0.0.1:7777`.
