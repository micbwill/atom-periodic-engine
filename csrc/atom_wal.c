#define _GNU_SOURCE
#include "../../csrc/atom_wal.h"
#include <stdio.h>
#include <stdlib.h>
#include <fcntl.h>
#include <unistd.h>
#include <time.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/uio.h>
#include <sys/syscall.h>
#include <sched.h>
#include <string.h>
#include <errno.h>

#ifdef __linux__
#include <linux/futex.h>
#include <linux/mempolicy.h>
#endif
#if defined(__x86_64__)
#include <immintrin.h>
#include <x86intrin.h>
#endif

typedef struct {
    AtomWal *bound_wal;
    uint64_t cur_idx;
    uint64_t end_idx;
    uint32_t worker_id;
    uint32_t local_crc;
} AtomTlab;

static __thread AtomTlab tls_tlab = { NULL, 0, 0, 0, 0 };
static inline size_t align4k(size_t n) { return (n + 4095ULL) & ~4095ULL; }

uint64_t atom_wal_now_tsc(void) {
#if defined(__x86_64__)
    return __rdtsc();
#elif defined(__aarch64__)
    uint64_t val;
    __asm__ __volatile__("mrs %0, cntvct_el0" : "=r"(val));
    return val;
#else
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint64_t)ts.tv_sec * 1000000000ULL + (uint64_t)ts.tv_nsec;
#endif
}

static uint64_t calibrate_tsc_hz(void) {
    struct timespec t0, t1, req = { .tv_sec = 0, .tv_nsec = 10000000L };
    clock_gettime(CLOCK_MONOTONIC, &t0);
    uint64_t c0 = atom_wal_now_tsc();
    nanosleep(&req, NULL);
    clock_gettime(CLOCK_MONOTONIC, &t1);
    uint64_t c1 = atom_wal_now_tsc();
    uint64_t ns = (uint64_t)(t1.tv_sec - t0.tv_sec) * 1000000000ULL + (uint64_t)(t1.tv_nsec - t0.tv_nsec);
    return ns > 0 ? ((c1 - c0) * 1000000000ULL) / ns : 1000000000ULL;
}

static inline uint32_t compute_atom_crc60(const Atom *a) {
    const uint8_t *p = (const uint8_t *)a;
    uint32_t crc = 0xFFFFFFFFU;
#if defined(__x86_64__) && defined(__SSE4_2__)
    for (int i = 0; i < 7; i++) {
        uint64_t v;
        memcpy(&v, p + i * 8, 8);
        crc = (uint32_t)__builtin_ia32_crc32di(crc, v);
    }
    uint32_t tail;
    memcpy(&tail, p + 56, 4);
    crc = _mm_crc32_u32(crc, tail);
#else
    for (size_t i = 0; i < 60; i++) {
        crc ^= p[i];
        for (int k = 0; k < 8; k++) crc = (crc >> 1) ^ (0x82F63B78U & -(crc & 1U));
    }
#endif
    uint32_t res = ~crc;
    return res == 0 ? 1U : res;
}

static inline void futex_wait(_Atomic uint32_t *addr, uint32_t val) {
#ifdef __linux__
    syscall(SYS_futex, addr, FUTEX_WAIT | FUTEX_PRIVATE_FLAG, val, NULL, NULL, 0);
#else
    (void)addr; (void)val; sched_yield();
#endif
}

static inline void futex_wake_all(_Atomic uint32_t *addr) {
#ifdef __linux__
    syscall(SYS_futex, addr, FUTEX_WAKE | FUTEX_PRIVATE_FLAG, INT32_MAX, NULL, NULL, 0);
#else
    (void)addr;
#endif
}

