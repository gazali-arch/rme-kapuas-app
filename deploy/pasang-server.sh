#!/usr/bin/env bash
# Pemasangan SIKDA-RME di server Ubuntu baru (mis. Oracle Cloud Always Free region Batam).
# Versi aplikasi WAJIB dipatok (tag atau commit SHA); skrip menolak jalan tanpa RME_VERSI dan tidak mengikuti `main`.
#
#   sudo apt-get install -y git
#   sudo git clone https://github.com/gazali-arch/rme-kapuas-app.git /opt/rme-kapuas-app   # sekali saja
#   sudo git -C /opt/rme-kapuas-app fetch --tags
#   sudo git -C /opt/rme-kapuas-app checkout --detach <tag-atau-sha>
#   sudo RME_VERSI=<tag-atau-sha> BACKUP_AGE_RECIPIENT=age1... bash /opt/rme-kapuas-app/deploy/pasang-server.sh <domain>
#
# <domain>: alamat yang sudah diarahkan ke IP server, mis. rme-kapuas.duckdns.org.
# RME_VERSI: tag rilis (mis. v0.1.0) atau SHA commit; juga boleh argumen ke-2.
# BACKUP_AGE_RECIPIENT: kunci PUBLIK age (age1...) untuk enkripsi cadangan. Bila tidak diberikan, skrip memintanya.
#   Buat pasangan kunci di komputer terpercaya (BUKAN server): age-keygen -o kunci-cadangan.txt
#   Hanya kunci publik yang ditempel ke server. Kunci pembuka tidak pernah menyentuh server ini.
# Aman dijalankan ulang: .env yang sudah ada tidak ditimpa (kecuali DOMAIN, VERSI, penerima cadangan).
set -euo pipefail

DOMAIN="${1:-}"
RME_VERSI="${RME_VERSI:-${2:-}}"
if [ -z "$DOMAIN" ]; then
  echo "Pemakaian: sudo RME_VERSI=<tag-atau-sha> bash pasang-server.sh <domain>" >&2
  exit 1
fi
if ! printf '%s' "$DOMAIN" | grep -Eq '^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$'; then
  echo "Domain tidak valid: $DOMAIN (huruf kecil, angka, titik, tanda hubung)" >&2
  exit 1
fi
if [ -z "$RME_VERSI" ]; then
  echo "RME_VERSI wajib diisi (tag rilis atau SHA commit). Pemasangan dari 'main' tidak diizinkan." >&2
  exit 1
fi
if ! printf '%s' "$RME_VERSI" | grep -Eq '^(v[0-9]+(\.[0-9]+){1,2}([.-][A-Za-z0-9]+)?|[0-9a-f]{7,40})$'; then
  echo "RME_VERSI tidak valid: $RME_VERSI (pakai tag rilis seperti v0.1.0 atau SHA commit 7-40 karakter heksadesimal; nama cabang seperti main tidak diizinkan)" >&2
  exit 1
fi
if [ "$(id -u)" -ne 0 ]; then
  echo "Jalankan dengan sudo." >&2
  exit 1
fi

AGE_RE='^age1[023456789acdefghjklmnpqrstuvwxyz]{58}$'
PENERIMA="${BACKUP_AGE_RECIPIENT:-}"
if [ -z "$PENERIMA" ] && [ -f /opt/rme-kapuas-app/deploy/.env ]; then
  PENERIMA=$(sed -n 's/^BACKUP_AGE_RECIPIENT=//p' /opt/rme-kapuas-app/deploy/.env | head -n1)
fi
if [ -z "$PENERIMA" ]; then
  echo "Cadangan wajib terenkripsi. Tempel KUNCI PUBLIK age (berawalan age1, dibuat di komputer terpercaya dengan age-keygen)."
  echo "JANGAN tempel kunci pembuka (AGE-SECRET-KEY-...)."
  if [ -r /dev/tty ]; then read -r -p "Kunci publik age: " PENERIMA < /dev/tty || PENERIMA=""; fi
fi
if ! printf '%s' "$PENERIMA" | grep -Eq "$AGE_RE"; then
  echo "BACKUP_AGE_RECIPIENT kosong atau bukan kunci publik age yang valid (age1 + 58 karakter). Pemasangan dibatalkan." >&2
  exit 1
fi

FOLDER=/opt/rme-kapuas-app

echo "== 1/5 Memasang Docker dan Git"
export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -y -q docker.io docker-compose-v2 git openssl iptables-persistent
systemctl enable --now docker

echo "== 2/5 Membuka port 80 dan 443"
# Image Ubuntu di Oracle Cloud memblokir port selain 22 lewat iptables. Port juga harus dibuka di Security List VCN.
for p in 80 443; do
  iptables -C INPUT -p tcp --dport "$p" -m state --state NEW -j ACCEPT 2>/dev/null \
    || iptables -I INPUT 1 -p tcp --dport "$p" -m state --state NEW -j ACCEPT
done
netfilter-persistent save >/dev/null 2>&1 || true

echo "== 3/5 Mengambil kode aplikasi"
if [ ! -d "$FOLDER/.git" ]; then
  git clone https://github.com/gazali-arch/rme-kapuas-app.git "$FOLDER"
fi
git -C "$FOLDER" fetch --tags --quiet origin
# Versi terpatok, detached. Tidak ada pull dari main.
git -C "$FOLDER" checkout --detach --quiet "$RME_VERSI^{commit}"
echo "Versi terpasang: $RME_VERSI ($(git -C "$FOLDER" rev-parse --short HEAD))"

