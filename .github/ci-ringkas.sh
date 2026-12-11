#!/usr/bin/env bash
# Menjalankan perintah; jika gagal, ringkasan keluarannya dimunculkan sebagai anotasi galat agar terbaca tanpa membuka log.
set -uo pipefail
out=$(mktemp)
if "$@" >"$out" 2>&1; then cat "$out"; exit 0; fi
cat "$out"
if [ "${RINGKAS_HEAD:-}" = "1" ]; then ringkas=$(head -n 30 "$out"); else ringkas=$(tail -n 25 "$out"); fi
echo "::error title=Gagal: $1 $2::$(printf '%s' "$ringkas" | tr '\n' ' ' | cut -c1-1900)"
exit 1