int atom_wal_pin_thread(int cpu_core, uint32_t worker_id) {
    tls_tlab.worker_id = worker_id % MAX_WORKERS;
#ifdef __linux__
    cpu_set_t set;
    CPU_ZERO(&set);
    CPU_SET(cpu_core, &set);
    if (sched_setaffinity(0, sizeof(set), &set) < 0) return -errno;
#endif
    (void)cpu_core;
    return 0;
}
static int open_next_cold_segment(AtomWal *wal) {
    if (wal->cold_fd > 0) {
        fsync(wal->cold_fd);
        close(wal->cold_fd);
    }
    wal->segment_index++;
    wal->segment_atoms_written = 0;

    char path[512];
    snprintf(path, sizeof(path), "%s/atoms_%08llu.wal",
             wal->cold_dir, (unsigned long long)wal->segment_index);

    int fd = open(path, O_RDWR | O_CREAT | O_TRUNC, 0644);
    if (fd < 0) return -errno;
#ifdef __linux__
    fallocate(fd, 0, 0, (off_t)(wal->ctrl->segment_max_atoms * sizeof(Atom)));
#endif
    wal->cold_fd = fd;
    return 0;
}

int atom_wal_open(AtomWal *wal, const char *hot_path, const char *cold_dir,
                  uint64_t ring_atom_cap_pow2, uint64_t segment_max_atoms, int numa_node) {
    memset(wal, 0, sizeof(*wal));
    if (ring_atom_cap_pow2 < 4096 || (ring_atom_cap_pow2 & (ring_atom_cap_pow2 - 1)) != 0) return -EINVAL;

    wal->dma_latency_fd = open("/dev/cpu_dma_latency", O_WRONLY);
    if (wal->dma_latency_fd >= 0) {
        int32_t zero = 0;
        if (write(wal->dma_latency_fd, &zero, sizeof(zero)) < 0) {
            close(wal->dma_latency_fd);
            wal->dma_latency_fd = -1;
        }
    }

    mkdir(cold_dir, 0755);
    strncpy(wal->cold_dir, cold_dir, sizeof(wal->cold_dir) - 1);

    size_t ctrl_bytes = align4k(sizeof(AtomRingControl));
    size_t ring_bytes = ring_atom_cap_pow2 * sizeof(Atom);
    size_t total_size = ctrl_bytes + ring_bytes;

    int hot_fd = open(hot_path, O_RDWR | O_CREAT | O_TRUNC, 0644);
    if (hot_fd < 0) return -errno;
    if (ftruncate(hot_fd, (off_t)total_size) < 0) { close(hot_fd); return -errno; }

    int flags = MAP_SHARED;
#ifdef MAP_POPULATE
    flags |= MAP_POPULATE;
#endif
    uint8_t *base = mmap(NULL, total_size, PROT_READ | PROT_WRITE, flags, hot_fd, 0);
#ifdef MADV_HUGEPAGE
    if (base != MAP_FAILED) madvise(base, total_size, MADV_HUGEPAGE);
#endif
    if (base == MAP_FAILED) { close(hot_fd); return -errno; }

#ifdef __linux__
    if (numa_node >= 0 && numa_node < 64) {
        unsigned long nodemask = 1UL << numa_node;
        syscall(SYS_mbind, base, total_size, MPOL_BIND, &nodemask, 64, MPOL_MF_STRICT | MPOL_MF_MOVE);
    }
#endif
#ifdef MADV_HUGEPAGE
    madvise(base, total_size, MADV_HUGEPAGE);
#endif
    mlock(base, total_size);

    wal->hot_fd = hot_fd;
    wal->mmap_base = base;
    wal->mmap_total_size = total_size;
    wal->ctrl = (AtomRingControl *)base;
    wal->ring_atoms = (Atom *)(base + ctrl_bytes);
    wal->ring_mask = ring_atom_cap_pow2 - 1;
    wal->ring_shift = (uint32_t)__builtin_ctzll(ring_atom_cap_pow2);
    wal->chain_crc = 0x12345678U;

    memset(wal->ctrl, 0, sizeof(AtomRingControl));
    wal->ctrl->magic = ATOM_MAGIC;
    wal->ctrl->version = 1;
    wal->ctrl->ring_atom_cap = ring_atom_cap_pow2;
    wal->ctrl->segment_max_atoms = segment_max_atoms;
    wal->ctrl->tsc_hz = calibrate_tsc_hz();

    return open_next_cold_segment(wal);
}

