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
nano .env        # isi DOMAIN, DB_PASSWORD (24+ karakter huruf dan angka), APP_TOTP_KEY, dan BACKUP_AGE_RECIPIENT (wajib, lihat docs/catatan-deploy-p0.md)
sudo docker compose --env-file .env up -d --build
```

Buka `https://<DOMAIN>`. Sertifikat HTTPS dibuat otomatis dalam 1–2 menit.

Dengan `APP_ENV=production` TOTP selalu wajib (bila `APP_TOTP=mati` sampai ke server lewat cara lain, server menolak start; compose bawaan tidak meneruskan variabel ini) dan tidak ada akun contoh dan tidak ada data pasien contoh. Akun dibuat Tim IT (langkah 3).

Di `staging`, halaman masuk tidak menampilkan kata sandi contoh dan PIN kecuali `APP_TAMPIL_SANDI_DEMO=ya` diisi di `.env`. Staging tidak boleh memuat data nyata. Lihat `docs/catatan-login-sandi-demo.md`.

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

Pasang hanya versi yang sudah ditinjau (tag rilis atau SHA commit), bukan `main` terbaru:

```bash
cd ~/rme-kapuas-app && git fetch --tags && git checkout --detach v0.1.1 && cd deploy && sudo docker compose --env-file .env up -d --build
```

Ganti `v0.1.1` dengan tag rilis yang dituju. Server yang dipasang lewat `deploy/pasang-server.sh` cukup menjalankan ulang
skrip dengan `RME_VERSI` baru.

Migrasi database berjalan otomatis saat aplikasi mulai. Sesi petugas tersimpan di database, jadi petugas tidak perlu
masuk ulang setelah pembaruan. Tetap lakukan di luar jam sibuk karena layanan berhenti sekitar satu menit.

## 5. Cadangan

Layanan `cadangan` membuat dua berkas per hari di `deploy/cadangan/`: dump database (`rme-*.dump.age`) dan arsip
tar volume `brankasdata` (`brankas-*.tar.age`). Keduanya dienkripsi dengan kunci publik age (`BACKUP_AGE_RECIPIENT`
di `.env`), jadi server tidak menyimpan kunci pembuka. Bila variabel kosong atau tidak valid, **tidak ada
cadangan dibuat** (fail-closed) dan `deploy/cadangan/status-terakhir.txt` berisi `status: GAGAL`; periksa berkas itu setiap hari. Salinan lokal disimpan `BACKUP_RETENSI_HARI` hari (bawaan 14).
Salinan di luar server dengan retensi panjang belum ditentukan; lihat `docs/catatan-cadangan.md`.

Layanan `uji-pulih` berjalan pada awal bulan berikutnya: memeriksa cadangan terbaru, memulihkannya ke database
sementara, memeriksa tabel inti, jumlah baris, dan trigger penolak ubah/hapus, lalu menghapus database sementara.
Tanpa kunci pembuka di server, uji ini hanya memeriksa kepala berkas age dan berstatus `SEBAGIAN`. Uji pulih penuh
dilakukan dengan kunci pembuka sesuai `docs/catatan-cadangan.md`. Isi cadangan tidak ditampilkan ke log.

```bash
cd ~/rme-kapuas-app/deploy
# Lihat peringatan/galat cadangan
sudo docker compose --env-file .env logs cadangan | tail -20
# Jalankan uji manual (status SEBAGIAN bila tanpa kunci pembuka)
sudo docker compose --env-file .env exec -T uji-pulih /usr/local/bin/uji-pulih.sh
# Lihat ringkasan (metadata dan jumlah baris saja)
cat cadangan/uji-pulih-terakhir.txt
```

## 6. Yang belum ada (perlu dilengkapi selama uji coba)

- Bridging SATUSEHAT, BPJS, dan Dukcapil.
- Pemantauan server dan peringatan otomatis.