echo "== 4/5 Menyiapkan konfigurasi"
ENV="$FOLDER/deploy/.env"
if [ ! -f "$ENV" ]; then
  umask 077
  {
    echo "DOMAIN=$DOMAIN"
    echo "DB_PASSWORD=$(openssl rand -hex 24)"
    echo "DB_PASSWORD_PEMILIK=$(openssl rand -hex 24)"
    echo "DB_PASSWORD_APP=$(openssl rand -hex 24)"
    echo "DB_PASSWORD_CADANGAN=$(openssl rand -hex 24)"
    echo "APP_TOTP_KEY=$(openssl rand -base64 32)"
    echo "APP_ENV=production"
    echo "BACKUP_AGE_RECIPIENT=$PENERIMA"
    echo "VERSI=$(git -C "$FOLDER" rev-parse --short HEAD)"
  } > "$ENV"
  BARU=1
else
  sed -i "s/^DOMAIN=.*/DOMAIN=$DOMAIN/; s/^VERSI=.*/VERSI=$(git -C "$FOLDER" rev-parse --short HEAD)/" "$ENV"
  if grep -q '^BACKUP_AGE_RECIPIENT=' "$ENV"; then
    sed -i "s/^BACKUP_AGE_RECIPIENT=.*/BACKUP_AGE_RECIPIENT=$PENERIMA/" "$ENV"
  else
    echo "BACKUP_AGE_RECIPIENT=$PENERIMA" >> "$ENV"
  fi
  BARU=0
  if ! grep -q '^DB_PASSWORD_APP=.\+' "$ENV" || ! grep -q '^DB_PASSWORD_PEMILIK=.\+' "$ENV" || ! grep -q '^DB_PASSWORD_CADANGAN=.\+' "$ENV"; then
    if docker volume inspect rme-kapuas_dbdata >/dev/null 2>&1; then
      echo "Server ini sudah punya database lama yang masih memakai superuser untuk aplikasi." >&2
      echo "Pemasangan DIHENTIKAN agar layanan yang berjalan tidak rusak. Lakukan dulu migrasi peran database:" >&2
      echo "  sudo bash $FOLDER/deploy/migrasi-peran-database.sh   (baca docs/catatan-peran-database.md)" >&2
      exit 1
    fi
    {
      echo "DB_PASSWORD_PEMILIK=$(openssl rand -hex 24)"
      echo "DB_PASSWORD_APP=$(openssl rand -hex 24)"
      echo "DB_PASSWORD_CADANGAN=$(openssl rand -hex 24)"
    } >> "$ENV"
  elif docker volume inspect rme-kapuas_dbdata >/dev/null 2>&1 && [ ! -f "$FOLDER/deploy/.peran-selesai" ]; then
    # .env sudah lengkap tetapi tidak ada penanda migrasi selesai (mis. migrasi-peran-database.sh gagal di tengah, atau
    # .env diisi tangan). Periksa keadaan database sebenarnya: peran rme_pemilik harus ada. Perlu db berjalan.
    ADA=$(cd "$FOLDER/deploy" && docker compose --env-file .env exec -T db psql -X -At -U rme -d rme \
      -c "SELECT 1 FROM pg_roles WHERE rolname = 'rme_pemilik'" 2>/dev/null || true)
    if [ "$ADA" = "1" ]; then
      date -u +%Y-%m-%dT%H:%M:%SZ > "$FOLDER/deploy/.peran-selesai"
    else
      echo "Database lama belum punya peran rme_pemilik dan penanda deploy/.peran-selesai tidak ada." >&2
      echo "Pemasangan DIHENTIKAN. Jalankan migrasi peran database (baca docs/catatan-peran-database.md):" >&2
      echo "  sudo bash $FOLDER/deploy/migrasi-peran-database.sh" >&2
      echo "Bila migrasi sudah dijalankan tetapi db sedang mati: sudo docker compose --env-file .env up -d --wait db, lalu ulangi." >&2
      exit 1
    fi
  fi
fi
mkdir -p "$FOLDER/deploy/cadangan"
chown 999:999 "$FOLDER/deploy/cadangan"

echo "== 5/5 Membangun dan menjalankan (5-15 menit pada pemasangan pertama)"
cd "$FOLDER/deploy"
docker compose --env-file .env up -d --build
if [ "$BARU" = 1 ]; then date -u +%Y-%m-%dT%H:%M:%SZ > "$FOLDER/deploy/.peran-selesai"; fi

echo
echo "Selesai. Buka https://$DOMAIN (sertifikat HTTPS dibuat otomatis dalam 1-2 menit)."
if [ "$BARU" = 1 ]; then
  echo
  echo "PENTING: salin baris-baris ini ke tempat aman (bukan di server ini). Tanpa keduanya database dan"
  echo "autentikator petugas tidak bisa dipulihkan bila server hilang."
  echo "Simpan juga kunci pembuka age (kunci-cadangan.txt) di dua tempat terpisah di luar server."
  grep -E '^(DB_PASSWORD|DB_PASSWORD_PEMILIK|DB_PASSWORD_APP|DB_PASSWORD_CADANGAN|APP_TOTP_KEY)=' "$ENV"
fi
echo
echo "Buat akun pertama, misalnya Admin Puskesmas Mantangai:"
echo "  cd $FOLDER/deploy && sudo docker compose exec app /app/akun tambah -u admin.mantangai -nama \"Nama Lengkap\" -peran admin_puskesmas -puskesmas pkm-mantangai"
echo
echo "Cadangan: status terakhir ada di $FOLDER/deploy/cadangan/status-terakhir.txt. Salinan luar server belum diatur"
echo "sampai BACKUP_SALIN_TUJUAN diisi atau salinan manual terjadwal dibuat (docs/catatan-deploy-p0.md)."
