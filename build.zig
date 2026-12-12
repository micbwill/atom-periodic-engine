const std = @import("std");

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

    const enable_ebpf = b.option(bool, "ebpf", "Compile eBPF/XDP Kernel Ingress Filter") orelse false;

    const rust_native = b.addSystemCommand(&.{
        "cargo", "build", "--release", "--manifest-path", "rust_core/Cargo.toml",
    });
    const rust_wasm = b.addSystemCommand(&.{
        "cargo", "build", "--release", "--target", "wasm32-unknown-unknown",
        "--manifest-path", "rust_core/Cargo.toml",
    });

    if (enable_ebpf) {
        const bpf = b.addSystemCommand(&.{
            "clang", "-O2", "-target", "bpf", "-c", "ebpf/xdp_atom.c", "-o", "zig-out/xdp_atom.o",
        });
        b.getInstallStep().dependOn(&bpf.step);
    }

    const core_lib = b.addStaticLibrary(.{
        .name = "periodic_core",
        .target = target,
        .optimize = optimize,
    });
    core_lib.addCSourceFiles(.{
        .files = &.{"csrc/atom_wal.c"},
        .flags = &.{ "-std=c11", "-O3", "-march=native", "-D_GNU_SOURCE" },
    });
    core_lib.linkLibC();
    core_lib.addObjectFile(b.path("rust_core/target/release/librust_core.a"));
    core_lib.step.dependOn(&rust_native.step);
    core_lib.step.dependOn(&rust_wasm.step);

    const go_build = b.addSystemCommand(&.{
        "go", "build", "-ldflags=-s -w", "-o", "zig-out/periodic-node", "./cmd/node",
    });
    go_build.setEnvironmentVariable("CGO_ENABLED", "1");
    go_build.setEnvironmentVariable("CGO_LDFLAGS", "-Lzig-out -lperiodic_core");
    go_build.step.dependOn(&core_lib.step);

    b.getInstallStep().dependOn(&go_build.step);
}
