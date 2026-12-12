#![no_std]
use core::slice;

#[cfg(not(target_arch = "wasm32"))]
#[panic_handler]
fn panic(_info: &core::panic::PanicInfo) -> ! {
    loop {}
}

pub const ATOM_MAGIC: u32 = 0x41544F4D;

#[repr(C, align(64))]
#[derive(Copy, Clone)]
pub struct Atom {
    pub magic: u32,
    pub species: u16,
    pub valence_mask: u16,
    pub seq_id: u64,
    pub hlc_physical_ns: u64,
    pub deadline_tsc: u64,
    pub wrap_epoch: u32,
    pub prev_crc32c: u32,
    pub body: [u8; 20],
    pub crc32c: u32,
}

const _: () = assert!(core::mem::size_of::<Atom>() == 64);
const _: () = assert!(core::mem::align_of::<Atom>() == 64);

#[no_mangle]
pub extern "C" fn rust_emit_parity_atom(
    atoms_ptr: *const Atom,
    count: usize,
    out_parity: *mut Atom,
) -> i32 {
    if atoms_ptr.is_null() || out_parity.is_null() || count == 0 {
        return -1;
    }
    let atoms = unsafe { slice::from_raw_parts(atoms_ptr, count) };
    let mut parity_body = [0u8; 20];
    let mut max_hlc = 0u64;

    for a in atoms {
        if a.hlc_physical_ns > max_hlc {
            max_hlc = a.hlc_physical_ns;
        }
        for i in 0..20 {
            parity_body[i] ^= a.body[i];
        }
    }

    let parity = unsafe { &mut *out_parity };
    parity.magic = ATOM_MAGIC;
    parity.species = 0xFF01;
    parity.valence_mask = 0x0002;
    parity.seq_id = atoms[count - 1].seq_id;
    parity.hlc_physical_ns = max_hlc;
    parity.deadline_tsc = 0;
    parity.wrap_epoch = atoms[count - 1].wrap_epoch;
    parity.prev_crc32c = atoms[count - 1].crc32c;
    parity.body = parity_body;
    parity.crc32c = 0;
    0
}
