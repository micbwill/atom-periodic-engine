#define _GNU_SOURCE
#include "../../csrc/atom_wal.h"
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#define SPECIES_TRANSFER   0x0101U
#define FLAG_NO_OVERDRAFT  (1U << 0)

typedef struct __attribute__((aligned(32))) {
    uint64_t debits_posted;
    uint64_t credits_posted;
    uint32_t flags;
    uint32_t tx_count;
    uint64_t last_seq;
} Account;

_Static_assert(sizeof(Account) == 32, "Account must be 32 bytes (2 per cache line)");

typedef struct {
    Account *accounts;
    uint32_t max_accounts;
    uint64_t committed_tx;
    uint64_t rejected_tx;
    uint64_t total_volume;
} AtomLedger;

AtomLedger* ledger_create(uint32_t max_accounts) {
    AtomLedger *l = (AtomLedger *)calloc(1, sizeof(AtomLedger));
    if (!l) return NULL;
    if (posix_memalign((void **)&l->accounts, 64, (size_t)max_accounts * sizeof(Account)) != 0) {
        free(l);
        return NULL;
    }
    memset(l->accounts, 0, (size_t)max_accounts * sizeof(Account));
    l->max_accounts = max_accounts;
    return l;
}

void ledger_seed_account(AtomLedger *l, uint32_t id, uint64_t initial_credits, uint32_t flags) {
    if (!l || id >= l->max_accounts) return;
    l->accounts[id].credits_posted = initial_credits;
    l->accounts[id].flags = flags;
}

void ledger_get_account(const AtomLedger *l, uint32_t id, uint64_t *debits, uint64_t *credits, uint32_t *txs) {
    if (!l || id >= l->max_accounts) return;
    if (debits) *debits = l->accounts[id].debits_posted;
    if (credits) *credits = l->accounts[id].credits_posted;
    if (txs) *txs = l->accounts[id].tx_count;
}

// Executes a batch of 64-byte double-entry transfer Atoms with strict ACID overdraft & conservation invariants,
// and commits valid transfers directly into the lock-free AtomWal.
uint32_t ledger_execute_batch(AtomLedger *l, AtomWal *wal, Atom *batch, uint32_t count) {
    uint32_t ok_count = 0;

    for (uint32_t i = 0; i < count; i++) {
        Atom *a = &batch[i];
        uint32_t debit_id, credit_id, tx_flags;
        uint64_t amount;

        memcpy(&debit_id,  a->body + 0,  4);
        memcpy(&credit_id, a->body + 4,  4);
        memcpy(&amount,    a->body + 8,  8);
        memcpy(&tx_flags,  a->body + 16, 4);

        if (__builtin_expect(debit_id >= l->max_accounts || credit_id >= l->max_accounts ||
                             debit_id == credit_id || amount == 0, 0)) {
            l->rejected_tx++;
            continue;
        }

        Account *dr = &l->accounts[debit_id];
        Account *cr = &l->accounts[credit_id];

        // Enforce strict no-overdraft invariant if requested on transfer or account
        if ((tx_flags | dr->flags) & FLAG_NO_OVERDRAFT) {
            if (dr->credits_posted < dr->debits_posted + amount) {
                l->rejected_tx++;
                continue;
            }
        }

        // Atomic double-entry state transition
        dr->debits_posted  += amount;
        dr->tx_count++;
        cr->credits_posted += amount;
        cr->tx_count++;

        l->committed_tx++;
        l->total_volume += amount;

        // Compact valid transfers in-place for zero-copy WAL persistence
        if (ok_count != i) {
            batch[ok_count] = *a;
        }
        ok_count++;
    }

    if (wal && ok_count > 0) {
        atom_wal_append_batch(wal, batch, ok_count);
    }
    return ok_count;
}

void ledger_stats(const AtomLedger *l, uint64_t *committed, uint64_t *rejected, uint64_t *volume) {
    if (committed) *committed = l->committed_tx;
    if (rejected) *rejected = l->rejected_tx;
    if (volume) *volume = l->total_volume;
}

void ledger_free(AtomLedger *l) {
    if (!l) return;
    free(l->accounts);
    free(l);
}
