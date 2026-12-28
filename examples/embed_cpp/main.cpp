#include "tiven.h"

#include <cstdint>
#include <cstdio>
#include <stdexcept>

namespace tiven {

class Context {
public:
  Context(int32_t w, int32_t h, int32_t threads = 2, float scale = 1.0f) {
    tiven_init();
    ctx_ = tiven_create(w, h, threads, scale);
    if (!ctx_) {
      tiven_shutdown();
      throw std::runtime_error("tiven_create failed");
    }
  }

  ~Context() {
    if (ctx_) {
      tiven_destroy(ctx_);
    }
    tiven_shutdown();
  }

  Context(const Context &) = delete;
  Context &operator=(const Context &) = delete;

  tiven_ctx *raw() const { return ctx_; }

private:
  tiven_ctx *ctx_ = nullptr;
};

} // namespace tiven

static_assert(sizeof(tiven_draw_cmd) == 40, "tiven_draw_cmd must remain 40 bytes");

int main() {
  tiven::Context ui(480, 270, 2, 1.0f);
  tiven_input click_in{100.0f, 100.0f, 1, 1, 0, 0, 0, 0};

  tiven_begin_frame(ui.raw());
  tiven_rect(ui.raw(), 0, 0, 480, 270, 0xFF111214u, 0xFF111214u, 0, 0, 0);
  tiven_text(ui.raw(), 24, 24, TIVEN_FONT_BOLD, 18, 0xFFF2F3F5u, "tiven C++20 FFI", -1);
  int32_t pressed = tiven_button(ui.raw(), tiven_rect_f{24, 72, 160, 36}, "Apply", 1, &click_in);
  tiven_end_frame(ui.raw());

  tiven_cmd_list list = tiven_get_cmds(ui.raw());
  int32_t w = 0, h = 0, stride = 0;
  tiven_frame_stats st{};
  const uint32_t *px = tiven_render_rgba(ui.raw(), &w, &h, &stride, &st);
  if (!px || list.cmd_count < 3 || pressed != 1) {
    std::fprintf(stderr, "C++ FFI check failed (cmds=%d pressed=%d)\n", list.cmd_count, pressed);
    return 1;
  }
  std::printf("C++20 OK: cmd_count=%d %dx%d stride=%d pressed=%d render_ms=%.3f\n", list.cmd_count,
              w, h, stride, pressed, st.render_ms);
  return 0;
}
