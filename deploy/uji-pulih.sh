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
database_uji=""
bersihkan_database=0

if ! mkdir -p "$CADANGAN_DIR"; then
	printf '%s\n' "uji-pulih: direktori cadangan tidak dapat diakses" >&2
	exit 1
fi

selesai() {
	kode_keluar=$?
	trap - EXIT HUP INT TERM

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

berkas=$(find "$CADANGAN_DIR" -maxdepth 1 -type f -name '*.dump' -printf '%T@ %f\n' 2>/dev/null |
	sort -nr | sed -n '1{s/^[^ ]* //;p;}')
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

status="BERHASIL"
detail="ok"
exit 0
