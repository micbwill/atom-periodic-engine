#ifndef ATOM_WAL_H
#define ATOM_WAL_H

#include <stdint.h>
#include <stddef.h>
#include <stdatomic.h>
#include <stdbool.h>

#define ATOM_MAGIC      0x41544F4DU
#define TLAB_ATOM_COUNT 1024ULL
#define MAX_WORKERS     128

enum {
    VALENCE_DURABLE    = 1U << 0,
    VALENCE_FEDERATED  = 1U << 1,
    VALENCE_ACCESSIBLE = 1U << 2,
    VALENCE_FUSE_SHED  = 1U << 3
};

typedef struct __attribute__((packed, aligned(64))) {
    uint32_t magic;
    uint16_t species;
    uint16_t valence_mask;
    uint64_t seq_id;
    uint64_t hlc_physical_ns;
    uint64_t deadline_tsc;
    uint32_t wrap_epoch;
    uint32_t prev_crc32c;
    uint8_t  body[20];
    _Atomic uint32_t crc32c;
} Atom;

_Static_assert(sizeof(Atom) == 64, "Atom must be exactly 64 bytes");

typedef struct {
    _Alignas(128) uint64_t atoms_written;
    uint64_t atoms_shed;
    uint64_t ring_stalls;
} WorkerMetrics;

typedef struct {
    uint32_t magic;
    uint32_t version;
    uint64_t ring_atom_cap;
    uint64_t segment_max_atoms;
    uint64_t tsc_hz;
    _Alignas(128) _Atomic uint64_t write_idx;
    _Alignas(128) _Atomic uint64_t flushed_idx;
    _Alignas(128) _Atomic uint32_t ring_full_futex;
    _Alignas(128) WorkerMetrics metrics[MAX_WORKERS];
} AtomRingControl;

typedef struct {
    int hot_fd;
    int cold_fd;
    int dma_latency_fd;
    Atom *ring_atoms;
    uint8_t *mmap_base;
    size_t mmap_total_size;
    uint64_t ring_mask;
    uint32_t ring_shift;
    uint64_t segment_index;
    uint64_t segment_atoms_written;
    uint32_t chain_crc;
    char cold_dir[256];
    AtomRingControl *ctrl;
} AtomWal;

int atom_wal_open(AtomWal *wal, const char *hot_path, const char *cold_dir,
                  uint64_t ring_atom_cap_pow2, uint64_t segment_max_atoms, int numa_node);
int atom_wal_pin_thread(int cpu_core, uint32_t worker_id);
int64_t atom_wal_append_batch(AtomWal *wal, Atom *batch, uint32_t count);
int64_t atom_wal_drain_batch(AtomWal *wal, uint64_t min_batch_atoms);
int64_t atom_wal_verify_segment(const char *segment_path, uint32_t initial_crc,
                                uint32_t *out_final_crc, uint64_t *out_atoms);
uint64_t atom_wal_now_tsc(void);
void atom_wal_close(AtomWal *wal);

#endif
int64_t atom_wal_read_range(const AtomWal *wal, uint64_t start_seq, Atom *out_buf, uint32_t max_count);
int64_t atom_wal_recover_segment(const char *segment_path, uint64_t *out_valid_atoms);
int atom_wal_open_direct(AtomWal *wal, const char *hot_path, const char *cold_dir,
                         uint64_t ring_atom_cap_pow2, uint64_t segment_max_atoms, int numa_node);
int64_t atom_wal_drain_direct(AtomWal *wal, uint64_t min_batch_atoms);
int64_t atom_wal_drain_iouring(AtomWal *wal, uint64_t min_batch_atoms);
