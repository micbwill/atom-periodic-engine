# Security & Cryptographic Threat Model

## 1. Integrity vs. Authenticity Boundaries
- **Hardware Integrity (`CRC32C`):** Every 64-byte `Atom` seals its header, `wrap_epoch`, `prev_crc32c` chain link, and payload with hardware-accelerated Castagnoli `CRC32C` (`SSE4.2` / `ARMv8`). This detects NAND bit-rot, torn sectors, and misdirected writes, **not** adversarial tampering.
- **Byzantine Authenticity (`SipHash-2-4`):** East-West federation (`pkg/consensus`, `pkg/federation`) and compliance exports (`pkg/export`) authenticate every `Atom` using a keyed 64-bit `SipHash-2-4` MAC (`pkg/crypto`). Unauthenticated frames are dropped prior to state mutation.

## 2. Key Management Guidance
- Rotate the 128-bit `(k0, k1)` `SipHash-2-4` cluster keys out-of-band via hardware security modules (HSM) or KMS before deploying across untrusted networks.
- Do not reuse static example keys (`0x9E3779B97F4A7C15...`) in production environments.

## 3. Reporting Vulnerabilities
Please report memory-safety, ABI alignment, or cryptographic issues via GitHub Security Advisories on `micbwill/atom-periodic-engine`.
