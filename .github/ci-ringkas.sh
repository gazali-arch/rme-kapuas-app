#!/usr/bin/env bash
# Menjalankan perintah; jika gagal, ringkasan keluarannya dimunculkan sebagai anotasi galat agar terbaca tanpa membuka log.
set -uo pipefail
out=$(mktemp)
if "$@" >"$out" 2>&1; then cat "$out"; exit 0; fi
cat "$out"
echo "::error title=Gagal: $1 $2::$(tail -n 25 "$out" | tr '\n' ' ' | cut -c1-1800)"
exit 1
