#!/usr/bin/env bash
# Pemasangan SIKDA-RME di server Ubuntu baru (mis. Oracle Cloud Always Free region Batam) dengan satu perintah:
#
#   curl -fsSL https://raw.githubusercontent.com/gazali-arch/rme-kapuas-app/main/deploy/pasang-server.sh | sudo bash -s -- <domain>
#
# <domain> adalah alamat yang sudah diarahkan ke IP server, mis. rme-kapuas.duckdns.org atau rme-uji.kapuaskab.go.id.
# Aman dijalankan ulang: .env yang sudah ada tidak ditimpa, aplikasi diperbarui ke versi terbaru.
set -euo pipefail

DOMAIN="${1:-}"
if [ -z "$DOMAIN" ]; then
  echo "Pemakaian: sudo bash pasang-server.sh <domain>" >&2
  exit 1
fi
if ! printf '%s' "$DOMAIN" | grep -Eq '^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$'; then
  echo "Domain tidak valid: $DOMAIN (huruf kecil, angka, titik, tanda hubung)" >&2
  exit 1
fi
if [ "$(id -u)" -ne 0 ]; then
  echo "Jalankan dengan sudo." >&2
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
if [ -d "$FOLDER/.git" ]; then
  git -C "$FOLDER" pull --ff-only
else
  git clone https://github.com/gazali-arch/rme-kapuas-app.git "$FOLDER"
fi

echo "== 4/5 Menyiapkan konfigurasi"
ENV="$FOLDER/deploy/.env"
if [ ! -f "$ENV" ]; then
  umask 077
  {
    echo "DOMAIN=$DOMAIN"
    echo "DB_PASSWORD=$(openssl rand -hex 24)"
    echo "APP_TOTP_KEY=$(openssl rand -base64 32)"
    echo "APP_ENV=production"
    echo "VERSI=$(git -C "$FOLDER" rev-parse --short HEAD)"
  } > "$ENV"
  BARU=1
else
  sed -i "s/^DOMAIN=.*/DOMAIN=$DOMAIN/; s/^VERSI=.*/VERSI=$(git -C "$FOLDER" rev-parse --short HEAD)/" "$ENV"
  BARU=0
fi
mkdir -p "$FOLDER/deploy/cadangan"
chown 999:999 "$FOLDER/deploy/cadangan"

echo "== 5/5 Membangun dan menjalankan (5-15 menit pada pemasangan pertama)"
cd "$FOLDER/deploy"
docker compose --env-file .env up -d --build

echo
echo "Selesai. Buka https://$DOMAIN (sertifikat HTTPS dibuat otomatis dalam 1-2 menit)."
if [ "$BARU" = 1 ]; then
  echo
  echo "PENTING: salin dua baris ini ke tempat aman (bukan di server ini). Tanpa keduanya database dan"
  echo "autentikator petugas tidak bisa dipulihkan bila server hilang."
  grep -E '^(DB_PASSWORD|APP_TOTP_KEY)=' "$ENV"
fi
echo
echo "Buat akun pertama, misalnya Admin Puskesmas Mantangai:"
echo "  cd $FOLDER/deploy && sudo docker compose exec app /app/akun tambah -u admin.mantangai -nama \"Nama Lengkap\" -peran admin_puskesmas -puskesmas pkm-mantangai"
