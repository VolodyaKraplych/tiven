const std = @import("std");

const c = @cImport({
    @cInclude("tiven.h");
});

comptime {
    if (@sizeOf(c.tiven_draw_cmd) != 40) {
        @compileError("tiven_draw_cmd must be strictly 40 bytes");
    }
}

pub fn main() !void {
    c.tiven_init();
    defer c.tiven_shutdown();

    const ctx = c.tiven_create(480, 270, 2, 1.0) orelse return error.TivenCreateFailed;
    defer c.tiven_destroy(ctx);

    const click_in = c.tiven_input{
        .mouse_x = 100.0,
        .mouse_y = 88.0,
        .mouse_down = 1,
        .clicked = 1,
        .right_clicked = 0,
        .scroll_y = 0,
        .key_pressed = 0,
        .mods = 0,
    };

    c.tiven_begin_frame(ctx);
    c.tiven_rect(ctx, 0, 0, 480, 270, 0xFF111214, 0xFF111214, 0, 0, 0);
    c.tiven_text(ctx, 24, 24, c.TIVEN_FONT_BOLD, 18, 0xFFF2F3F5, "tiven Zig FFI", -1);
    const pressed = c.tiven_button(ctx, .{ .x = 24, .y = 72, .w = 160, .h = 36 }, "Run", 1, &click_in);
    c.tiven_end_frame(ctx);

    const list = c.tiven_get_cmds(ctx);
    var w: i32 = 0;
    var h: i32 = 0;
    var stride: i32 = 0;
    var stats: c.tiven_frame_stats = std.mem.zeroes(c.tiven_frame_stats);
    const px = c.tiven_render_rgba(ctx, &w, &h, &stride, &stats);
    if (px == null or list.cmd_count < 3 or pressed != 1) return error.TivenRenderFailed;

    std.debug.print("Zig OK: cmd_count={d} {d}x{d} stride={d} pressed={d} render_ms={d:.3}\n", .{
        list.cmd_count, w, h, stride, pressed, stats.render_ms,
    });
}
