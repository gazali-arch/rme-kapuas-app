#!/bin/sh
# Dijalankan otomatis oleh image postgres hanya saat volume database BARU dibuat (docker-entrypoint-initdb.d).
# Server lama (volume sudah ada) tidak menjalankannya: pakai deploy/migrasi-peran-database.sh.
set -eu

periksa() {
	if [ "${#2}" -lt 24 ]; then
		echo "peran-database: $1 kosong atau kurang dari 24 karakter; inisialisasi dihentikan" >&2
		exit 1
	fi
	case "$2" in
		*[!A-Za-z0-9]*) echo "peran-database: $1 harus huruf dan angka saja" >&2; exit 1 ;;
	esac
}
periksa RME_SANDI_PEMILIK "${RME_SANDI_PEMILIK:-}"
periksa RME_SANDI_APP "${RME_SANDI_APP:-}"
periksa RME_SANDI_CADANGAN "${RME_SANDI_CADANGAN:-}"

# Sandi dikirim lewat stdin (\set), bukan argumen. Nilainya sudah divalidasi huruf/angka, jadi aman di dalam tanda kutip.
{
	printf "\\set sandi_pemilik '%s'\n" "$RME_SANDI_PEMILIK"
	printf "\\set sandi_app '%s'\n" "$RME_SANDI_APP"
	printf "\\set sandi_cadangan '%s'\n" "$RME_SANDI_CADANGAN"
	cat /peran/peran-database.sql
} | psql -v ON_ERROR_STOP=1 -X --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -f -
echo "peran-database: peran rme_pemilik, rme_app, rme_cadangan dibuat"
