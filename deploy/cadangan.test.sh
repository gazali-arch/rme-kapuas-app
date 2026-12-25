#!/bin/sh
# Uji cadangan.sh dengan pg_dump/age/tar palsu (stub di PATH sementara). Tidak butuh PostgreSQL atau age asli.
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
script="$root/cadangan.sh"
temp=$(mktemp -d)
bin="$temp/bin"
mkdir -p "$bin"
trap 'rm -rf "$temp"' EXIT HUP INT TERM
gagal=0

cat > "$bin/pg_dump" <<'M'
#!/bin/sh
printf 'DUMP-PALSU\n'
M
# age palsu: -r <penerima> [-o berkas]; menulis stdin ke berkas dengan awalan, menolak penerima "age1tolak..."
cat > "$bin/age" <<'M'
#!/bin/sh
out=""; rec=""
while [ $# -gt 0 ]; do
	case "$1" in -r) rec=$2; shift 2 ;; -o) out=$2; shift 2 ;; *) shift ;; esac
done
case "$rec" in age1tolak*) exit 1 ;; esac
if [ -n "$out" ]; then { printf 'age-encryption.org/v1\n'; cat; } > "$out"; else cat >/dev/null; fi
M
chmod +x "$bin/pg_dump" "$bin/age"

# 58 karakter bech32 valid untuk format
VALID=$(printf 'age1%s' "$(printf 'q%.0s' $(seq 1 58))")

jalankan() { # $1 = nama kasus; variabel lingkungan tambahan via env di pemanggil
	CADANGAN_DIR="$temp/c-$1"; BRANKAS_DIR="$temp/brankas"
	mkdir -p "$CADANGAN_DIR" "$BRANKAS_DIR"; echo isi > "$BRANKAS_DIR/a"
	export CADANGAN_DIR BRANKAS_DIR
	PATH="$bin:$PATH" CADANGAN_SEKALI=1 sh "$script" > "$temp/log-$1" 2>&1 && rc=0 || rc=$?
}
cek() { # $1 = deskripsi, $2 = 0 bila lulus
	if [ "$2" -eq 0 ]; then echo "lulus: $1"; else echo "GAGAL: $1"; gagal=1; fi
}

# 1. penerima kosong
BACKUP_AGE_RECIPIENT="" BACKUP_SALIN_TUJUAN="" jalankan kosong
d="$temp/c-kosong"
cek "kosong: exit non-nol" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)"
cek "kosong: tidak ada berkas cadangan polos" "$([ -z "$(ls "$d" | grep -v '^status-terakhir.txt$' || true)" ] && echo 0 || echo 1)"
cek "kosong: status GAGAL" "$(grep -q '^status: GAGAL' "$d/status-terakhir.txt" && echo 0 || echo 1)"
cek "kosong: log GALAT" "$(grep -q 'GALAT' "$temp/log-kosong" && echo 0 || echo 1)"

# 2. penerima format salah
BACKUP_AGE_RECIPIENT="bukan-kunci" BACKUP_SALIN_TUJUAN="" jalankan salah
cek "salah: exit non-nol" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)"
cek "salah: tidak ada berkas cadangan" "$([ -z "$(ls "$temp/c-salah" | grep -v '^status-terakhir.txt$' || true)" ] && echo 0 || echo 1)"
cek "salah: nilai penerima tidak bocor ke status" "$(grep -q 'bukan-kunci' "$temp/c-salah/status-terakhir.txt" && echo 1 || echo 0)"

# 3. berkas lama tidak dihapus saat gagal
mkdir -p "$temp/c-lama"; echo lama > "$temp/c-lama/rme-lama.dump.age"; touch -d '2000-01-01' "$temp/c-lama/rme-lama.dump.age"
CADANGAN_DIR="$temp/c-lama" BRANKAS_DIR="$temp" PATH="$bin:$PATH" CADANGAN_SEKALI=1 BACKUP_AGE_RECIPIENT="" sh "$script" >/dev/null 2>&1 || true
cek "gagal: cadangan lama tetap ada" "$([ -f "$temp/c-lama/rme-lama.dump.age" ] && echo 0 || echo 1)"

