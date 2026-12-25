# Catatan deploy P0 (sebelum data pasien nyata)

## Cadangan wajib terenkripsi (fail-closed)
- `deploy/cadangan.sh` tidak lagi membuat cadangan polos. Tanpa `BACKUP_AGE_RECIPIENT` yang valid (`age1` + 58 karakter, diterima `age`), putaran dibatalkan, log mencatat `GALAT`, dan `deploy/cadangan/status-terakhir.txt` berisi `status: GAGAL`. Dengan `CADANGAN_SEKALI=1` skrip keluar non-nol.
- Status berhasil: `status: BERHASIL`. Bila salinan luar server diatur tetapi gagal: `status: SEBAGIAN` (cadangan lokal tetap ada).
- Berkas status tidak memuat kunci atau rahasia.
- Retensi lokal (hapus berkas lebih tua dari `BACKUP_RETENSI_HARI`) hanya jalan bila putaran berhasil dan salinan luar server tidak gagal.
- Layanan cadangan tetap hidup setelah putaran gagal dan mencoba lagi setelah `BACKUP_JEDA_DETIK` (bawaan 24 jam). Nilai `.env` baru terbaca setelah kontainer dibuat ulang (`docker compose up -d`).

## Salinan di luar server
Lokasi dan biaya **menunggu keputusan Zali**. Yang tersedia sekarang:
- Setiap putaran mencatat `PERINGATAN: salinan luar server belum diatur` selama `BACKUP_SALIN_TUJUAN` kosong.
- `cadangan.sh` sudah mendukung `BACKUP_SALIN_TUJUAN` (rsync/scp lewat SSH, kunci di `BACKUP_SALIN_KUNCI`), tetapi image cadangan (`postgres:16` + `age`) **tidak memuat rsync/ssh**, dan variabel ini sengaja belum diteruskan di `compose.yml`. Paket tidak ditambahkan sebelum lokasi diputuskan.
- Sementara: salinan manual terjadwal dari host. Contoh cron harian di server (penanggung jawab wajib ditunjuk):

```
30 3 * * * rsync -t /opt/rme-kapuas-app/deploy/cadangan/*.age pengguna@server-cadangan:/arsip/rme/
```

Hanya berkas `.age` (terenkripsi) yang disalin.

## Pemasangan terpatok versi
- `pasang-server.sh` wajib diberi `RME_VERSI` dan menolak jalan tanpa itu. Hanya tag rilis (`v0.1.0`, `v1.2.3-rc1`) atau SHA commit 7-40 heksadesimal yang diterima; nama cabang seperti `main` ditolak. Kode di-checkout *detached* pada versi itu; tidak ada `git pull` dari `main`.
- Cara membuat tag rilis (oleh Zali atau koordinator, setelah PR ditinjau dan di-merge): di GitHub, buka **Releases → Draft a new release**, isi tag misalnya `v0.1.0` pada `main`, lalu **Publish**.
- Contoh pemasangan:

```
sudo apt-get install -y git
sudo git clone https://github.com/gazali-arch/rme-kapuas-app.git /opt/rme-kapuas-app
sudo RME_VERSI=v0.1.0 BACKUP_AGE_RECIPIENT=age1... bash /opt/rme-kapuas-app/deploy/pasang-server.sh rme-uji.contoh.id
```

- Kunci publik age dibuat di komputer terpercaya, bukan di server: `age-keygen -o kunci-cadangan.txt`. Simpan `kunci-cadangan.txt` (kunci pembuka) di dua tempat terpisah di luar server.

## `.dockerignore`
Konteks build aplikasi adalah akar repo (`compose.yml`, `context: ..`), sehingga `deploy/.env` dan `deploy/cadangan/` dulu ikut terkirim ke tahap build. Kini `**/.env`, `**/.env.*`, `**/cadangan`, dan berkas dump/age diabaikan di mana pun. `deploy/env.contoh` tetap ikut. Build tidak membutuhkan berkas-berkas itu (Dockerfile hanya memakai kode Go, `go.mod`, dan aset). Image cadangan dan uji-pulih memakai konteks `deploy/`; `deploy/.dockerignore` (`*`) mencegah `deploy/.env` dan `deploy/cadangan/` terkirim ke daemon build (Dockerfile-nya tidak menyalin berkas apa pun). Belum diuji dengan `docker build` di sandbox (Docker tidak tersedia); CI menjalankannya di job `docker`. Cache build lama di server sebaiknya dibersihkan sekali: `sudo docker builder prune -a`.

## Wajib diisi operator sebelum data nyata
1. `DOMAIN` yang mengarah ke IP server.
2. `DB_PASSWORD` (dibuat otomatis oleh pemasang) disalin ke luar server.
3. `APP_TOTP_KEY` (dibuat otomatis) disalin ke luar server. Tanpa ini autentikator petugas tidak bisa dipulihkan.
4. `BACKUP_AGE_RECIPIENT` (kunci publik age).
5. Kunci pembuka age di dua tempat di luar server.
6. Satu uji pulih penuh yang berhasil (`docs/catatan-cadangan.md`, bagian uji pulih penuh).
7. Salinan luar server (cron di atas atau keputusan Zali).

Tes: `deploy/cadangan.test.sh` (berjalan di CI bersama `deploy/uji-pulih.test.sh`).

## Peran database terpisah
Aplikasi tidak lagi memakai superuser. `rme_app` (aplikasi), `rme_pemilik` (hanya layanan `migrasi`), `rme_cadangan` (cadangan dan uji pulih). Instalasi baru otomatis; server lama lewat `deploy/migrasi-peran-database.sh` (manual, setelah cadangan). Pemasang menolak memperbarui server lama sebelum itu. Detail, risiko, dan pemulihan: `docs/catatan-peran-database.md`. `.env` baru butuh `DB_PASSWORD_PEMILIK`, `DB_PASSWORD_APP`, `DB_PASSWORD_CADANGAN`.