static int reserve_atom_tlab(AtomWal *wal, uint64_t count_needed) {
    uint64_t grant = (count_needed > TLAB_ATOM_COUNT) ? count_needed : TLAB_ATOM_COUNT;
    uint64_t cap = wal->ctrl->ring_atom_cap;
    if (grant > cap / 4) return -EMSGSIZE;

    WorkerMetrics *wm = &wal->ctrl->metrics[tls_tlab.worker_id];
    int spin = 0;

    for (;;) {
        uint64_t w = atomic_load_explicit(&wal->ctrl->write_idx, memory_order_relaxed);
        uint64_t f = atomic_load_explicit(&wal->ctrl->flushed_idx, memory_order_acquire);

        if ((w - f) + grant > cap) {
            wm->ring_stalls++;
            if (spin < 2000) {
#if defined(__x86_64__)
                _mm_pause();
#endif
                spin++;
                continue;
            }
            atomic_store_explicit(&wal->ctrl->ring_full_futex, 1, memory_order_release);
            f = atomic_load_explicit(&wal->ctrl->flushed_idx, memory_order_acquire);
            if ((w - f) + grant > cap) futex_wait(&wal->ctrl->ring_full_futex, 1);
            spin = 0;
            continue;
        }

        if (atomic_compare_exchange_weak_explicit(
                &wal->ctrl->write_idx, &w, w + grant,
                memory_order_acq_rel, memory_order_relaxed)) {
            tls_tlab.bound_wal = wal;
            tls_tlab.cur_idx = w;
            tls_tlab.end_idx = w + grant;
            if (tls_tlab.local_crc == 0) tls_tlab.local_crc = wal->chain_crc;
            return 0;
        }
    }
}

int64_t atom_wal_append_batch(AtomWal *wal, Atom *batch, uint32_t count) {
    WorkerMetrics *wm = &wal->ctrl->metrics[tls_tlab.worker_id];
    uint64_t now = atom_wal_now_tsc();
    uint32_t committed = 0;

    for (uint32_t i = 0; i < count; i++) {
        Atom *in = &batch[i];
        if (in->deadline_tsc != 0 && now > in->deadline_tsc && (in->valence_mask & VALENCE_FUSE_SHED)) {
            wm->atoms_shed++;
            continue;
        }

        if (__builtin_expect(tls_tlab.bound_wal != wal || tls_tlab.cur_idx >= tls_tlab.end_idx, 0)) {
            if (reserve_atom_tlab(wal, count - i) < 0) return -ENOSPC;
        }

        uint64_t idx = tls_tlab.cur_idx++;
        Atom *dst = &wal->ring_atoms[idx & wal->ring_mask];
        dst->magic           = ATOM_MAGIC;
        dst->species         = in->species;
        dst->valence_mask    = in->valence_mask;
        dst->seq_id          = idx + 1;
        dst->hlc_physical_ns = now;
        dst->deadline_tsc    = in->deadline_tsc;
        dst->wrap_epoch      = (uint32_t)(idx >> wal->ring_shift) + 1U;
        dst->prev_crc32c     = tls_tlab.local_crc;
        memcpy(dst->body, in->body, sizeof(dst->body));

        uint32_t crc = compute_atom_crc60(dst);
        tls_tlab.local_crc = crc;
        atomic_store_explicit(&dst->crc32c, crc, memory_order_release);

        wm->atoms_written++;
        committed++;
    }
    return (int64_t)committed;
}

