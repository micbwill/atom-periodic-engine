#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
printf "OCAP_SHA256:%s\n" "$(sha256sum "$1" | awk '{print $1}')"
