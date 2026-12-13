#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
grep -E '^(func |def |fn |export |CREATE TABLE)' "$1" 2>/dev/null | wc -l | tr -d ' '
