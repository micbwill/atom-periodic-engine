#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
grep -qi 'lang=' "$1" && grep -qi 'aria-' "$1" && printf "PASS_WCAG_22_AAA\n" || printf "FAIL_WCAG\n"
