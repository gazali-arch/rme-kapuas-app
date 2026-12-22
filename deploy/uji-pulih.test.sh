#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
script="$root/uji-pulih.sh"
temp=$(mktemp -d)
cadangan="$temp/cadangan"
mock_bin="$temp/bin"
mkdir -p "$cadangan" "$mock_bin"
trap 'rm -rf "$temp"' EXIT HUP INT TERM

cat > "$mock_bin/pg_restore" <<'MOCK'
#!/bin/sh
if [ "${1:-}" = "--list" ]; then
	[ "$MOCK_ARCHIVE_VALID" = "1" ]
	exit
fi
printf '%s\n' 'DUMMY_BACKUP_CONTENT'
[ "$MOCK_RESTORE_OK" = "1" ]
MOCK

cat > "$mock_bin/psql" <<'MOCK'
#!/bin/sh
case "$*" in
	*"FROM pg_database"*) printf 'f\n' ;;
	*"pg_trigger"*)
		[ "$MOCK_TRIGGER_PRESENT" = "1" ] && printf 't\n' || printf 'f\n'
		;;
	*"to_regclass"*)
		case "$*" in
			*stok_obat*)
				[ "$MOCK_STOK_PRESENT" = "1" ] && printf 't\n' || printf 'f\n'
				;;
			*)
				printf 't\n'
				;;
		esac
		;;
	*"count(*)"*) printf '17\n' ;;
	*) exit 1 ;;
esac
MOCK

cat > "$mock_bin/createdb" <<'MOCK'
#!/bin/sh
touch "$MOCK_DB_MARKER"
MOCK

cat > "$mock_bin/dropdb" <<'MOCK'
#!/bin/sh
rm -f "$MOCK_DB_MARKER"
MOCK

