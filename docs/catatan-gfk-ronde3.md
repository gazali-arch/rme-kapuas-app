# Catatan Sesi GFK — Ronde 3

Tanggal: 23 Desember 2026  
Pemilik proyek: Zali (`gazali-arch`)  
Basis cabang: `origin/main` (`bdf98ca`, setelah seluruh PR GFK Ronde 1 & 2 serta PR #298 di-merge)  
Remote push: fork `pranklemper-ship-it/rme-kapuas-app` (pembuatan PR lintas-fork lewat CLI masih dibatasi `HTTP 403 Resource not accessible by integration`).

## 1. Keputusan Zali yang Dijalankan di Ronde 3

1. **Ringkasan agregat pengajuan obat (LPLPO) untuk Dinkes:** dibuka lewat rute baca-saja `/gfk/rekap-pengajuan` (+ ekspor `.xlsx`) khusus `gfk` dan `dinkes_bidang` berbidang, dengan tampilan awal ringkas dan **pilihan sembunyikan/tampilkan (hide/show)** agar laporan panjang tidak langsung terbuka di layar Admin maupun pengguna.
2. **Alur SBBK:** dipertahankan langsung menambah stok Apotek Puskesmas tujuan agar operasional cepat, dilengkapi fitur baru **SBBK Koreksi** (jurnal balik stok atomik, *append-only*, tanpa hapus data) bila terjadi salah kirim.
3. **Akses repo referensi `gazali-arch/rme-kapuas-referensi`:** masih belum dapat dibaca dari lingkungan ini (lihat Bagian 6 untuk penjelasan singkat non-teknis).

## 2. Daftar Cabang & PR Ronde 3

| No | Cabang | Commit | Risiko | Berkas Bersama yang Disentuh | Verifikasi Lokal | Peninjau Independen |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `feat/gfk-rekap-pengajuan-dinkes` | `9dcbdde` | **PERUBAHAN BERISIKO** (izin baru `IzinGFKRekap` & rute lintas peran) | `internal/platform/auth/izin.go`, `cmd/server/main.go`, `templates/layouts/logistics.html` | `gofmt`, `go vet`, `golangci-lint` (0), `go test -race` PASS | **SETUJU** (setelah perbaikan rumus `Kebutuhan` per status Puskesmas & pencocokan rute tepat) |
| 2 | `fix/gfk-susulan-tinjauan-ronde2` | `69ac776` | Menengah (konsistensi DB/audit/UI) | `db/queries/apotek.sql`, `internal/db/*`, `internal/modules/apotek/*`, `templates/pages/apotek_impor.html` | `sqlc diff` bersih, `gofmt`, `go vet`, `golangci-lint` (0), `go test -race` PASS | **SETUJU** |
| 3 | `fix/apotek-hardening-integritas-stok` | `66609f6` | **PERUBAHAN BERISIKO** (validasi stok, SQL distribusi, batas jumlah) | `db/queries/apotek.sql`, `internal/db/apotek.sql.go`, `internal/modules/apotek/*` | `sqlc diff` bersih, `gofmt`, `go vet`, `golangci-lint` (0), `go test -race` PASS | **SETUJU** (setelah perbaikan URL tes `POST /rme/apotek/terima`) |
| 4 | `feat/gfk-ux-filter-dan-bantuan` | `88d036d` | Rendah (UX, template, CSS minimal) | `templates/layouts/logistics.html`, `static/css/app.css` (6 baris terisolasi) | `gofmt`, `go vet`, `golangci-lint` (0), `go test -race` PASS | **SETUJU** (setelah perbaikan CSS `.dropdown.bantuan` & `.gfk-cari` serta cakupan tes) |
| 5 | `feat/gfk-sbbk-koreksi` | `ecb6d6a` | **PERUBAHAN BERISIKO** (migrasi `00061`, kueri `sqlc`, jurnal balik atomik) | `db/queries/gfk.sql`, `internal/db/*`, `internal/modules/apotek/*` | `sqlc diff` bersih, `gofmt`, `go vet`, `golangci-lint` (0), `go test -race` PASS | **SETUJU** (setelah ganti advisory lock `740202`→`740203`, key struct ED duplikat, urutan kunci `asal`→`tujuan`, anti N+1, & cek constraint `23505`) |
| 6 | `docs/catatan-gfk-ronde3` | (cabang ini) | Dokumentasi saja | Tidak ada | Tidak ada perubahan kode | — |

Tautan compare siap klik untuk membuka PR di GitHub:
1. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/gfk-rekap-pengajuan-dinkes?expand=1
2. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/gfk-susulan-tinjauan-ronde2?expand=1
3. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/apotek-hardening-integritas-stok?expand=1
4. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/gfk-ux-filter-dan-bantuan?expand=1
5. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/gfk-sbbk-koreksi?expand=1
6. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:docs/catatan-gfk-ronde3?expand=1

Catatan potensi rebase ringan saat merge berurutan:
- PR 1 dan PR 4 sama-sama menambah elemen di `templates/layouts/logistics.html` dan `internal/modules/gfk/handlers.go`.
- PR 2 dan PR 3 sama-sama menyentuh `db/queries/apotek.sql` + `internal/db/apotek.sql.go` + `internal/modules/apotek/postgres.go`.
- PR 3 mengganti `jml()` menjadi `jmlCek()`, sehingga bila PR 5 di-merge sesudah PR 3, panggilan `jml()` di `internal/modules/apotek/sbbk_koreksi.go` disarankan ikut diganti ke `jmlCek()`.
- PR 1 sengaja **tidak** menyentuh `templates/layouts/dinkes.html`; sesi Dinkes tinggal menautkan menu `/gfk/rekap-pengajuan` di header A-Dinkes.

## 3. Hasil Peran Penguji (Uji HTTP Nyata di Server Staging `127.0.0.1:18080`)

Lingkungan: `APP_ENV=staging APP_SATUSEHAT=mati` tanpa `DATABASE_URL`, kata sandi demo acak (tidak dicatat di mana pun). Server dimatikan bersih sesudah uji, port `18080` terkonfirmasi `CLOSED`, dan berkas sementara dihapus.

- **PR 1 (`feat/gfk-rekap-pengajuan-dinkes`):**
  - `GET /healthz` → `200`.
  - Login `gfk1`, `dinkes1`, `dinkes0`, `apoteker1`, `pustu1`, `admin1` → seluruhnya `200`.
  - `/gfk/rekap-pengajuan` & `/gfk/rekap-pengajuan/ekspor.xlsx`: `gfk1`=`200`/`200`, `dinkes1`=`200`/`200` (`8.053` byte `.xlsx`), `dinkes0` (tanpa bidang)=`403`/`403`, `apoteker1`=`403`/`403`, `pustu1`=`403`/`403`, `admin1`=`403`/`403`.
  - Default hide/show: `0` panel `data-lipat-rekap open` untuk `dinkes1` maupun `gfk1`.
  - Zero Patient Data: `0` kemunculan `nik pasien`, `no. rm`, `diagnosis`, `soap`.
  - Batas ketat rute `dinkes1`: `GET /gfk`, `/gfk/stok`, `/gfk/rekap-pengajuan-lain`, `/gfk/rekap-pengajuan/../stok`, dan `POST /gfk/rekap-pengajuan` → seluruhnya `403`.
- **PR 5 (`feat/gfk-sbbk-koreksi`):**
  - `GET /healthz` → `200`.
  - `gfk1` buat SBBK (`SBBK/GFK/2026/0001`) → buka cetak awal (`200`, formulir koreksi tampil) → `POST /gfk/sbbk/koreksi` pertama → `303` → percobaan koreksi kedua pada SBBK sama → `422` → cetak sesudah (`200`, status `SBBK-KOR/GFK/` tampil, `0` kata kunci pasien).
  - `apoteker1` dan `dinkes1` `POST /gfk/sbbk/koreksi` → `403`.

## 4. Ringkasan Audit Keamanan & Data

- **Zero Patient Data:** terjaga penuh di seluruh halaman baru, ekspor `.xlsx`, koreksi SBBK, dan entri `audit_logs`.
- **RBAC ketat:** `IzinGFKRekap` hanya diberikan ke `gfk` dan `dinkes_bidang` (tanpa bidang `dinkes0` tetap ditolak `403`); pencocokan rute tepat untuk `GET`/`HEAD` di `cmd/server/main.go` menutup prefix collision, path traversal, dan metode mutasi.
- **Konkurensi & integritas database:** bentrok advisory lock `740202` (dengan `labkesda.sql`) ditemukan oleh peninjau independen PR 5 dan sudah diperbaiki menjadi **`740203`**; urutan penguncian baris `stok_obat` diselaraskan (`asal` → `tujuan`) untuk mencegah deadlock PostgreSQL `40P01`.
- **Injeksi rumus & CSP:** ekspor Excel dilindungi `amanSel()` (termasuk spasi ASCII dan LF); seluruh UI baru bebas skrip/handler inline CSP.

## 5. Penjelasan Non-Teknis Tentang Repo Referensi

Saat saya mencoba membaca `https://github.com/gazali-arch/rme-kapuas-referensi`, GitHub menjawab *"repository not found" (404)*. Artinya bukan berarti isi referensinya hilang atau kurang, melainkan **akun integrasi GitHub yang dipakai agen (`pranklemper-ship-it`) belum diberi izin baca (*Collaborator — Read*)** ke repo privat tersebut.
- Bila Zali ingin saya memverifikasi massal kode obat KFA resmi dari repo referensi pada ronde berikutnya, cukup tambahkan akun `pranklemper-ship-it` sebagai kolaborator baca (*Read*) di Settings → Collaborators pada repo `rme-kapuas-referensi`.
- Selama akses belum diberikan, kode KFA di aplikasi tetap aman memakai katalog resmi lokal dan obat yang belum terverifikasi otomatis dibiarkan kosong dengan tanda **"Perlu konfirmasi"**.

## 6. Pemisahan Jujur: Sudah Diuji vs Belum Terverifikasi

- **Sudah diuji di VM ini:**
  - `sqlc diff` bersih pada seluruh PR yang menyentuh SQL (`PR 2`, `PR 3`, `PR 5`).
  - `gofmt -l`, `go vet`, `golangci-lint run` (`0 issues`), dan `go test -race` lulus pada seluruh paket terdampak (`auth`, `apotek`, `gfk`, dan tes terkait di `cmd/server`).
  - Uji HTTP nyata di server staging lokal untuk PR 1 dan PR 5.
  - Seluruh 5 PR kode ditinjau sub-agen independen terpisah dan mendapat verdict **SETUJU**.
- **Belum terverifikasi (dugaan/menunggu CI):**
  - Uji integrasi PostgreSQL nyata (`TestPostgresEditCepat`, `TestPostgresHardeningDistribusiDanBatas`, `TestPostgresSBBKKoreksi`, serta migrasi naik/turun `00061_sbbk_koreksi.sql`) karena `DATABASE_URL_UJI` tidak tersedia lokal; akan teruji otomatis saat PR dijalankan di CI GitHub Actions.
  - Cetak PDF SBBK ber-QR via Typst (Typst belum terpasang di VM lokal).
  - Verifikasi silang daftar obat KFA lengkap dari repo privat `rme-kapuas-referensi` (belum ada akses baca).
