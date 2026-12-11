#!/usr/bin/env bash
# Menjalankan bagian "Up" atau "Down" berkas migrasi goose dengan psql. Dipakai CI untuk memeriksa SQL tanpa goose.
# Pemakaian: db/jalankan-migrasi.sh up|down
set -euo pipefail
arah="${1:?up atau down}"
cd "$(dirname "$0")/migrations"
if [ "$arah" = "down" ]; then files=$(ls *.sql | sort -r); else files=$(ls *.sql | sort); fi
for f in $files; do
  if [ "$arah" = "up" ]; then
    awk '/^-- \+goose Up/{p=1;next} /^-- \+goose Down/{p=0} p' "$f"
  else
    awk '/^-- \+goose Down/{p=1;next} p' "$f"
  fi | psql -v ON_ERROR_STOP=1 -q -f -
  echo "$arah: $f selesai"
done
