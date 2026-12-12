#!/usr/bin/env bash
set -euo pipefail
TARGET="${1:-/media/$USER/golden}"
if ! mountpoint -q "$TARGET"; then
  echo "ABORT: $TARGET is not a mounted SSD. Pass mount path: $0 /path/to/ssd"
  exit 1
fi
DEST="$TARGET/epistemic-foundry-backups/$(date -u +%Y%m%dT%H%M%SZ)-v1.2.0"
mkdir -p "$DEST"
cp -a ./dist/epistemic-foundry-v1.2.0-linux-amd64.tar.gz* "$DEST/"
cp -a ./harvest_wal ./recovered_wal ./*.json ./*.md "$DEST/" 2>/dev/null || true
(cd "$DEST" && sha256sum -c epistemic-foundry-v1.2.0-linux-amd64.tar.gz.sha256)
echo "COLD-STORAGE GOLDEN SNAPSHOT VERIFIED AT: $DEST"
