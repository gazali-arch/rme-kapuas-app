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
Prototipe Fase 1A dengan data dummy: Loket dan Kasir, Rawat Jalan (Sakit, Sehat, CKG), Rekam Medis Pasien dengan
tanda tangan PIN, Laboratorium, Apotek (FEFO, LPLPO), serta laporan LB-1 dan 10 penyakit terbanyak. Belum
tersambung ke SATUSEHAT, BPJS, atau Dukcapil.

## Menjalankan di komputer sendiri
Perlu [Go](https://go.dev/dl/). Dari folder repositori (PowerShell):

```powershell
powershell -ExecutionPolicy Bypass -File .\jalankan.ps1
```

Buka http://127.0.0.1:8080, pilih Masuk Petugas → RME Puskesmas. Akun contoh (lingkungan uji): `loket1`, `dokter1`,
`perawat1`, `bidan1`, `apoteker1`, `lab1`, `kapus1`, `admin1`, sandi `demo`, PIN tanda tangan `246810` (hanya tampil di layar masuk bila `APP_TAMPIL_SANDI_DEMO=ya` di staging).
Tanpa `DATABASE_URL`, data disimpan di memori dan kembali ke data contoh setiap kali aplikasi dijalankan ulang.

## Lisensi
Belum ditetapkan. Seluruh hak cipta berada pada pemilik repositori sampai ada keputusan kelembagaan.
