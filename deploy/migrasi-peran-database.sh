#!/usr/bin/env bash
# Memigrasikan SERVER LAMA (database sudah berjalan dengan superuser `rme` dipakai aplikasi) ke peran terpisah:
#   rme_pemilik (pemilik tabel, hanya migrasi), rme_app (aplikasi), rme_cadangan (pg_dump/uji pulih).
# BACA docs/catatan-peran-database.md dulu. Skrip ini TIDAK dijalankan otomatis oleh pasang-server.sh.
#
# Pemakaian di server lama. URUTAN PENTING: cadangan dibuat dengan konfigurasi LAMA, sebelum checkout versi baru
# (compose versi baru menolak jalan tanpa kata sandi peran di .env, jadi cadangan tidak bisa dibuat dengannya):
#   cd /opt/rme-kapuas-app/deploy
#   sudo docker compose --env-file .env run --rm -e CADANGAN_SEKALI=1 cadangan     # compose LAMA, versi lama masih ter-checkout
#   cat cadangan/status-terakhir.txt                                                # harus "status: BERHASIL"
#   sudo git -C /opt/rme-kapuas-app fetch --tags && sudo git -C /opt/rme-kapuas-app checkout --detach <tag-atau-sha>
#   cd /opt/rme-kapuas-app/deploy && sudo bash migrasi-peran-database.sh
#
# Yang dilakukan, berurutan, berhenti di galat pertama:
#   1. Memeriksa cadangan terenkripsi terakhir BERHASIL dan berumur < 24 jam (tanpa itu: berhenti).
#   2. Meminta konfirmasi mengetik MIGRASI (atau RME_KONFIRMASI=MIGRASI untuk non-interaktif).
#   3. Menyalin .env ke .env.sebelum-peran (tidak menimpa salinan lama), lalu menambah DB_PASSWORD_PEMILIK/APP/CADANGAN
#      ke .env bila belum ada. Bila skrip gagal sebelum selesai, .env dikembalikan dari salinan itu.
#   4. Membangun image (`dc build`) SEBELUM aplikasi dihentikan, supaya downtime tidak mencakup waktu build.
#   5. Menghentikan app, cadangan, uji-pulih; `up -d --wait db` (db dibuat ulang, tunggu sehat).
#   6. Membuat peran (deploy/peran-database.sql), lalu memindahkan kepemilikan objek (peran-ubah-pemilik.sql, 1 transaksi).
#   7. `dc up -d`: layanan migrasi (rme_pemilik) menerapkan migrasi 00041 (hak rme_app), lalu app/cadangan dinyalakan.
#   8. Memeriksa hasil, termasuk login rme_app dengan sandi dari .env lewat TCP. Hanya bila lulus, menulis penanda
#      deploy/.peran-selesai yang dibaca pasang-server.sh.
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

echo "== 1/8 Memeriksa cadangan terakhir"
STATUS=cadangan/status-terakhir.txt
if [ ! -f "$STATUS" ] || ! grep -q '^status: BERHASIL' "$STATUS"; then
  echo "Cadangan terakhir tidak berstatus BERHASIL ($STATUS). Kembali ke versi LAMA (git checkout --detach <versi-lama>)," >&2
  echo "buat cadangan dengan compose lama, lalu checkout versi baru dan ulangi:" >&2
  echo "  sudo docker compose --env-file .env run --rm -e CADANGAN_SEKALI=1 cadangan" >&2
  exit 1
fi
if [ -z "$(find "$STATUS" -mmin -1440 2>/dev/null)" ]; then
  echo "Cadangan terakhir lebih tua dari 24 jam. Buat cadangan baru dengan compose LAMA lalu ulangi." >&2
  exit 1
fi
cat "$STATUS"

echo "== 2/8 Konfirmasi"
if [ "${RME_KONFIRMASI:-}" != "MIGRASI" ]; then
  echo "Aplikasi akan DIHENTIKAN sebentar dan kepemilikan semua tabel dipindah ke rme_pemilik."
  echo "Pastikan cadangan di atas bisa dibuka (kunci age ada di luar server)."
  read -r -p "Ketik MIGRASI untuk lanjut: " jawab < /dev/tty || jawab=""
  [ "$jawab" = "MIGRASI" ] || { echo "Dibatalkan."; exit 1; }
