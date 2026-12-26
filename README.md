# rme-kapuas-app

> **PROTOTIPE, BELUM UNTUK PRODUKSI.** Seluruh data di repositori ini adalah data dummy. Aplikasi masih dalam
> pengembangan dan belum dipakai melayani pasien. Jangan memasukkan data pasien atau pegawai sungguhan.

Sistem Digital Kesehatan Mandiri Daerah: **SIKDA-RME Kab. Kapuas**
(Dinas Kesehatan Kabupaten Kapuas, Kalimantan Tengah).

Repositori ini adalah satu-satunya repositori kode aplikasi (*modular monolith*, Go).

## Dokumen aturan
- `PRD.md`: kebutuhan produk dan arsitektur.
- `AGENTS.md`: aturan teknis mengikat bagi developer dan agen AI.

Acuan tambahan (regulasi, juknis, terminologi SATUSEHAT, master data) ada di
repositori terpisah `rme-kapuas-referensi`. Aplikasi tidak boleh bergantung pada
repositori tersebut saat berjalan.

## Aturan penting
- Repositori ini **publik** (dapat dibaca siapa saja). Dilarang keras menyimpan data pasien, data pegawai, token,
  atau rahasia lain. Pemindaian rahasia (gitleaks) berjalan pada setiap perubahan.
- Gunakan `.env` (tidak ikut di-*commit*) dan data dummy.
- Perubahan lewat *pull request* dan baru digabung setelah disetujui pemilik repositori serta seluruh pemeriksaan CI lulus.

## Status
Belum dipakai melayani pasien. Arah saat ini: uji coba di satu Puskesmas (Loket, Rawat Jalan, Laboratorium, Apotek,
Kasir, Rekam Medis, laporan dasar, dan cetak dokumen).

Yang ada di kode (semua diuji dengan data dummy):
- Loket dan Kasir, Rawat Jalan (Sakit, Sehat, CKG, resep termasuk racikan), Rekam Medis dengan tanda tangan PIN dan
  addendum (addendum baru untuk kunjungan Sakit; lihat `docs/catatan-addendum.md`), Laboratorium, Apotek (FEFO, LPLPO), Rawat Inap, Pustu, Posyandu.
- Laporan LB-1, 10 penyakit terbanyak, dan formulir lain dengan tutup buku bulanan.
- Cetak PDF resmi ber-QR lewat Typst (surat rujukan, keterangan sehat dan sakit, resume medis, kuitansi, hasil lab)
  dengan model kop surat per Puskesmas.
- Modul tingkat kabupaten: GFK, Labkesda, A-Dinkes (termasuk Brankas Arsip), dan portal publik.
- Login petugas dengan sesi di server, TOTP, jejak aktivitas yang tidak bisa diubah, dan pemisahan peran.

Penyimpanan:
- Dengan `DATABASE_URL` (PostgreSQL 16+), data klinis, akun, sesi, dan jejak disimpan di database. Migrasi berjalan
  otomatis saat server mulai, kecuali `APP_MIGRASI=mati`: `deploy/compose.yml` memakai itu dan menjalankan migrasi lewat layanan `migrasi` terpisah.
- Tanpa `DATABASE_URL` (hanya diizinkan dengan `APP_ENV=staging`), data disimpan di memori dan kembali ke data contoh
  setiap server dimulai ulang. Mode ini untuk uji lokal dan tes otomatis.
- Server dengan `APP_ENV` lain dari `staging` menolak start tanpa `DATABASE_URL`, `APP_TOTP_KEY`, dan TOTP wajib, atau bila `APP_DEMO_PASSWORD` terisi (`internal/config/config.go`, `docs/catatan-env-bawaan.md`).

Integrasi eksternal: SATUSEHAT baru mengirim Encounter rawat inap saat pulang dan belum diuji ke server sungguhan; pengirim P-Care/BPJS belum dibuat; verifikasi Dukcapil/IHS masih simulasi. Semuanya menunggu akun dan dokumen resmi.

## Menjalankan di komputer sendiri
Perlu [Go](https://go.dev/dl/). Dari folder repositori (PowerShell):

```powershell
powershell -ExecutionPolicy Bypass -File .\jalankan.ps1
```

Skrip itu menjalankan mode uji (`APP_ENV=staging`, data di memori). Buka http://127.0.0.1:8080, pilih Masuk Petugas →
RME Puskesmas. Akun contoh: `loket1`, `dokter1`, `perawat1`, `bidan1`, `apoteker1`, `lab1`, `kapus1`, `admin1`, kata
sandi `demo`. Kata sandi dan PIN tanda tangan hanya tampil di layar masuk bila `APP_TAMPIL_SANDI_DEMO=ya`
(`docs/catatan-login-sandi-demo.md`).

## Memasang di server
Lihat `docs/uji-coba-cloud.md` (langkah pemasangan), `docs/catatan-deploy-p0.md` (pemasangan terpatok versi dan
cadangan terenkripsi), dan `deploy/env.contoh` (variabel lingkungan). Produksi tidak membuat akun contoh.

## Pemeriksaan sebelum mengirim perubahan
`gofmt -l .` (tanpa keluaran), `go vet ./...`, `golangci-lint run ./...`, dan `go test -race ./...`. Perubahan pada
`db/queries` juga perlu `sqlc generate`; komit hasilnya (CI memeriksa tidak ada selisih).

## Lisensi
Belum ditetapkan. Seluruh hak cipta berada pada pemilik repositori sampai ada keputusan kelembagaan.
