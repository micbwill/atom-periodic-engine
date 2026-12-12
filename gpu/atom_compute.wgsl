// Zero-copy 64-byte Atom layout matching C11/Go/Rust ABI bit-for-bit
struct Atom {
    magic: u32,
    species_valence: u32,
    seq_lo: u32,
    seq_hi: u32,
    hlc_lo: u32,
    hlc_hi: u32,
    deadline_lo: u32,
    deadline_hi: u32,
    wrap_epoch: u32,
    prev_crc32c: u32,
    body0: u32,
    body1: u32,
    body2: u32,
    body3: u32,
    body4: u32,
    crc32c: u32,
};

struct InstanceVertex {
    pos: vec4<f32>,   // xyz world position + scale
    color: vec4<f32>, // rgba valence color
};

@group(0) @binding(0) var<storage, read> atoms: array<Atom>;
@group(0) @binding(1) var<storage, read_write> instances: array<InstanceVertex>;
@group(0) @binding(2) var<uniform> params: vec4<f32>; // x = time, y = count

@compute @workgroup_size(256)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
    let idx = gid.x;
    if (idx >= u32(params.y)) {
        return;
    }

    let a = atoms[idx];
    if (a.magic != 0x41544F4Du) {
        instances[idx].pos = vec4<f32>(0.0, 0.0, 0.0, 0.0);
        return;
    }

    let seq = f32(a.seq_lo);
    let valence = (a.species_valence >> 16u) & 0xFFFFu;

    // 3D Helical Lattice Math executed in parallel across thousands of GPU ALUs
    let theta = (seq % 128.0) * (6.2831853 / 128.0) + params.x * 0.4;
    let radius = 1.8 + f32((a.body0 & 0xFFu)) * 0.002;
    let y = ((seq / 128.0) % 4.0) - 2.0;

    instances[idx].pos = vec4<f32>(radius * cos(theta), y, radius * sin(theta) - 4.5, 1.0);

    // Valence-driven color encoding in GPU registers
    if ((valence & 4u) != 0u) {
        instances[idx].color = vec4<f32>(0.96, 0.62, 0.04, 1.0); // Accessible Amber
    } else if ((valence & 2u) != 0u) {
        instances[idx].color = vec4<f32>(0.06, 0.73, 0.51, 1.0); // Federated Emerald
    } else {
        instances[idx].color = vec4<f32>(0.22, 0.74, 0.97, 1.0); // Durable Cyan
    }
}
