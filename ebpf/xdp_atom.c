#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/ip.h>
#include <linux/udp.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>

#define ATOM_PORT  9410
#define ATOM_MAGIC 0x41544F4DU

struct atom_wire {
    __u32 magic;
    __u16 species;
    __u16 valence_mask;
    __u64 seq_id;
    __u64 hlc_physical_ns;
    __u64 deadline_tsc;
    __u32 wrap_epoch;
    __u32 prev_crc32c;
    __u8  body[20];
    __u32 crc32c;
} __attribute__((packed));

struct {
    __uint(type, BPF_MAP_TYPE_ARRAY);
    __uint(max_entries, 1);
    __type(key, __u32);
    __type(value, __u32);
} fuse_state_map SEC(".maps");

SEC("xdp")
int xdp_atom_ingress(struct xdp_md *ctx) {
    void *data_end = (void *)(long)ctx->data_end;
    void *data     = (void *)(long)ctx->data;

    struct ethhdr *eth = data;
    if ((void *)(eth + 1) > data_end) return XDP_PASS;
    if (eth->h_proto != bpf_htons(ETH_P_IP)) return XDP_PASS;

    struct iphdr *ip = (void *)(eth + 1);
    if ((void *)(ip + 1) > data_end) return XDP_PASS;
    if (ip->protocol != IPPROTO_UDP) return XDP_PASS;

    struct udphdr *udp = (void *)ip + (ip->ihl * 4);
    if ((void *)(udp + 1) > data_end) return XDP_PASS;
    if (udp->dest != bpf_htons(ATOM_PORT)) return XDP_PASS;

    struct atom_wire *atom = (void *)(udp + 1);
    if ((void *)(atom + 1) > data_end) return XDP_PASS;
    if (atom->magic != ATOM_MAGIC) return XDP_DROP;

    __u32 key = 0;
    __u32 *fuse = bpf_map_lookup_elem(&fuse_state_map, &key);
    if (fuse && *fuse == 1 && (atom->valence_mask & (1U << 3))) {
        return XDP_DROP;
    }
    return XDP_PASS;
}

char _license[] SEC("license") = "GPL";
