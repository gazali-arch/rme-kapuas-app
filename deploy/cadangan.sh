#!/bin/sh
# Cadangan harian: dump database (pg_dump -Fc) dan arsip tar volume brankas, dienkripsi dengan kunci PUBLIK age.
# Server hanya memegang kunci publik (BACKUP_AGE_RECIPIENT); kunci pembuka disimpan di luar server.
# FAIL-CLOSED: tanpa BACKUP_AGE_RECIPIENT yang valid tidak ada berkas cadangan dibuat; status ditulis ke status-terakhir.txt.
set -u
umask 077

CADANGAN_DIR=${CADANGAN_DIR:-/cadangan}
BRANKAS_DIR=${BRANKAS_DIR:-/data/brankas}
RETENSI_HARI=${BACKUP_RETENSI_HARI:-14}
PENERIMA=${BACKUP_AGE_RECIPIENT:-}
JEDA=${BACKUP_JEDA_DETIK:-86400}

log() { printf '%s cadangan: %s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "$*"; }

case "$RETENSI_HARI" in ''|*[!0-9]*) log "PERINGATAN BACKUP_RETENSI_HARI tidak valid, dipakai 14"; RETENSI_HARI=14 ;; esac

STATUS_BERKAS="$CADANGAN_DIR/status-terakhir.txt"
SALIN_TUJUAN=${BACKUP_SALIN_TUJUAN:-}
SALIN_KUNCI=${BACKUP_SALIN_KUNCI:-/salin/id}

# Tulis status terakhir (tanpa rahasia: hanya waktu, status, alasan). $1 = BERHASIL|GAGAL|SEBAGIAN, $2 = alasan, $3 = salinan luar server.
tulis_status() {
	tmp="$STATUS_BERKAS.tmp"
	{
		printf 'waktu: %s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
		printf 'status: %s\n' "$1"
		printf 'alasan: %s\n' "$2"
		printf 'salinan_luar_server: %s\n' "$3"
	} > "$tmp" 2>/dev/null && mv -f "$tmp" "$STATUS_BERKAS" 2>/dev/null || log "GALAT: tidak bisa menulis $STATUS_BERKAS"
}

# Fail-closed: tanpa penerima age yang valid TIDAK ada berkas cadangan yang dibuat. Nilai penerima tidak ditulis ke log.
periksa_penerima() {
	ALASAN_PENERIMA=""
	if [ -z "$PENERIMA" ]; then
		ALASAN_PENERIMA="BACKUP_AGE_RECIPIENT kosong"
	elif ! printf '%s' "$PENERIMA" | grep -Eq '^age1[023456789acdefghjklmnpqrstuvwxyz]{58}$'; then
		ALASAN_PENERIMA="BACKUP_AGE_RECIPIENT bukan kunci publik age yang valid (harus berawalan age1, 62 karakter)"
	elif ! printf 'x' | age -r "$PENERIMA" >/dev/null 2>&1; then
		ALASAN_PENERIMA="BACKUP_AGE_RECIPIENT ditolak oleh age"
	fi
	[ -z "$ALASAN_PENERIMA" ]
}

# $1 = nama dasar (rme-<waktu> atau brankas-<waktu>), $2 = ekstensi (dump/tar), $3 = perintah penghasil data ke stdout
# Selalu terenkripsi; tidak pernah menulis berkas polos.
tulis() {
	dasar=$1; ext=$2; shift 2
	akhir="$CADANGAN_DIR/$dasar.$ext.age"
	tmp="$akhir.tmp"
	st="$tmp.st"
	( ( "$@"; echo $? > "$st" ) | age -r "$PENERIMA" -o "$tmp" ) || { rm -f "$tmp" "$st"; return 1; }
	[ "$(cat "$st" 2>/dev/null)" = "0" ] || { rm -f "$tmp" "$st"; return 1; }
	rm -f "$st"
	[ -s "$tmp" ] || { rm -f "$tmp"; return 1; }
	mv -f "$tmp" "$akhir" || return 1
	BERKAS_BARU="$BERKAS_BARU $akhir"
	log "dibuat $(basename "$akhir")"
}

