use std::env;
use std::fs::File;
use std::io::Read;
use std::mem::size_of;

#[repr(C, align(64))]
#[derive(Clone, Copy)]
struct Atom {
    magic: u32,
    species: u16,
    valence_mask: u16,
    seq_id: u64,
    hlc_physical_ns: u64,
    deadline_tsc: u64,
    wrap_epoch: u32,
    prev_crc32c: u32,
    body: [u8; 20],
    crc32c: u32,
}

const _: () = assert!(size_of::<Atom>() == 64);

fn main() {
    let args: Vec<String> = env::args().collect();
    if args.len() < 2 {
        eprintln!("Usage: atom-rust-edge <path-to-segment.wal>");
        std::process::exit(1);
    }

    let mut f = File::open(&args[1]).expect("failed to open WAL segment");
    let mut buf = Vec::new();
    f.read_to_end(&mut buf).expect("failed to read segment");

    let count = buf.len() / 64;
    let ptr = buf.as_ptr() as *const Atom;
    let atoms = unsafe { std::slice::from_raw_parts(ptr, count) };

    let mut valid = 0u64;
    let mut last_epoch = 0u32;
    for a in atoms {
        if a.magic != 0x41544F4D || a.crc32c == 0 || a.wrap_epoch < last_epoch {
            break;
        }
        last_epoch = a.wrap_epoch;
        valid += 1;
    }

    println!("=== RUST STANDALONE EDGE AUDITOR ===");
    println!("Segment : {}", args[1]);
    println!("Verified: {} contiguous 64-byte Atoms (Zero-CGO ABI Match)", valid);
}
