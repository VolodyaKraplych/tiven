const std = @import("std");

pub fn build(b: *std.Build) void {
    const target = b.standardTargetOptions(.{});
    const optimize = b.standardOptimizeOption(.{});

    const exe = b.addExecutable(.{
        .name = "tiven_embed_zig",
        .root_source_file = b.path("src/main.zig"),
        .target = target,
        .optimize = optimize,
    });
    exe.addIncludePath(b.path("../../include"));
    exe.addIncludePath(b.path("../../pkg/render/csrc/common"));
    exe.addIncludePath(b.path("../../pkg/render/csrc/cpu"));
    exe.addCSourceFiles(.{
        .files = &.{
            "../../pkg/render/csrc/cpu/tiven_capi.c",
            "../../pkg/render/csrc/cpu/renderer_cpu.c",
            "../../pkg/render/csrc/cpu/font_engine.c",
            "../../pkg/render/csrc/cpu/texture_cache.c",
        },
        .flags = &.{ "-O2", "-Wall", "-Wextra" },
    });
    exe.linkLibC();
    exe.linkSystemLibrary("m");
    exe.linkSystemLibrary("dl");
    exe.linkSystemLibrary("pthread");

    b.installArtifact(exe);
}
