#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
b3sum "$1" | awk '{print $1}'