# 4. penerima valid, tujuan salinan kosong
BACKUP_AGE_RECIPIENT="$VALID" BACKUP_SALIN_TUJUAN="" jalankan ok
d="$temp/c-ok"
cek "valid: exit 0" "$([ "$rc" -eq 0 ] && echo 0 || echo 1)"
cek "valid: ada rme-*.dump.age" "$(ls "$d"/rme-*.dump.age >/dev/null 2>&1 && echo 0 || echo 1)"
cek "valid: ada brankas-*.tar.age" "$(ls "$d"/brankas-*.tar.age >/dev/null 2>&1 && echo 0 || echo 1)"
cek "valid: tidak ada berkas polos" "$([ -z "$(ls "$d" | grep -E '\.(dump|tar)$' || true)" ] && echo 0 || echo 1)"
cek "valid: status BERHASIL" "$(grep -q '^status: BERHASIL' "$d/status-terakhir.txt" && echo 0 || echo 1)"
cek "valid: peringatan salinan luar server belum diatur" "$(grep -q 'PERINGATAN: salinan luar server belum diatur' "$temp/log-ok" && echo 0 || echo 1)"

# 5. tujuan salinan diisi tetapi kunci SSH tidak ada -> SEBAGIAN, exit non-nol, berkas lokal tetap ada
BACKUP_AGE_RECIPIENT="$VALID" BACKUP_SALIN_TUJUAN="u@h.example:/x" BACKUP_SALIN_KUNCI="$temp/tidak-ada" jalankan salin
cek "salin gagal: exit non-nol" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)"
cek "salin gagal: status SEBAGIAN" "$(grep -q '^status: SEBAGIAN' "$temp/c-salin/status-terakhir.txt" && echo 0 || echo 1)"
cek "salin gagal: berkas lokal tetap ada" "$(ls "$temp/c-salin"/rme-*.dump.age >/dev/null 2>&1 && echo 0 || echo 1)"

# 6. retensi: berhasil -> berkas lama (> retensi) terhapus
mkdir -p "$temp/c-ret"; echo lama > "$temp/c-ret/rme-tua.dump.age"; touch -d '2000-01-01' "$temp/c-ret/rme-tua.dump.age"
CADANGAN_DIR="$temp/c-ret" BRANKAS_DIR="$temp/brankas" PATH="$bin:$PATH" CADANGAN_SEKALI=1 BACKUP_AGE_RECIPIENT="$VALID" BACKUP_SALIN_TUJUAN="" sh "$script" >/dev/null 2>&1 || true
cek "retensi: berkas lama terhapus saat berhasil" "$([ ! -f "$temp/c-ret/rme-tua.dump.age" ] && echo 0 || echo 1)"

# 7. pg_dump gagal dengan penerima valid -> GAGAL, berkas lama tetap
cat > "$bin/pg_dump" <<'M'
#!/bin/sh
exit 3
M
chmod +x "$bin/pg_dump"
mkdir -p "$temp/c-dump"; echo lama > "$temp/c-dump/rme-tua.dump.age"; touch -d '2000-01-01' "$temp/c-dump/rme-tua.dump.age"
CADANGAN_DIR="$temp/c-dump" BRANKAS_DIR="$temp/brankas" PATH="$bin:$PATH" CADANGAN_SEKALI=1 BACKUP_AGE_RECIPIENT="$VALID" BACKUP_SALIN_TUJUAN="" sh "$script" > "$temp/log-dump" 2>&1 && rc=0 || rc=$?
cek "dump gagal: exit non-nol" "$([ "$rc" -ne 0 ] && echo 0 || echo 1)"
cek "dump gagal: status GAGAL" "$(grep -q '^status: GAGAL' "$temp/c-dump/status-terakhir.txt" && echo 0 || echo 1)"
cek "dump gagal: berkas lama tetap ada" "$([ -f "$temp/c-dump/rme-tua.dump.age" ] && echo 0 || echo 1)"
cek "dump gagal: tidak ada berkas dump baru setengah jadi" "$([ -z "$(ls "$temp/c-dump" | grep -E '^rme-[0-9].*|\.tmp' || true)" ] && echo 0 || echo 1)"

[ "$gagal" -eq 0 ] && echo "SEMUA UJI LULUS" || { echo "ADA UJI GAGAL"; exit 1; }
