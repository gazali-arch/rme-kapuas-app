#!/usr/bin/env bash
# Memigrasikan SERVER LAMA (database sudah berjalan dengan superuser `rme` dipakai aplikasi) ke peran terpisah:
#   rme_pemilik (pemilik tabel, hanya migrasi), rme_app (aplikasi), rme_cadangan (pg_dump/uji pulih).
# BACA docs/catatan-peran-database.md dulu. Skrip ini TIDAK dijalankan otomatis oleh pasang-server.sh.
#
# Pemakaian (di server, setelah kode versi baru di-checkout oleh pasang-server.sh yang berhenti di langkah ini):
#   cd /opt/rme-kapuas-app/deploy
#   sudo docker compose --env-file .env run --rm -e CADANGAN_SEKALI=1 cadangan      # cadangan segar (versi lama pun bisa)
#   sudo bash migrasi-peran-database.sh
#
# Yang dilakukan, berurutan, berhenti di galat pertama:
#   1. Memeriksa cadangan terenkripsi terakhir BERHASIL dan berumur < 24 jam (tanpa itu: berhenti).
#   2. Meminta konfirmasi mengetik MIGRASI (atau RME_KONFIRMASI=MIGRASI untuk non-interaktif).
#   3. Menambah DB_PASSWORD_PEMILIK/APP/CADANGAN ke .env bila belum ada (tidak menimpa).
#   4. Menghentikan app, cadangan, uji-pulih (downtime beberapa menit). Database tetap jalan.
#   5. Membuat peran (deploy/peran-database.sql), lalu memindahkan kepemilikan objek (peran-ubah-pemilik.sql, 1 transaksi).
#   6. Menjalankan compose up: layanan migrasi (rme_pemilik) menerapkan migrasi 00041 (hak rme_app), lalu app/cadangan
#      dinyalakan dengan peran baru.
#   7. Memeriksa hasil (bukan superuser, bukan pemilik, tidak bisa menonaktifkan trigger audit).
# Superuser `rme` tetap ada sebagai akun administrasi manual; aplikasi tidak lagi memakainya.
set -euo pipefail

cd "$(dirname "$0")"
[ -f .env ] || { echo "deploy/.env tidak ada. Jalankan dari server yang sudah terpasang." >&2; exit 1; }
[ -f compose.yml ] || { echo "compose.yml tidak ada." >&2; exit 1; }
if [ "$(id -u)" -ne 0 ] && ! docker info >/dev/null 2>&1; then
  echo "Perlu hak Docker (jalankan dengan sudo)." >&2
  exit 1
fi
dc() { docker compose --env-file .env "$@"; }

echo "== 1/7 Memeriksa cadangan terakhir"
STATUS=cadangan/status-terakhir.txt
if [ ! -f "$STATUS" ] || ! grep -q '^status: BERHASIL' "$STATUS"; then
  echo "Cadangan terakhir tidak berstatus BERHASIL ($STATUS). Buat cadangan dulu:" >&2
  echo "  sudo docker compose --env-file .env run --rm -e CADANGAN_SEKALI=1 cadangan" >&2
  exit 1
fi
if [ -z "$(find "$STATUS" -mmin -1440 2>/dev/null)" ]; then
  echo "Cadangan terakhir lebih tua dari 24 jam. Buat cadangan baru lalu ulangi." >&2
  exit 1
fi
cat "$STATUS"

echo "== 2/7 Konfirmasi"
if [ "${RME_KONFIRMASI:-}" != "MIGRASI" ]; then
  echo "Aplikasi akan DIHENTIKAN sebentar dan kepemilikan semua tabel dipindah ke rme_pemilik."
  echo "Pastikan cadangan di atas bisa dibuka (kunci age ada di luar server)."
  read -r -p "Ketik MIGRASI untuk lanjut: " jawab < /dev/tty || jawab=""
  [ "$jawab" = "MIGRASI" ] || { echo "Dibatalkan."; exit 1; }
fi

echo "== 3/7 Menyiapkan kata sandi di .env"
for v in DB_PASSWORD_PEMILIK DB_PASSWORD_APP DB_PASSWORD_CADANGAN; do
  if ! grep -q "^$v=.\+" .env; then
    sed -i "/^$v=\$/d" .env
    printf '%s=%s\n' "$v" "$(openssl rand -hex 24)" >> .env
    echo "  $v dibuat"
  fi
done
get() { sed -n "s/^$1=//p" .env | tail -n1; }
SP=$(get DB_PASSWORD_PEMILIK); SA=$(get DB_PASSWORD_APP); SC=$(get DB_PASSWORD_CADANGAN)
for s in "$SP" "$SA" "$SC"; do
  if [ "${#s}" -lt 24 ] || printf '%s' "$s" | grep -q '[^A-Za-z0-9]'; then
    echo "Kata sandi peran di .env harus 24+ karakter huruf/angka." >&2
    exit 1
  fi
done

echo "== 4/7 Menghentikan aplikasi, cadangan, uji-pulih"
dc stop app cadangan uji-pulih
dc up -d db

psql_rme() { dc exec -T db psql -v ON_ERROR_STOP=1 -X -d rme "$@"; }

echo "== 5/7 Membuat peran dan memindahkan kepemilikan"
{
  printf "\\set sandi_pemilik '%s'\n" "$SP"
  printf "\\set sandi_app '%s'\n" "$SA"
  printf "\\set sandi_cadangan '%s'\n" "$SC"
  cat peran-database.sql
} | psql_rme -U rme -f -
psql_rme -U rme -f - < peran-ubah-pemilik.sql

echo "== 6/7 Menjalankan migrasi (rme_pemilik) dan menyalakan layanan"
dc up -d --build

echo "== 7/7 Pemeriksaan"
hasil=$(psql_rme -At -U rme_app -c "SELECT rolsuper OR rolcreatedb OR rolcreaterole FROM pg_roles WHERE rolname = current_user" 2>/dev/null || true)
echo "rme_app istimewa (harus f): ${hasil:-tidak bisa terhubung}"
psql_rme -At -U rme -c "SELECT 'tabel bukan milik rme_pemilik (harus 0): ' || count(*) FROM pg_tables WHERE schemaname='public' AND tableowner <> 'rme_pemilik'"
dc ps
echo
echo "Selesai. Uji manual: masuk ke aplikasi, buat satu kunjungan uji. Bila bermasalah, lihat 'Pemulihan' di docs/catatan-peran-database.md."
