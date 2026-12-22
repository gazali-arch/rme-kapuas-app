#!/bin/sh
# Cadangan harian: dump database (pg_dump -Fc) dan arsip tar volume brankas, dienkripsi dengan kunci PUBLIK age.
# Server hanya memegang kunci publik (BACKUP_AGE_RECIPIENT); kunci pembuka disimpan di luar server.
set -u
umask 077

CADANGAN_DIR=${CADANGAN_DIR:-/cadangan}
BRANKAS_DIR=${BRANKAS_DIR:-/data/brankas}
RETENSI_HARI=${BACKUP_RETENSI_HARI:-14}
PENERIMA=${BACKUP_AGE_RECIPIENT:-}
JEDA=${BACKUP_JEDA_DETIK:-86400}

log() { printf '%s cadangan: %s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "$*"; }

case "$RETENSI_HARI" in ''|*[!0-9]*) log "PERINGATAN BACKUP_RETENSI_HARI tidak valid, dipakai 14"; RETENSI_HARI=14 ;; esac

siapkan_penerima() {
	if [ -z "$PENERIMA" ]; then
		log "PERINGATAN: BACKUP_AGE_RECIPIENT kosong. Cadangan dibuat TANPA enkripsi (.dump/.tar). Isi kunci publik age di .env."
		return 1
	fi
	if ! printf 'x' | age -r "$PENERIMA" >/dev/null 2>&1; then
		log "GALAT: BACKUP_AGE_RECIPIENT tidak valid. Cadangan dibuat TANPA enkripsi agar tetap ada. Perbaiki nilainya di .env."
		return 1
	fi
	return 0
}

# $1 = nama dasar (rme-<waktu> atau brankas-<waktu>), $2 = ekstensi (dump/tar), $3 = perintah penghasil data ke stdout
tulis() {
	dasar=$1; ext=$2; shift 2
	if siapkan_penerima; then
		akhir="$CADANGAN_DIR/$dasar.$ext.age"
		tmp="$akhir.tmp"
		st="$tmp.st"
		( ( "$@"; echo $? > "$st" ) | age -r "$PENERIMA" -o "$tmp" ) || { rm -f "$tmp" "$st"; return 1; }
		[ "$(cat "$st" 2>/dev/null)" = "0" ] || { rm -f "$tmp" "$st"; return 1; }
		rm -f "$st"
	else
		akhir="$CADANGAN_DIR/$dasar.$ext"
		tmp="$akhir.tmp"
		"$@" > "$tmp" || { rm -f "$tmp"; return 1; }
	fi
	[ -s "$tmp" ] || { rm -f "$tmp"; return 1; }
	mv -f "$tmp" "$akhir" || return 1
	log "dibuat $(basename "$akhir")"
}

satu_putaran() {
	waktu=$(date +%Y%m%d-%H%M)
	ok=1
	tulis "rme-$waktu" dump pg_dump -Fc || { log "GALAT: dump database gagal"; ok=0; }
	if [ -d "$BRANKAS_DIR" ]; then
		tulis "brankas-$waktu" tar tar -C "$BRANKAS_DIR" -cf - . || { log "GALAT: arsip brankas gagal"; ok=0; }
	else
		log "GALAT: folder brankas $BRANKAS_DIR tidak ada"; ok=0
	fi
	# Retensi lokal: satu-satunya penghapusan, sama seperti sebelumnya (hanya berkas cadangan, hanya jika putaran ini berhasil).
	if [ "$ok" -eq 1 ]; then
		find "$CADANGAN_DIR" -maxdepth 1 -type f \( -name 'rme-*.dump' -o -name 'rme-*.dump.age' -o -name 'brankas-*.tar' -o -name 'brankas-*.tar.age' \) -mtime "+$RETENSI_HARI" -delete
	fi
}

while true; do
	satu_putaran
	[ "${CADANGAN_SEKALI:-0}" = "1" ] && exit 0
	sleep "$JEDA"
done