cat > "$mock_bin/age" <<'MOCK'
#!/bin/sh
# Tiruan age -d -i KUNCI -o KELUAR MASUK: menyalin berkas tanpa baris kepala (isi uji tidak benar-benar terenkripsi).
[ "$MOCK_AGE_OK" = "1" ] || exit 1
while [ $# -gt 1 ]; do
	[ "$1" = "-o" ] && keluar=$2
	shift
done
tail -n +2 "$1" > "$keluar"
MOCK

chmod +x "$mock_bin/"*
export PATH="$mock_bin:$PATH"
export CADANGAN_DIR="$cadangan"
export PGHOST=db PGUSER=rme PGDATABASE=rme
export MOCK_DB_MARKER="$temp/database-exists"
export MOCK_ARCHIVE_VALID=0 MOCK_RESTORE_OK=1 MOCK_STOK_PRESENT=1 MOCK_TRIGGER_PRESENT=1 MOCK_AGE_OK=1
unset BACKUP_AGE_IDENTITY_FILE

gagal() {
	printf 'uji-pulih.test: %s\n' "$1" >&2
	exit 1
}

ada_di_laporan() {
	grep -F "$1" "$cadangan/uji-pulih-terakhir.txt" >/dev/null || gagal "laporan tidak memuat: $1"
}

jalankan_dan_pastikan_gagal() {
	if sh "$script" > "$temp/stdout" 2> "$temp/stderr"; then
		gagal "skrip seharusnya gagal: $1"
	fi
	ada_di_laporan "status=GAGAL"
	ada_di_laporan "detail=$1"
}

jalankan_dan_pastikan_gagal "cadangan_tidak_ditemukan"
[ ! -e "$MOCK_DB_MARKER" ] || gagal "database dibuat tanpa cadangan"

: > "$cadangan/kosong.dump"
jalankan_dan_pastikan_gagal "cadangan_kosong"
[ ! -e "$MOCK_DB_MARKER" ] || gagal "database dibuat untuk cadangan kosong"

rm -f "$cadangan/kosong.dump"
printf 'dummy archive\n' > "$cadangan/rusak.dump"
jalankan_dan_pastikan_gagal "arsip_brankas_tidak_ditemukan"
mkdir "$temp/isi" && printf 'x\n' > "$temp/isi/berkas.txt"
tar -C "$temp/isi" -cf "$cadangan/brankas-20250101-0000.tar" .
MOCK_ARCHIVE_VALID=0
export MOCK_ARCHIVE_VALID
jalankan_dan_pastikan_gagal "cadangan_tidak_valid"
[ ! -e "$MOCK_DB_MARKER" ] || gagal "database dibuat untuk cadangan tidak valid"

MOCK_ARCHIVE_VALID=1 MOCK_RESTORE_OK=0
export MOCK_ARCHIVE_VALID MOCK_RESTORE_OK
jalankan_dan_pastikan_gagal "pemulihan_gagal"
[ ! -e "$MOCK_DB_MARKER" ] || gagal "database sementara tidak dibersihkan setelah restore gagal"

MOCK_RESTORE_OK=1 MOCK_STOK_PRESENT=0
export MOCK_RESTORE_OK MOCK_STOK_PRESENT
jalankan_dan_pastikan_gagal "tabel_wajib_tidak_ditemukan:stok_obat"
[ ! -e "$MOCK_DB_MARKER" ] || gagal "database sementara tidak dibersihkan setelah tabel hilang"

MOCK_STOK_PRESENT=1 MOCK_TRIGGER_PRESENT=0
export MOCK_STOK_PRESENT MOCK_TRIGGER_PRESENT
jalankan_dan_pastikan_gagal "trigger_penolak_tidak_ditemukan:audit_logs_tanpa_ubah_hapus"
ada_di_laporan "trigger_penolak=hilang"
[ ! -e "$MOCK_DB_MARKER" ] || gagal "database sementara tidak dibersihkan setelah trigger hilang"

MOCK_TRIGGER_PRESENT=1
export MOCK_TRIGGER_PRESENT
if ! sh "$script" > "$temp/stdout" 2> "$temp/stderr"; then
	gagal "uji pemulihan dummy yang valid gagal"
fi
ada_di_laporan "status=BERHASIL"
for tabel in patients encounters pemeriksaan audit_logs stok_obat; do
	ada_di_laporan "$tabel=17"
done
[ ! -e "$MOCK_DB_MARKER" ] || gagal "database sementara tidak dibersihkan setelah sukses"
if grep -F 'DUMMY_BACKUP_CONTENT' "$temp/stdout" "$temp/stderr" "$cadangan/uji-pulih-terakhir.txt" >/dev/null; then
	gagal "isi cadangan masuk ke output atau laporan"
fi

ada_di_laporan "trigger_penolak=ok_6"
ada_di_laporan "dekripsi=tidak_perlu"

# Skenario terenkripsi: berkas .age = baris kepala age + isi; tiruan age membuang baris kepala.
sleep 1
{ printf 'age-encryption.org/v1\n'; printf 'DUMMY_BACKUP_CONTENT\n'; } > "$cadangan/rme-20250102-0000.dump.age"
{ printf 'age-encryption.org/v1\n'; printf 'bukan tar\n'; } > "$cadangan/brankas-20250102-0000.tar.age"
sh "$script" > "$temp/stdout" 2> "$temp/stderr" || gagal "tanpa kunci pembuka seharusnya tidak gagal"
ada_di_laporan "status=SEBAGIAN"
ada_di_laporan "dekripsi=dilewati_kunci_tidak_ada"

printf 'AGE-SECRET-KEY-DUMMY\n' > "$temp/kunci.txt"
export BACKUP_AGE_IDENTITY_FILE="$temp/kunci.txt"
jalankan_dan_pastikan_gagal "arsip_brankas_tidak_valid"
ada_di_laporan "dekripsi=berhasil"

MOCK_AGE_OK=0
export MOCK_AGE_OK
jalankan_dan_pastikan_gagal "dekripsi_dump_gagal"
ada_di_laporan "dekripsi=gagal"

MOCK_AGE_OK=1
export MOCK_AGE_OK
{ printf 'age-encryption.org/v1\n'; cat "$cadangan/brankas-20250101-0000.tar"; } > "$cadangan/brankas-20250102-0000.tar.age"
sh "$script" > "$temp/stdout" 2> "$temp/stderr" || gagal "pemulihan terenkripsi dengan kunci gagal"
ada_di_laporan "status=BERHASIL"
ada_di_laporan "dekripsi=berhasil"
ada_di_laporan "trigger_penolak=ok_6"
if grep -F 'DUMMY_BACKUP_CONTENT' "$temp/stdout" "$temp/stderr" "$cadangan/uji-pulih-terakhir.txt" >/dev/null; then
	gagal "isi cadangan terenkripsi masuk ke output atau laporan"
fi

printf '%s\n' "uji-pulih.test: semua skenario lulus"
