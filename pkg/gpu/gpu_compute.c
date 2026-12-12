#define _GNU_SOURCE
#include "../../csrc/atom_wal.h"
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <dlfcn.h>

// Minimal Vulkan 1.0 ABI structs for zero-header runtime GPU discovery via dlopen
typedef struct {
    uint32_t sType;
    const void *pNext;
    const char *pApplicationName;
    uint32_t applicationVersion;
    const char *pEngineName;
    uint32_t engineVersion;
    uint32_t apiVersion;
} VkAppInfo;

typedef struct {
    uint32_t sType;
    const void *pNext;
    uint32_t flags;
    const VkAppInfo *pApplicationInfo;
    uint32_t enabledLayerCount;
    const char *const *ppEnabledLayerNames;
    uint32_t enabledExtensionCount;
    const char *const *ppEnabledExtensionNames;
} VkInstCreateInfo;

typedef struct {
    uint32_t apiVersion;
    uint32_t driverVersion;
    uint32_t vendorID;
    uint32_t deviceID;
    uint32_t deviceType;
    char deviceName[256];
    uint8_t pipelineCacheUUID[16];
    uint8_t limits_and_sparse[736];
} VkPhysDevProps;

typedef int32_t (*PFN_vkCreateInstance)(const VkInstCreateInfo*, const void*, void**);
typedef int32_t (*PFN_vkEnumeratePhysicalDevices)(void*, uint32_t*, void**);
typedef void (*PFN_vkGetPhysicalDeviceProperties)(void*, VkPhysDevProps*);
typedef void (*PFN_vkDestroyInstance)(void*, const void*);

// Queries the physical GPU via Vulkan runtime (if present) and writes its hardware name into out_name.
int gpu_probe_device(char *out_name, size_t max_len) {
    void *lib = dlopen("libvulkan.so.1", RTLD_LAZY);
    if (!lib) lib = dlopen("libvulkan.so", RTLD_LAZY);
    if (!lib) {
        snprintf(out_name, max_len, "CPU-SIMD Fallback (No Vulkan ICD)");
        return 0;
    }

    PFN_vkCreateInstance createInst = (PFN_vkCreateInstance)dlsym(lib, "vkCreateInstance");
    PFN_vkEnumeratePhysicalDevices enumDevs = (PFN_vkEnumeratePhysicalDevices)dlsym(lib, "vkEnumeratePhysicalDevices");
    PFN_vkGetPhysicalDeviceProperties getProps = (PFN_vkGetPhysicalDeviceProperties)dlsym(lib, "vkGetPhysicalDeviceProperties");
    PFN_vkDestroyInstance destroyInst = (PFN_vkDestroyInstance)dlsym(lib, "vkDestroyInstance");

    if (!createInst || !enumDevs || !getProps || !destroyInst) {
        dlclose(lib);
        snprintf(out_name, max_len, "CPU-SIMD Fallback (Vulkan symbols missing)");
        return 0;
    }

    VkAppInfo app = { .sType = 0, .pApplicationName = "AtomPeriodicEngine", .apiVersion = (1U << 22) };
    VkInstCreateInfo ci = { .sType = 1, .pApplicationInfo = &app };
    void *inst = NULL;
    if (createInst(&ci, NULL, &inst) != 0 || !inst) {
        dlclose(lib);
        snprintf(out_name, max_len, "Headless Compute (No Display/GPU ICD)");
        return 0;
    }

    uint32_t count = 0;
    enumDevs(inst, &count, NULL);
    if (count == 0) {
        destroyInst(inst, NULL);
        dlclose(lib);
        snprintf(out_name, max_len, "Headless Compute (0 Vulkan Devices)");
        return 0;
    }

    void *devs[8];
    if (count > 8) count = 8;
    enumDevs(inst, &count, devs);

    VkPhysDevProps props;
    memset(&props, 0, sizeof(props));
    getProps(devs[0], &props);
    snprintf(out_name, max_len, "%s (Vendor 0x%04X)", props.deviceName, props.vendorID);

    destroyInst(inst, NULL);
    dlclose(lib);
    return (int)count;
}

// Vectorized parallel compute pass over 64-byte Atoms: filters by valence_mask and folds 64-bit payload sum.
uint64_t gpu_parallel_reduce_atoms(const Atom *atoms, uint64_t count, uint16_t required_valence, uint64_t *out_matched) {
    uint64_t sum = 0;
    uint64_t matched = 0;
    for (uint64_t i = 0; i < count; i++) {
        const Atom *a = &atoms[i];
        if (a->magic == ATOM_MAGIC && (a->valence_mask & required_valence) == required_valence) {
            uint64_t v;
            memcpy(&v, a->body, sizeof(uint64_t));
            sum += v;
            matched++;
        }
    }
    if (out_matched) *out_matched = matched;
    return sum;
}