int64_t atom_wal_drain_batch(AtomWal *wal, uint64_t min_batch_atoms) {
    uint64_t flushed = atomic_load_explicit(&wal->ctrl->flushed_idx, memory_order_relaxed);
    uint64_t written = atomic_load_explicit(&wal->ctrl->write_idx, memory_order_acquire);

    if (written <= flushed || (written - flushed) < min_batch_atoms) return 0;

    uint64_t scan = flushed;
    uint32_t latest_crc = wal->chain_crc;

    while (scan < written) {
        Atom *a = &wal->ring_atoms[scan & wal->ring_mask];
        uint32_t expected_epoch = (uint32_t)(scan >> wal->ring_shift) + 1U;
        if (a->magic != ATOM_MAGIC || a->wrap_epoch != expected_epoch) break;

        uint32_t crc = atomic_load_explicit(&a->crc32c, memory_order_acquire);
        if (crc == 0) break;

        latest_crc = crc;
        scan++;
    }

    if (scan <= flushed) return 0;

    if (wal->segment_atoms_written >= wal->ctrl->segment_max_atoms) {
        if (open_next_cold_segment(wal) < 0) return -EIO;
    }

    uint64_t atom_count = scan - flushed;
    size_t total_bytes = (size_t)(atom_count * sizeof(Atom));
    uint64_t start_slot = flushed & wal->ring_mask;
    uint64_t cap = wal->ctrl->ring_atom_cap;

    ssize_t n = 0;
    if (start_slot + atom_count <= cap) {
        n = write(wal->cold_fd, &wal->ring_atoms[start_slot], total_bytes);
    } else {
        uint64_t first_atoms = cap - start_slot;
        uint64_t second_atoms = atom_count - first_atoms;
        struct iovec iov[2] = {
            { .iov_base = &wal->ring_atoms[start_slot], .iov_len = first_atoms * sizeof(Atom) },
            { .iov_base = &wal->ring_atoms[0],          .iov_len = second_atoms * sizeof(Atom) }
        };
        n = writev(wal->cold_fd, iov, 2);
    }

    if (n < 0) return -errno;

    uint64_t drained_atoms = (uint64_t)n / sizeof(Atom);
    wal->segment_atoms_written += drained_atoms;
    wal->chain_crc = latest_crc;
    atomic_store_explicit(&wal->ctrl->flushed_idx, flushed + drained_atoms, memory_order_release);

    if (atomic_exchange_explicit(&wal->ctrl->ring_full_futex, 0, memory_order_acq_rel) == 1) {
        futex_wake_all(&wal->ctrl->ring_full_futex);
    }
    return (int64_t)drained_atoms;
}
int64_t atom_wal_verify_segment(const char *segment_path, uint32_t initial_crc,
                                uint32_t *out_final_crc, uint64_t *out_atoms) {
    int fd = open(segment_path, O_RDONLY);
    if (fd < 0) return -errno;

    struct stat st;
    if (fstat(fd, &st) < 0 || st.st_size == 0) { close(fd); return -EINVAL; }

    size_t sz = (size_t)st.st_size;
    uint8_t *base = mmap(NULL, sz, PROT_READ, MAP_PRIVATE, fd, 0);
    if (base == MAP_FAILED) { close(fd); return -errno; }

    uint64_t max_slots = sz / sizeof(Atom);
    const Atom *atoms = (const Atom *)base;
    uint64_t valid = 0;
    uint32_t rolling = initial_crc;
    uint32_t last_epoch = 0;

    for (uint64_t i = 0; i < max_slots; i++) {
        const Atom *a = &atoms[i];
        if (a->magic != ATOM_MAGIC) break;
        if (a->wrap_epoch < last_epoch) { munmap(base, sz); close(fd); return -EILSEQ; }
        uint32_t expected = compute_atom_crc60(a);
        uint32_t actual = atomic_load_explicit(&a->crc32c, memory_order_relaxed);
        if (expected != actual) { munmap(base, sz); close(fd); return -EBADMSG; }
        rolling = actual;
        last_epoch = a->wrap_epoch;
        valid++;
    }

    munmap(base, sz);
    close(fd);
    if (out_final_crc) *out_final_crc = rolling;
    if (out_atoms) *out_atoms = valid;
    return (int64_t)valid;
}

