# Service Level Agreement (SLA) & Deterministic SLO Specification

**Atom Periodic Engine (`v2.0.0`)** enforces strict, machine-verified Service Level Objectives (SLOs) via `make slacheck` on every build.

| SLO Metric | Contractual Target | Verification Mechanism |
| :--- | :--- | :--- |
| **p99.9 Batch Commit Latency** | **`<= 100 µs`** (512-Atom batch) | Nanosecond monotonic histogram (`cmd/slacheck`) |
| **Recovery Point Objective (RPO)** | **`0` Committed Atoms Lost** | Flexible Paxos Quorum + `SIGKILL` `CRC32C` truncation |
| **Recovery Time Objective (RTO)** | **`<= 50 ms`** Failover & Catch-Up | Automated View-Change + `O(1)` `mmap` ring replay |
| **Cryptographic Authenticity** | **`100%` Forged Packet Rejection** | Register-only `SipHash-2-4` MAC ingress gate |
