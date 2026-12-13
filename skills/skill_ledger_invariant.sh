#!/usr/bin/env sh
set -eu
DB="/home/unbuntu/atom-periodic-engine/mem/omni.db"
CORRUPT=$(sqlite3 "$DB" "SELECT COUNT(*) FROM merkle_atoms WHERE status='CORRUPTED';")
[ "$CORRUPT" -eq 0 ] && printf "LEDGER_INVARIANT_OK\n" || printf "LEDGER_BREACH:%s\n" "$CORRUPT"