void atom_wal_close(AtomWal *wal) {
    if (wal->mmap_base) {
        while (atom_wal_drain_batch(wal, 1) > 0) {}
        if (wal->cold_fd > 0) { fsync(wal->cold_fd); close(wal->cold_fd); }
        munlock(wal->mmap_base, wal->mmap_total_size);
        munmap(wal->mmap_base, wal->mmap_total_size);
    }
    if (wal->hot_fd > 0) close(wal->hot_fd);
    if (wal->dma_latency_fd >= 0) close(wal->dma_latency_fd);
}
int64_t atom_wal_read_range(const AtomWal *wal, uint64_t start_seq, Atom *out_buf, uint32_t max_count) {
    if (!wal || !out_buf || start_seq == 0 || max_count == 0) return -EINVAL;
    uint64_t start_idx = start_seq - 1;
    uint64_t written = atomic_load_explicit(&wal->ctrl->write_idx, memory_order_acquire);
    uint64_t cap = wal->ctrl->ring_atom_cap;

    // Check if requested sequence has already been overwritten by a newer ring lap
    if (written > cap && start_idx < (written - cap)) return -ERANGE;

    uint32_t copied = 0;
    for (uint32_t i = 0; i < max_count; i++) {
        uint64_t idx = start_idx + i;
        if (idx >= written) break;

        const Atom *src = &wal->ring_atoms[idx & wal->ring_mask];
        uint32_t expected_epoch = (uint32_t)(idx >> wal->ring_shift) + 1U;
        uint32_t crc = atomic_load_explicit(&src->crc32c, memory_order_acquire);

        if (src->magic != ATOM_MAGIC || src->wrap_epoch != expected_epoch || crc == 0) {
            break;
        }
        memcpy(&out_buf[copied], src, sizeof(Atom));
        copied++;
    }
    return (int64_t)copied;
}

// Scans a segment after SIGKILL / power loss, truncates any torn/corrupt tail, and returns valid Atom count.
int64_t atom_wal_recover_segment(const char *segment_path, uint64_t *out_valid_atoms) {
    int fd = open(segment_path, O_RDWR);
    if (fd < 0) return -errno;

    struct stat st;
    if (fstat(fd, &st) < 0) { close(fd); return -errno; }
    if (st.st_size == 0) {
        close(fd);
        if (out_valid_atoms) *out_valid_atoms = 0;
        return 0;
    }

    size_t sz = (size_t)st.st_size;
    uint8_t *base = mmap(NULL, sz, PROT_READ, MAP_PRIVATE, fd, 0);
    if (base == MAP_FAILED) { close(fd); return -errno; }

    uint64_t max_slots = sz / sizeof(Atom);
    const Atom *atoms = (const Atom *)base;
    uint64_t valid = 0;
    uint32_t last_epoch = 0;

    for (uint64_t i = 0; i < max_slots; i++) {
        const Atom *a = &atoms[i];
        if (a->magic != ATOM_MAGIC) break;
        if (a->wrap_epoch < last_epoch) break;

        uint32_t actual = atomic_load_explicit(&a->crc32c, memory_order_relaxed);
        if (actual == 0 || compute_atom_crc60(a) != actual) {
            break; // Torn sector or unsealed tail found — truncate here
        }
        last_epoch = a->wrap_epoch;
        valid++;
    }

    munmap(base, sz);

    // Truncate file to exact valid boundary so future appends never read torn bytes
    off_t clean_bytes = (off_t)(valid * sizeof(Atom));
    if (ftruncate(fd, clean_bytes) < 0) {
        close(fd);
        return -errno;
    }
    fsync(fd);
    close(fd);

    if (out_valid_atoms) *out_valid_atoms = valid;
    return (int64_t)valid;
}

static int open_next_cold_segment_direct(AtomWal *wal) {
    if (wal->cold_fd > 0) {
        fdatasync(wal->cold_fd);
        close(wal->cold_fd);
    }
    wal->segment_index++;
    wal->segment_atoms_written = 0;

    char path[512];
    snprintf(path, sizeof(path), "%s/atoms_%08llu.wal",
             wal->cold_dir, (unsigned long long)wal->segment_index);

    int flags = O_RDWR | O_CREAT | O_TRUNC;
#ifdef O_DIRECT
    flags |= O_DIRECT;
#endif
    int fd = open(path, flags, 0644);
    if (fd < 0 && errno == EINVAL) {
        // Fallback if /tmp or tmpfs does not support O_DIRECT
        fd = open(path, O_RDWR | O_CREAT | O_TRUNC, 0644);
    }
    if (fd < 0) return -errno;
#ifdef __linux__
    fallocate(fd, 0, 0, (off_t)(wal->ctrl->segment_max_atoms * sizeof(Atom)));
#endif
    wal->cold_fd = fd;
    return 0;
}

