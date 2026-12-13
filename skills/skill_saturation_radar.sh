#!/usr/bin/env sh
set -eu
DB="/home/unbuntu/atom-periodic-engine/mem/omni.db"
ACTIVE_TYPES=$(sqlite3 "$DB" "SELECT COUNT(DISTINCT code_type) FROM merkle_atoms WHERE status='ACTIVE';")
printf "DOMAIN_SATURATION:%s/11_CODE_TYPES\n" "$ACTIVE_TYPES"
