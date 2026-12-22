#!/bin/sh
set -u

LC_ALL=C
export LC_ALL

CADANGAN_DIR=${CADANGAN_DIR:-/cadangan}
PGHOST=${PGHOST:-db}
PGUSER=${PGUSER:-rme}
PGDATABASE=${PGDATABASE:-rme}
export PGHOST PGUSER PGDATABASE
laporan="$CADANGAN_DIR/uji-pulih-terakhir.txt"
berkas="-"
status="GAGAL"
detail="belum_dijalankan"
jumlah_baris=""
dekripsi="tidak_perlu"
trigger_penolak="belum_diperiksa"
brankas="-"
tmp_dump=""
tmp_tar=""
KUNCI_PEMBUKA=${BACKUP_AGE_IDENTITY_FILE:-}
umask 077
database_uji=""
bersihkan_database=0

if ! mkdir -p "$CADANGAN_DIR"; then
	printf '%s\n' "uji-pulih: direktori cadangan tidak dapat diakses" >&2
	exit 1
fi

selesai() {
	kode_keluar=$?
	trap - EXIT HUP INT TERM
	[ -z "$tmp_dump" ] || rm -f "$tmp_dump"
	[ -z "$tmp_tar" ] || rm -f "$tmp_tar"

	if [ "$bersihkan_database" -eq 1 ]; then
		if ! dropdb -U "$PGUSER" --if-exists "$database_uji" >/dev/null 2>&1; then
			status="GAGAL"
			detail="hapus_database_uji_gagal"
			kode_keluar=1
		fi
	fi

	tmp_laporan="$laporan.$$"
	if ! {
		printf 'waktu_utc=%s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
		printf 'berkas=%s\n' "$berkas"
		printf 'status=%s\n' "$status"
		printf 'detail=%s\n' "$detail"
		printf 'arsip_brankas=%s\n' "$brankas"
		printf 'dekripsi=%s\n' "$dekripsi"
		printf 'trigger_penolak=%s\n' "$trigger_penolak"
		if [ -n "$jumlah_baris" ]; then
			printf '%s' "$jumlah_baris"
		else
			printf 'jumlah_baris=tidak_tersedia\n'
		fi
	} > "$tmp_laporan"; then
		rm -f "$tmp_laporan"
		printf '%s\n' "uji-pulih: laporan tidak dapat ditulis" >&2
		exit 1
	fi
	if ! mv -f "$tmp_laporan" "$laporan"; then
		rm -f "$tmp_laporan"
		printf '%s\n' "uji-pulih: laporan tidak dapat disimpan" >&2
		exit 1
	fi
	exit "$kode_keluar"
}

trap selesai EXIT
trap 'exit 1' HUP INT TERM

terbaru() {
	find "$CADANGAN_DIR" -maxdepth 1 -type f \( -name "$1" -o -name "$2" \) -printf '%T@ %f\n' 2>/dev/null |
		sort -nr | sed -n '1{s/^[^ ]* //;p;}'
}
berkas=$(terbaru '*.dump' '*.dump.age')
if [ -z "$berkas" ]; then
	berkas="-"
	detail="cadangan_tidak_ditemukan"
	exit 1
fi

jalur_cadangan="$CADANGAN_DIR/$berkas"
if [ ! -s "$jalur_cadangan" ]; then
	detail="cadangan_kosong"
	exit 1
fi

brankas=$(terbaru 'brankas-*.tar' 'brankas-*.tar.age')
if [ -z "$brankas" ]; then
	brankas="-"
	detail="arsip_brankas_tidak_ditemukan"
	exit 1
fi
jalur_brankas="$CADANGAN_DIR/$brankas"
if [ ! -s "$jalur_brankas" ]; then
	detail="arsip_brankas_kosong"
	exit 1
fi

# Langkah dekripsi. Server tidak punya kunci pembuka; bila BACKUP_AGE_IDENTITY_FILE tidak diberikan,
# hanya kepala berkas age yang diperiksa dan uji pulih penuh dilewati (status SEBAGIAN, bukan BERHASIL).
adalah_age() { [ "$(head -c 21 "$1" 2>/dev/null)" = "age-encryption.org/v1" ]; }
dekripsi_ke() { # $1 sumber, $2 tujuan
	age -d -i "$KUNCI_PEMBUKA" -o "$2" "$1" >/dev/null 2>&1 && [ -s "$2" ]
}
terenkripsi=0
case "$berkas$brankas" in *.age*) terenkripsi=1 ;; esac
case "$berkas" in *.age) adalah_age "$jalur_cadangan" || { detail="kepala_age_tidak_valid"; dekripsi="gagal"; exit 1; } ;; esac
case "$brankas" in *.age) adalah_age "$jalur_brankas" || { detail="kepala_age_tidak_valid"; dekripsi="gagal"; exit 1; } ;; esac
if [ "$terenkripsi" -eq 1 ]; then
	if [ -z "$KUNCI_PEMBUKA" ] || [ ! -r "$KUNCI_PEMBUKA" ]; then
		dekripsi="dilewati_kunci_tidak_ada"
		status="SEBAGIAN"
		detail="berkas_age_terdeteksi_pulih_penuh_dilewati"
		exit 0
	fi
	case "$berkas" in
		*.age)
			tmp_dump=$(mktemp) || { detail="berkas_sementara_gagal"; exit 1; }
			dekripsi_ke "$jalur_cadangan" "$tmp_dump" || { dekripsi="gagal"; detail="dekripsi_dump_gagal"; exit 1; }
			jalur_cadangan=$tmp_dump
			;;
	esac
	case "$brankas" in
		*.age)
			tmp_tar=$(mktemp) || { detail="berkas_sementara_gagal"; exit 1; }
			dekripsi_ke "$jalur_brankas" "$tmp_tar" || { dekripsi="gagal"; detail="dekripsi_brankas_gagal"; exit 1; }
			jalur_brankas=$tmp_tar
			;;
	esac
	dekripsi="berhasil"