int atom_wal_open_direct(AtomWal *wal, const char *hot_path, const char *cold_dir,
                         uint64_t ring_atom_cap_pow2, uint64_t segment_max_atoms, int numa_node) {
    int rc = atom_wal_open(wal, hot_path, cold_dir, ring_atom_cap_pow2, segment_max_atoms, numa_node);
    if (rc < 0) return rc;
    // Re-open initial segment with O_DIRECT DMA bypass
    wal->segment_index = 0;
    return open_next_cold_segment_direct(wal);
}

// Drains exact 4096-byte (64-Atom) sector-aligned blocks directly from mmap ring to NVMe via O_DIRECT.
int64_t atom_wal_drain_direct(AtomWal *wal, uint64_t min_batch_atoms) {
    uint64_t flushed = atomic_load_explicit(&wal->ctrl->flushed_idx, memory_order_relaxed);
    uint64_t written = atomic_load_explicit(&wal->ctrl->write_idx, memory_order_acquire);

    if (written <= flushed || (written - flushed) < min_batch_atoms) return 0;

    uint64_t scan = flushed;
    uint32_t latest_crc = wal->chain_crc;

    while (scan < written) {
        Atom *a = &wal->ring_atoms[scan & wal->ring_mask];
        uint32_t expected_epoch = (uint32_t)(scan >> wal->ring_shift) + 1U;
        if (a->magic != ATOM_MAGIC || a->wrap_epoch != expected_epoch) break;
        uint32_t crc = atomic_load_explicit(&a->crc32c, memory_order_acquire);
        if (crc == 0) break;
        latest_crc = crc;
        scan++;
    }

    // Align batch to exact 64-Atom (4096-byte) physical NVMe block boundary
    uint64_t raw_count = scan - flushed;
    uint64_t aligned_count = raw_count & ~63ULL;
    if (aligned_count == 0) return 0;

    // Recompute exact latest_crc at aligned boundary
    latest_crc = atomic_load_explicit(
        &wal->ring_atoms[(flushed + aligned_count - 1) & wal->ring_mask].crc32c,
        memory_order_acquire);

    if (wal->segment_atoms_written >= wal->ctrl->segment_max_atoms) {
        if (open_next_cold_segment_direct(wal) < 0) return -EIO;
    }

    size_t total_bytes = (size_t)(aligned_count * sizeof(Atom));
    uint64_t start_slot = flushed & wal->ring_mask;
    uint64_t cap = wal->ctrl->ring_atom_cap;

    ssize_t n = 0;
    if (start_slot + aligned_count <= cap) {
        n = write(wal->cold_fd, &wal->ring_atoms[start_slot], total_bytes);
    } else {
        uint64_t first_atoms = cap - start_slot;
        uint64_t second_atoms = aligned_count - first_atoms;
        struct iovec iov[2] = {
            { .iov_base = &wal->ring_atoms[start_slot], .iov_len = first_atoms * sizeof(Atom) },
            { .iov_base = &wal->ring_atoms[0],          .iov_len = second_atoms * sizeof(Atom) }
        };
        n = writev(wal->cold_fd, iov, 2);
    }

    if (n < 0) return -errno;

    uint64_t drained_atoms = (uint64_t)n / sizeof(Atom);
    wal->segment_atoms_written += drained_atoms;
    wal->chain_crc = latest_crc;
    atomic_store_explicit(&wal->ctrl->flushed_idx, flushed + drained_atoms, memory_order_release);

    if (atomic_exchange_explicit(&wal->ctrl->ring_full_futex, 0, memory_order_acq_rel) == 1) {
        futex_wake_all(&wal->ctrl->ring_full_futex);
    }
    return (int64_t)drained_atoms;
}

#ifdef __linux__
#include <sys/syscall.h>
#include <linux/io_uring.h>

typedef struct {
    int ring_fd;
    uint32_t *sq_head;
    uint32_t *sq_tail;
    uint32_t *sq_mask;
    uint32_t *sq_array;
    struct io_uring_sqe *sqes;
    uint32_t *cq_head;
    uint32_t *cq_tail;
    uint32_t *cq_mask;
    struct io_uring_cqe *cqes;
    int initialized;
} RawIoUring;

static RawIoUring g_uring = { .ring_fd = -1, .initialized = 0 };

