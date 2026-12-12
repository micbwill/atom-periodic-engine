const std = @import("std");

// Compile-time ABI lock across Zig, C11, Rust, and Go
const Atom = extern struct {
    magic: u32,
    species: u16,
    valence_mask: u16,
    seq_id: u64,
    hlc_physical_ns: u64,
    deadline_tsc: u64,
    wrap_epoch: u32,
    prev_crc32c: u32,
    body: [20]u8,
    crc32c: u32,

    comptime {
        if (@sizeOf(Atom) != 64) @compileError("Atom ABI drift: must be 64 bytes");
        if (@alignOf(Atom) != 64) @compileError("Atom alignment drift: must be 64 bytes");
    }
};

pub fn build(b: *std.Build) void {
    const target = b.standardTargetOptions(.{});
    const optimize = b.standardOptimizeOption(.{});

    // 1. Build Rust Native StaticLib + WebAssembly Edge Module
    const rust_native = b.addSystemCommand(&.{
        "cargo", "build", "--release", "--manifest-path", "rust_core/Cargo.toml",
    });
    const rust_wasm = b.addSystemCommand(&.{
        "cargo", "build", "--release", "--target", "wasm32-unknown-unknown",
        "--manifest-path", "rust_core/Cargo.toml",
    });

    // 2. Zig 0.17+ Static Library Module for C11 + Rust Core
    const core_mod = b.createModule(.{
        .target = target,
        .optimize = optimize,
        .link_libc = true,
    });
    core_mod.addCSourceFiles(.{
        .files = &.{"csrc/atom_wal.c"},
        .flags = &.{ "-std=c11", "-O3", "-march=native" },
    });
    core_mod.addObjectFile(b.path("rust_core/target/release/librust_core.a"));

    const core_lib = b.addLibrary(.{
        .name = "periodic_core",
        .linkage = .static,
        .root_module = core_mod,
    });
    core_lib.step.dependOn(&rust_native.step);
    core_lib.step.dependOn(&rust_wasm.step);
    b.installArtifact(core_lib);

    // 3. Link Go Node Binary against Zig-synthesized core
    const go_build = b.addSystemCommand(&.{
        "go", "build", "-ldflags=-s -w", "-o", "zig-out/periodic-node", "./cmd/node",
    });
    go_build.setEnvironmentVariable("CGO_ENABLED", "1");
    go_build.step.dependOn(&core_lib.step);

    b.getInstallStep().dependOn(&go_build.step);
}