fi

echo "== 3/8 Menyiapkan kata sandi di .env"
# Salinan .env asli; salinan dari percobaan sebelumnya tidak ditimpa (itu yang asli).
if [ -f .peran-selesai ]; then
  echo "Migrasi peran sudah pernah selesai ($(cat .peran-selesai)). Skrip tidak dijalankan ulang agar .env tidak dikembalikan ke salinan lama." >&2
  echo "Bila memang perlu mengulang, pindahkan dulu deploy/.peran-selesai dan pastikan .env.sebelum-peran sesuai." >&2
  exit 1
fi
if [ ! -f .env.sebelum-peran ]; then
  ( umask 077; cp -p .env .env.sebelum-peran )
  echo "  .env disalin ke .env.sebelum-peran"
fi
SELESAI=0
pulihkan_env() {
  if [ "$SELESAI" != 1 ]; then
    echo >&2
    echo "Skrip GAGAL. Mengembalikan .env dari .env.sebelum-peran. Layanan lama (superuser rme) tetap dapat dipakai:" >&2
    echo "  git checkout --detach <versi-lama> && docker compose --env-file .env up -d --build" >&2
    echo "Periksa galat di atas, lalu jalankan ulang skrip ini (aman diulang; kata sandi peran dibuat ulang)." >&2
    cp -p .env.sebelum-peran .env
  fi
}
trap pulihkan_env EXIT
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

echo "== 4/8 Membangun image (aplikasi masih berjalan)"
dc build

echo "== 5/8 Menghentikan aplikasi, cadangan, uji-pulih"
dc stop app cadangan uji-pulih
dc up -d --wait db

psql_rme() { dc exec -T db psql -v ON_ERROR_STOP=1 -X -d rme "$@"; }

echo "== 6/8 Membuat peran dan memindahkan kepemilikan"
{
  printf "\\set sandi_pemilik '%s'\n" "$SP"
  printf "\\set sandi_app '%s'\n" "$SA"
  printf "\\set sandi_cadangan '%s'\n" "$SC"
  cat peran-database.sql
} | psql_rme -U rme -f -
psql_rme -U rme -f - < peran-ubah-pemilik.sql

echo "== 7/8 Menjalankan migrasi (rme_pemilik) dan menyalakan layanan"
dc up -d --wait

echo "== 8/8 Pemeriksaan"
# Login rme_app lewat TCP dengan sandi dari .env (sandi lewat stdin, bukan argumen proses).
hasil=$(printf '%s' "$SA" | dc exec -T db sh -c 'PGPASSWORD=$(cat) psql -X -At -h 127.0.0.1 -U rme_app -d rme -c "SELECT CASE WHEN rolsuper OR rolcreatedb OR rolcreaterole THEN 1 ELSE 0 END FROM pg_roles WHERE rolname = current_user"') || hasil=""
if [ "$hasil" != "0" ]; then
  echo "rme_app tidak bisa login dengan sandi di .env, atau berstatus istimewa (hasil: '${hasil:-gagal}')." >&2
  exit 1
fi
echo "rme_app login lewat TCP: ok, bukan istimewa"
sisa=$(psql_rme -At -U rme -c "SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tableowner <> 'rme_pemilik'")
if [ "$sisa" != "0" ]; then
  echo "$sisa tabel belum dimiliki rme_pemilik." >&2
  exit 1
fi
echo "tabel bukan milik rme_pemilik: 0"
dc ps
date -u +%Y-%m-%dT%H:%M:%SZ > .peran-selesai
SELESAI=1
echo
echo "Selesai. Penanda deploy/.peran-selesai ditulis. Uji manual: masuk ke aplikasi, buat satu kunjungan uji."
echo "Bila bermasalah, lihat 'Pemulihan' di docs/catatan-peran-database.md. .env.sebelum-peran boleh dihapus setelah yakin."