static int ensure_raw_iouring(void) {
    if (g_uring.initialized) return (g_uring.ring_fd >= 0) ? 0 : -ENOSYS;
    g_uring.initialized = 1;

    struct io_uring_params p;
    memset(&p, 0, sizeof(p));
    int fd = (int)syscall(__NR_io_uring_setup, 64, &p);
    if (fd < 0) return -errno;

    size_t sq_sz = p.sq_off.array + p.sq_entries * sizeof(uint32_t);
    size_t cq_sz = p.cq_off.cqes + p.cq_entries * sizeof(struct io_uring_cqe);
    void *sq_ptr = mmap(NULL, sq_sz, PROT_READ | PROT_WRITE, MAP_SHARED | MAP_POPULATE, fd, IORING_OFF_SQ_RING);
    void *cq_ptr = mmap(NULL, cq_sz, PROT_READ | PROT_WRITE, MAP_SHARED | MAP_POPULATE, fd, IORING_OFF_CQ_RING);
    struct io_uring_sqe *sqes = mmap(NULL, p.sq_entries * sizeof(struct io_uring_sqe),
                                     PROT_READ | PROT_WRITE, MAP_SHARED | MAP_POPULATE, fd, IORING_OFF_SQES);

    if (sq_ptr == MAP_FAILED || cq_ptr == MAP_FAILED || sqes == MAP_FAILED) {
        close(fd);
        return -ENOMEM;
    }

    g_uring.ring_fd  = fd;
    g_uring.sq_head  = (uint32_t *)((uint8_t *)sq_ptr + p.sq_off.head);
    g_uring.sq_tail  = (uint32_t *)((uint8_t *)sq_ptr + p.sq_off.tail);
    g_uring.sq_mask  = (uint32_t *)((uint8_t *)sq_ptr + p.sq_off.ring_mask);
    g_uring.sq_array = (uint32_t *)((uint8_t *)sq_ptr + p.sq_off.array);
    g_uring.sqes     = sqes;
    g_uring.cq_head  = (uint32_t *)((uint8_t *)cq_ptr + p.cq_off.head);
    g_uring.cq_tail  = (uint32_t *)((uint8_t *)cq_ptr + p.cq_off.tail);
    g_uring.cq_mask  = (uint32_t *)((uint8_t *)cq_ptr + p.cq_off.ring_mask);
    g_uring.cqes     = (struct io_uring_cqe *)((uint8_t *)cq_ptr + p.cq_off.cqes);
    return 0;
}

