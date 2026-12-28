# `examples/embed_cpp`

Minimal zero-dependency C++20 RAII wrapper around `include/tiven.h` and `libtiven.a`.

## Build & Run (Nushell)

```nu
g++ -std=c++20 -O2 -Wall -Wextra -Werror -Iinclude examples/embed_cpp/main.cpp /tmp/libtiven.a -lm -ldl -lpthread -o /tmp/tiven_embed_cpp
/tmp/tiven_embed_cpp
```