fi
if ! tar -tf "$jalur_brankas" >/dev/null 2>&1; then
	detail="arsip_brankas_tidak_valid"
	exit 1
fi
if ! pg_restore --list "$jalur_cadangan" >/dev/null 2>&1; then
	detail="cadangan_tidak_valid"
	exit 1
fi

database_uji="rme_restore_test_$(date -u '+%Y%m%d%H%M%S')_$$"
database_ada=$(psql -XAt -v ON_ERROR_STOP=1 -U "$PGUSER" -d "$PGDATABASE" \
	-v database_uji="$database_uji" \
	-c "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'database_uji')" 2>/dev/null) || {
	detail="periksa_database_gagal"
	exit 1
}
if [ "$database_ada" != "f" ]; then
	detail="nama_database_uji_sudah_digunakan"
	exit 1
fi

bersihkan_database=1
if ! createdb -U "$PGUSER" "$database_uji" >/dev/null 2>&1; then
	detail="buat_database_uji_gagal"
	exit 1
fi
if ! pg_restore --exit-on-error --no-owner --no-acl -U "$PGUSER" -d "$database_uji" \
	"$jalur_cadangan" >/dev/null 2>&1; then
	detail="pemulihan_gagal"
	exit 1
fi

for tabel in patients encounters pemeriksaan audit_logs stok_obat; do
	ada=$(psql -XAt -v ON_ERROR_STOP=1 -U "$PGUSER" -d "$database_uji" \
		-c "SELECT to_regclass('public.\"$tabel\"') IS NOT NULL" 2>/dev/null) || {
		detail="periksa_tabel_gagal"
		exit 1
	}
	if [ "$ada" != "t" ]; then
		detail="tabel_wajib_tidak_ditemukan:$tabel"
		exit 1
	fi

	jumlah=$(psql -XAt -v ON_ERROR_STOP=1 -U "$PGUSER" -d "$database_uji" \
		-c "SELECT count(*) FROM public.\"$tabel\"" 2>/dev/null) || {
		detail="hitung_baris_gagal:$tabel"
		exit 1
	}
	case "$jumlah" in
		''|*[!0-9]*)
			detail="hitung_baris_tidak_valid:$tabel"
			exit 1
			;;
	esac
	jumlah_baris="${jumlah_baris}${tabel}=${jumlah}
"
done

# Trigger penolak ubah/hapus (migrasi 00001, 00003, 00004) harus ikut pulih dan aktif.
# Format: tabel trigger fungsi
while read -r tabel_t nama_t fungsi_t; do
	ada=$(psql -XAt -v ON_ERROR_STOP=1 -U "$PGUSER" -d "$database_uji" \
		-v tabel_t="public.$tabel_t" -v nama_t="$nama_t" -v fungsi_t="$fungsi_t" \
		-c "SELECT EXISTS (SELECT 1 FROM pg_trigger t JOIN pg_proc p ON p.oid = t.tgfoid WHERE t.tgrelid = to_regclass(:'tabel_t') AND t.tgname = :'nama_t' AND p.proname = :'fungsi_t' AND NOT t.tgisinternal AND t.tgenabled = 'O') /* pg_trigger */" 2>/dev/null) || {
		trigger_penolak="gagal_diperiksa"
		detail="periksa_trigger_gagal:$nama_t"
		exit 1
	}
	if [ "$ada" != "t" ]; then
		trigger_penolak="hilang"
		detail="trigger_penolak_tidak_ditemukan:$nama_t"
		exit 1
	fi
done <<'DAFTAR'
audit_logs audit_logs_tanpa_ubah_hapus audit_logs_tolak_ubah
audit_logs audit_logs_tanpa_truncate audit_logs_tolak_ubah
patients patients_tanpa_hapus tolak_hapus
encounters encounters_tanpa_hapus tolak_hapus
pemeriksaan pemeriksaan_kunci pemeriksaan_tolak_ubah_terkunci
pemeriksaan pemeriksaan_tanpa_hapus tolak_hapus
DAFTAR
trigger_penolak="ok_6"

status="BERHASIL"
detail="ok"
exit 0
