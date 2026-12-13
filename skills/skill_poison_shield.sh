#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
grep -qE '(rm -rf /|eval \$|curl .*\|.*sh)' "$1" 2>/dev/null && printf "POISON_DETECTED\n" || printf "CLEAN_PAYLOAD\n"
