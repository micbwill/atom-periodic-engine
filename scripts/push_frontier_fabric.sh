#!/usr/bin/env bash
set -euo pipefail
for remote in origin gitlab codeberg hf; do
  if git remote get-url "$remote" >/dev/null 2>&1; then
    echo "[fabric] Pushing main + tags to $remote..."
    git push "$remote" main --tags
  else
    echo "[fabric] Remote '$remote' not configured yet (skipping)."
  fi
done