// Submits up to 16 parallel 64KB O_DIRECT NVMe write SQEs in a SINGLE io_uring_enter syscall!
int64_t atom_wal_drain_iouring(AtomWal *wal, uint64_t min_batch_atoms) {
    if (ensure_raw_iouring() < 0) {
        return atom_wal_drain_direct(wal, min_batch_atoms);
    }

    uint64_t flushed = atomic_load_explicit(&wal->ctrl->flushed_idx, memory_order_relaxed);
    uint64_t written = atomic_load_explicit(&wal->ctrl->write_idx, memory_order_acquire);
    if (written <= flushed || (written - flushed) < min_batch_atoms) return 0;

    uint64_t scan = flushed;
    while (scan < written && (scan - flushed) < 16384) { // Up to 1 MB (16 x 64KB SQEs) per ring submission
        Atom *a = &wal->ring_atoms[scan & wal->ring_mask];
        uint32_t expected_epoch = (uint32_t)(scan >> wal->ring_shift) + 1U;
        if (a->magic != ATOM_MAGIC || a->wrap_epoch != expected_epoch) break;
        if (atomic_load_explicit(&a->crc32c, memory_order_acquire) == 0) break;
        scan++;
    }

    uint64_t aligned_count = (scan - flushed) & ~63ULL;
    if (aligned_count == 0) return 0;

    if (wal->segment_atoms_written >= wal->ctrl->segment_max_atoms) {
        if (open_next_cold_segment_direct(wal) < 0) return -EIO;
    }

    uint32_t latest_crc = atomic_load_explicit(
        &wal->ring_atoms[(flushed + aligned_count - 1) & wal->ring_mask].crc32c,
        memory_order_acquire);

    // Slice aligned_count into parallel 1024-Atom (64KB) SQEs for deep NVMe queue depth
    uint32_t submitted = 0;
    uint64_t offset_atoms = 0;
    uint64_t file_offset = wal->segment_atoms_written * sizeof(Atom);
    uint64_t cap = wal->ctrl->ring_atom_cap;

    uint32_t tail = *g_uring.sq_tail;
    uint32_t mask = *g_uring.sq_mask;

    while (offset_atoms < aligned_count && submitted < 16) {
        uint64_t slot = (flushed + offset_atoms) & wal->ring_mask;
        uint64_t chunk_atoms = aligned_count - offset_atoms;
        if (chunk_atoms > 1024) chunk_atoms = 1024;
        if (slot + chunk_atoms > cap) chunk_atoms = cap - slot;

        uint32_t sq_idx = tail & mask;
        struct io_uring_sqe *sqe = &g_uring.sqes[sq_idx];
        memset(sqe, 0, sizeof(*sqe));
        sqe->opcode = IORING_OP_WRITE;
        if (syscall(__NR_io_uring_register, g_uring.ring_fd, IORING_REGISTER_FILES, &wal->cold_fd, 1) == 0) {
            sqe->flags |= IOSQE_FIXED_FILE;
            sqe->fd     = 0;
        } else {
            sqe->fd     = wal->cold_fd;
        }
        sqe->off    = file_offset + (offset_atoms * sizeof(Atom));
        sqe->addr   = (uint64_t)(uintptr_t)&wal->ring_atoms[slot];
        sqe->len    = (uint32_t)(chunk_atoms * sizeof(Atom));
        sqe->user_data = chunk_atoms;

        g_uring.sq_array[sq_idx] = sq_idx;
        tail++;
        submitted++;
        offset_atoms += chunk_atoms;
    }

    // Chain hardware IORING_OP_FSYNC onto the final write SQE via IOSQE_IO_LINK (1 syscall total)
    if (submitted > 0) {
        uint32_t last_sq = (tail - 1) & mask;
        g_uring.sqes[last_sq].flags |= IOSQE_IO_LINK;

        uint32_t fsync_idx = tail & mask;
        struct io_uring_sqe *fsq = &g_uring.sqes[fsync_idx];
        memset(fsq, 0, sizeof(*fsq));
        fsq->opcode      = IORING_OP_FSYNC;
        fsq->fd          = wal->cold_fd;
        fsq->fsync_flags = IORING_FSYNC_DATASYNC;
        fsq->user_data   = 0;
        g_uring.sq_array[fsync_idx] = fsync_idx;
        tail++;
        submitted++;
    }

    atomic_store_explicit((_Atomic uint32_t *)g_uring.sq_tail, tail, memory_order_release);
    int ret = (int)syscall(__NR_io_uring_enter, g_uring.ring_fd, submitted, submitted, IORING_ENTER_GETEVENTS, NULL, 0);
    if (ret < 0) return -errno;

    uint64_t total_drained = 0;
    uint32_t cq_head = *g_uring.cq_head;
    uint32_t cq_mask = *g_uring.cq_mask;
    for (uint32_t i = 0; i < submitted; i++) {
        struct io_uring_cqe *cqe = &g_uring.cqes[cq_head & cq_mask];
        if (cqe->res > 0) {
            total_drained += (uint64_t)cqe->res / sizeof(Atom);
        }
        cq_head++;
    }
    atomic_store_explicit((_Atomic uint32_t *)g_uring.cq_head, cq_head, memory_order_release);
    syscall(__NR_io_uring_register, g_uring.ring_fd, IORING_UNREGISTER_FILES, NULL, 0);

    wal->segment_atoms_written += total_drained;
    wal->chain_crc = latest_crc;
    atomic_store_explicit(&wal->ctrl->flushed_idx, flushed + total_drained, memory_order_release);

    if (atomic_exchange_explicit(&wal->ctrl->ring_full_futex, 0, memory_order_acq_rel) == 1) {
        futex_wake_all(&wal->ctrl->ring_full_futex);
    }
    return (int64_t)total_drained;
}
#else
int64_t atom_wal_drain_iouring(AtomWal *wal, uint64_t min_batch_atoms) {
    return atom_wal_drain_direct(wal, min_batch_atoms);
}
#endif