# Salinan opsional ke luar server lewat SSH (rsync, atau scp bila rsync tidak ada). Hanya berkas .age dari putaran ini.
# Hasil: SALIN_HASIL = belum diatur | berhasil | GAGAL (alasan) ; return 0 bila tidak gagal.
salin_luar() {
	if [ -z "$SALIN_TUJUAN" ]; then
		SALIN_HASIL="belum diatur"
		log "PERINGATAN: salinan luar server belum diatur (BACKUP_SALIN_TUJUAN kosong). Cadangan hanya ada di server ini; lihat docs/catatan-deploy-p0.md."
		return 0
	fi
	if [ ! -r "$SALIN_KUNCI" ]; then
		SALIN_HASIL="GAGAL (kunci SSH $SALIN_KUNCI tidak terbaca)"
		log "GALAT: salinan luar server gagal, kunci SSH $SALIN_KUNCI tidak terbaca"
		return 1
	fi
	ssh_opsi="-i $SALIN_KUNCI -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=${BACKUP_SALIN_KNOWN_HOSTS:-/salin/known_hosts}"
	if command -v rsync >/dev/null 2>&1 && command -v ssh >/dev/null 2>&1; then
		# shellcheck disable=SC2086
		rsync -t -e "ssh $ssh_opsi" $BERKAS_BARU "$SALIN_TUJUAN" >/dev/null 2>&1 && rc=0 || rc=1
	elif command -v scp >/dev/null 2>&1; then
		# shellcheck disable=SC2086
		scp -q $ssh_opsi $BERKAS_BARU "$SALIN_TUJUAN" >/dev/null 2>&1 && rc=0 || rc=1
	else
		SALIN_HASIL="GAGAL (rsync/scp tidak ada di image)"
		log "GALAT: BACKUP_SALIN_TUJUAN diisi tetapi image cadangan tidak memuat rsync/scp. Pakai salinan manual terjadwal di host (docs/catatan-deploy-p0.md)."
		return 1
	fi
	if [ "$rc" -eq 0 ]; then
		SALIN_HASIL="berhasil"; log "salinan luar server berhasil"; return 0
	fi
	SALIN_HASIL="GAGAL (perintah salin gagal)"
	log "GALAT: salinan luar server gagal"
	return 1
}

satu_putaran() {
	BERKAS_BARU=""
	SALIN_HASIL="tidak dicoba"
	if ! periksa_penerima; then
		log "GALAT: $ALASAN_PENERIMA. Putaran cadangan DIBATALKAN, tidak ada berkas dibuat (tidak ada cadangan polos). Isi kunci publik age di .env lalu mulai ulang layanan cadangan."
		tulis_status GAGAL "$ALASAN_PENERIMA; tidak ada cadangan dibuat" "tidak dicoba"
		return 1
	fi
	waktu=$(date +%Y%m%d-%H%M)
	ok=1
	alasan=""
	tulis "rme-$waktu" dump pg_dump -Fc || { log "GALAT: dump database gagal"; ok=0; alasan="dump database gagal"; }
	if [ -d "$BRANKAS_DIR" ]; then
		tulis "brankas-$waktu" tar tar -C "$BRANKAS_DIR" -cf - . || { log "GALAT: arsip brankas gagal"; ok=0; alasan="$alasan arsip brankas gagal"; }
	else
		log "GALAT: folder brankas $BRANKAS_DIR tidak ada"; ok=0; alasan="$alasan folder brankas tidak ada"
	fi
	if [ "$ok" -ne 1 ]; then
		tulis_status GAGAL "$alasan" "tidak dicoba"
		return 1
	fi
	salin_ok=0
	salin_luar || salin_ok=1
	# Retensi lokal: satu-satunya penghapusan (hanya berkas cadangan), hanya bila putaran ini berhasil DAN salinan luar
	# server tidak gagal: berkas lama yang mungkin belum tersalin keluar tidak dihapus.
	if [ "$salin_ok" -eq 0 ]; then
		find "$CADANGAN_DIR" -maxdepth 1 -type f \( -name 'rme-*.dump' -o -name 'rme-*.dump.age' -o -name 'brankas-*.tar' -o -name 'brankas-*.tar.age' \) -mtime "+$RETENSI_HARI" -delete
	fi
	if [ "$salin_ok" -eq 0 ]; then
		tulis_status BERHASIL "cadangan lokal terenkripsi dibuat" "$SALIN_HASIL"
		return 0
	fi
	tulis_status SEBAGIAN "cadangan lokal dibuat, salinan luar server gagal" "$SALIN_HASIL"
	return 1
}

while true; do
	satu_putaran && hasil=0 || hasil=1
	if [ "${CADANGAN_SEKALI:-0}" = "1" ]; then exit "$hasil"; fi
	sleep "$JEDA"
done
