# Uji coba di server cloud

Panduan menjalankan SIKDA-RME untuk uji coba di beberapa Puskesmas. PRD menetapkan produksi di server Linux
Diskominfosantik; tahap uji coba memakai server cloud sewaan (keputusan Tim IT Dinkes, Desember 2026). Berkas di
`deploy/` sama-sama dipakai nanti saat pindah ke server Diskominfosantik.

## 1. Syarat server

- **Lokasi pusat data di Indonesia** (mis. region Jakarta). Uji coba di Puskesmas berarti data pasien sungguhan, dan
  Dinkes adalah penyelenggara sistem elektronik lingkup publik yang wajib menyimpan datanya di Indonesia
  (PP 71/2019). Layanan yang hanya punya region Singapura atau luar negeri tidak dipakai untuk data pasien.
- Ubuntu 24.04, 2 vCPU, 4 GB RAM, disk 40 GB SSD (cukup untuk beberapa Puskesmas uji coba).
- Alamat (subdomain) yang diarahkan ke IP server, mis. `rme-uji.kapuaskab.go.id` (minta ke Diskominfosantik).
- Port 80 dan 443 terbuka. Port 5432 (database) **tidak** dibuka ke internet.

## 2. Pemasangan pertama

Untuk server gratis Oracle Cloud (region Batam) dan subdomain DuckDNS, ikuti `docs/server-gratis.md`; pemasangan
cukup satu perintah (`deploy/pasang-server.sh`). Cara manual:

Masuk ke server lewat SSH, lalu:

```bash
sudo apt-get update && sudo apt-get install -y docker.io docker-compose-v2 git
git clone https://github.com/gazali-arch/rme-kapuas-app.git
cd rme-kapuas-app/deploy
cp env.contoh .env
openssl rand -base64 32   # salin hasilnya ke APP_TOTP_KEY
nano .env        # isi DOMAIN, DB_PASSWORD (24+ karakter huruf dan angka), dan APP_TOTP_KEY
sudo docker compose --env-file .env up -d --build
```

Buka `https://<DOMAIN>`. Sertifikat HTTPS dibuat otomatis dalam 1–2 menit.

Dengan `APP_ENV=production` tidak ada akun contoh dan tidak ada data pasien contoh. Akun dibuat Tim IT (langkah 3).

## 3. Membuat akun petugas

Tim IT cukup membuat **satu akun Admin Puskesmas** per Puskesmas uji coba dengan perintah di bawah. Setelah itu Admin
Puskesmas membuat dan mengelola akun petugas lain sendiri lewat **Administrasi → Akun dan peran** (buat akun, tambah
atau cabut peran, reset kata sandi tatap muka, lepas pegawai mutasi). Peran Kepala Puskesmas, Admin Puskesmas, dan peran
tingkat kabupaten tetap lewat Tim IT.

Setiap akun diikat ke satu Puskesmas. Petugas tidak bisa masuk atau berpindah ke Puskesmas lain. Kata sandi sementara
tampil sekali; serahkan langsung kepada petugas. Saat masuk pertama petugas wajib menggantinya.

```bash
cd ~/rme-kapuas-app/deploy
# daftar kode peran
sudo docker compose exec app /app/akun daftar-peran
# akun baru; kata sandi sementara tampil sekali, serahkan langsung kepada petugas
sudo docker compose exec app /app/akun tambah -u siti.mantangai -nama "Siti Contoh, Amd.Kep" -peran perawat -puskesmas pkm-mantangai
# peran tambahan (mis. kepala Puskesmas yang juga dokter)
sudo docker compose exec app /app/akun peran -u budi.mantangai -peran dokter -puskesmas pkm-mantangai
# lupa kata sandi
sudo docker compose exec app /app/akun sandi -u siti.mantangai
# HP Kapus/Admin hilang: cabut aplikasi autentikator, petugas memasang ulang saat masuk
sudo docker compose exec app /app/akun reset-totp -u budi.mantangai
# pegawai mutasi (akun tidak dihapus)
sudo docker compose exec app /app/akun nonaktif -u siti.mantangai
```

Peran `kapus` dan `admin_puskesmas` wajib verifikasi dua langkah (TOTP). Saat masuk pertama mereka memindai kode QR
dengan aplikasi autentikator di HP (Google Authenticator, Microsoft Authenticator, atau Aegis) dan menyimpan 8 kode
pemulihan. Simpan salinan `APP_TOTP_KEY` di tempat aman; bila hilang, semua autentikator harus dipasang ulang.

ID Puskesmas ada di `data/wilayah/puskesmas.csv` kolom `id` (mis. `pkm-mantangai`, `pkm-palingkau`).
Setiap perintah tercatat di jejak aktivitas.

## 4. Memperbarui aplikasi

```bash
cd ~/rme-kapuas-app && git pull && cd deploy && sudo docker compose --env-file .env up -d --build
```

Migrasi database berjalan otomatis saat aplikasi mulai. Sesi petugas hilang saat aplikasi dimulai ulang (sesi masih
di memori), jadi perbarui di luar jam pelayanan.

## 5. Cadangan

Layanan `cadangan` menyimpan salinan database harian di `deploy/cadangan/` selama 14 hari. Salin juga ke tempat lain
(mis. unduh mingguan ke komputer Dinkes) karena cadangan di server yang sama hilang bila servernya hilang.

Uji pemulihan (sebaiknya sebulan sekali, ke database terpisah):

```bash
sudo docker compose exec -T db createdb -U rme rme_pulih
sudo docker compose exec -T db pg_restore -U rme -d rme_pulih < cadangan/<berkas>.dump
```

## 6. Yang belum ada (perlu dilengkapi selama uji coba)

- Sesi di database (agar petugas tidak keluar saat aplikasi diperbarui).
- Bridging SATUSEHAT, BPJS, dan Dukcapil.
- Pemantauan server dan peringatan otomatis.
