use std::ffi::{c_char, c_void, CString};
use std::mem::size_of;
use std::ptr;

#[repr(C)]
pub struct TivenDrawCmd {
    pub kind: i32,
    pub x: f32,
    pub y: f32,
    pub w: f32,
    pub h: f32,
    pub color: u32,
    pub color2: u32,
    pub border_color: u32,
    pub radius: f32,
    pub border_w: f32,
}

#[repr(C)]
pub struct TivenCmdList {
    pub cmds: *const TivenDrawCmd,
    pub cmd_count: i32,
    pub text_utf8: *const u8,
    pub text_len: i32,
}

#[repr(C)]
#[derive(Default)]
pub struct TivenFrameStats {
    pub dirty_tiles: i32,
    pub total_tiles: i32,
    pub scroll_saved_tiles: i32,
    pub dirty_x: i32,
    pub dirty_y: i32,
    pub dirty_w: i32,
    pub dirty_h: i32,
    pub render_ms: f64,
    pub present_ms: f64,
}

#[repr(C)]
#[derive(Clone, Copy)]
pub struct TivenRectF {
    pub x: f32,
    pub y: f32,
    pub w: f32,
    pub h: f32,
}

#[repr(C)]
#[derive(Clone, Copy, Default)]
pub struct TivenInput {
    pub mouse_x: f32,
    pub mouse_y: f32,
    pub mouse_down: i32,
    pub clicked: i32,
    pub right_clicked: i32,
    pub scroll_y: i32,
    pub key_pressed: i32,
    pub mods: i32,
}

extern "C" {
    fn tiven_init();
    fn tiven_shutdown();
    fn tiven_create(width: i32, height: i32, threads: i32, scale: f32) -> *mut c_void;
    fn tiven_destroy(ctx: *mut c_void);
    fn tiven_begin_frame(ctx: *mut c_void);
    fn tiven_rect(
        ctx: *mut c_void,
        x: f32,
        y: f32,
        w: f32,
        h: f32,
        c1: u32,
        c2: u32,
        border: u32,
        radius: f32,
        border_w: f32,
    );
    fn tiven_text(
        ctx: *mut c_void,
        x: f32,
        y: f32,
        font_id: i32,
        px_size: i32,
        color: u32,
        utf8: *const c_char,
        len: i32,
    );
    fn tiven_button(
        ctx: *mut c_void,
        r: TivenRectF,
        label: *const c_char,
        primary: i32,
        input: *const TivenInput,
    ) -> i32;
    fn tiven_end_frame(ctx: *mut c_void);
    fn tiven_get_cmds(ctx: *const c_void) -> TivenCmdList;
    fn tiven_render_rgba(
        ctx: *mut c_void,
        out_w: *mut i32,
        out_h: *mut i32,
        out_stride: *mut i32,
        out_stats: *mut TivenFrameStats,
    ) -> *const u32;
}

const _: () = assert!(size_of::<TivenDrawCmd>() == 40);

fn main() {
    let title = CString::new("tiven Rust FFI").unwrap();
    let btn_label = CString::new("Launch").unwrap();
    let input = TivenInput {
        mouse_x: 100.0,
        mouse_y: 88.0,
        mouse_down: 1,
        clicked: 1,
        ..Default::default()
    };

    unsafe {
        tiven_init();
        let ctx = tiven_create(480, 270, 2, 1.0);
        assert!(!ctx.is_null(), "tiven_create failed");

        tiven_begin_frame(ctx);
        tiven_rect(ctx, 0.0, 0.0, 480.0, 270.0, 0xFF111214, 0xFF111214, 0, 0.0, 0.0);
        tiven_text(ctx, 24.0, 24.0, 1, 18, 0xFFF2F3F5, title.as_ptr(), -1);
        let pressed = tiven_button(
            ctx,
            TivenRectF {
                x: 24.0,
                y: 72.0,
                w: 160.0,
                h: 36.0,
            },
            btn_label.as_ptr(),
            1,
            &input,
        );
        tiven_end_frame(ctx);

        let list = tiven_get_cmds(ctx);
        let (mut w, mut h, mut stride) = (0i32, 0i32, 0i32);
        let mut stats = TivenFrameStats::default();
        let px = tiven_render_rgba(ctx, &mut w, &mut h, &mut stride, &mut stats);
        assert!(!px.is_null() && px != ptr::null());
        assert!(list.cmd_count >= 3 && pressed == 1);
        println!(
            "Rust OK: cmd_count={} {}x{} stride={} pressed={} render_ms={:.3}",
            list.cmd_count, w, h, stride, pressed, stats.render_ms
        );

        tiven_destroy(ctx);
        tiven_shutdown();
    }
}
