# Catatan Sesi GFK — Ronde 2

Tanggal: 23 Desember 2026  
Pemilik proyek: Zali (`gazali-arch`)  
Basis cabang: `origin/main` (`3ea3fb0`, setelah PR #281 di-merge)  
Remote push: fork `pranklemper-ship-it/rme-kapuas-app` (push langsung dan pembuatan PR ke `gazali-arch/rme-kapuas-app` masih dibatasi HTTP 403 oleh izin integrasi GitHub).

## 1. Keputusan Zali yang Dijalankan di Ronde 2

1. **Akses GitHub:** diizinkan oleh Zali, namun `gazali-arch/rme-kapuas-referensi` masih mengembalikan HTTP 404 dan push langsung ke `origin` masih HTTP 403. Seluruh cabang ronde 2 di-push ke fork `pranklemper-ship-it/rme-kapuas-app`.
2. **Alur SBBK:** tetap melalui Apotek Puskesmas induk (tidak ada SBBK langsung ke Pustu).
3. **3B — Pengajuan LPLPO dua langkah Puskesmas → GFK:** Apoteker Puskesmas mengirim LPLPO (`DIAJUKAN`) → GFK meninjau, menyesuaikan jumlah bila perlu, lalu menyetujui (`DISETUJUI`) → dasar pengisian otomatis (prefill) formulir SBBK.
4. **Template Excel & edit cepat:** template `.xlsx` + unggahan longgar (kode KFA opsional; yang tidak ada di katalog resmi dibiarkan kosong dan ditandai **"Perlu konfirmasi"**) + edit cepat klik 2x untuk GFK dan Apotek Puskesmas.
5. **Radar 26 Puskesmas diperluas:** mencakup stok menipis (`StokMenipis`) dan sub-stok Pustu (`desa:*`) sebagai data agregat obat saja (Zero Patient Data).
6. **Temuan luar wilayah ronde 1 (`GFK-06`, `GFK-11`, `GFK-12`, `GFK-13`):** hanya `GFK-13` (fallback DB untuk SBBK > 90 hari) yang berada di wilayah GFK dan diselesaikan pada PR 1 ronde 2. `GFK-06`, `GFK-11`, dan `GFK-12` tetap tidak disentuh.
7. **Konsolidasi `aman()`:** mengikuti pola PR #274 per paket (sudah di-merge via PR #281).

## 2. Daftar Cabang & PR Ronde 2

| No | Cabang | Commit | Risiko | Berkas Bersama | Pemeriksaan Lokal | Peninjau Independen |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `fix/gfk-sbbk-fallback-db` | `a920054` | **PERUBAHAN BERISIKO** (`GFK-13`) | `db/queries/gfk.sql`, `internal/db/gfk.sql.go`, `internal/modules/apotek/{store,sbbk}.go` | `gofmt`, `sqlc diff`, `go vet`, `golangci-lint` (0), `go test -race` PASS (uji PG skipped lokal) | **SETUJU** |
| 2 | `feat/gfk-radar-stok-menipis-dan-pustu` | `d26dbb5` | Menengah (layar & radar bersama) | `internal/modules/apotek/radar.go`, `templates/pages/gfk_radar.html` | `gofmt`, `go vet`, `golangci-lint` (0), `go test -race` PASS | **SETUJU** |
| 3 | `feat/gfk-impor-excel-dan-edit-cepat` | `eb5d312` | **PERUBAHAN BERISIKO** (unggahan Excel, penerimaan tanpa KFA resmi, edit cepat) | `db/queries/apotek.sql`, `internal/db/apotek.sql.go`, `internal/modules/apotek/*`, `templates/layouts/logistics.html`, `templates/pages/apotek_stok.html` | `gofmt`, `sqlc diff`, `go vet`, `golangci-lint` (0), `go test -race` PASS | **SETUJU** (setelah tutup bypass `j_=` di `sbbkBuat` & `KirimSBBK`, `%q` audit, dan hapus token hanya saat pemilik/unit cocok atau kedaluwarsa) |
| 4 | `feat/lplpo-kirim-dan-persetujuan-gfk` | `13bbad4` | **PERUBAHAN BERISIKO** (migrasi `00060`, kueri `sqlc` baru, alur persetujuan) | `db/queries/gfk.sql`, `internal/db/*`, `internal/modules/apotek/*`, `templates/pages/apotek_lplpo.html` | `gofmt`, `sqlc diff`, `go vet`, `golangci-lint` (0), `go test -race` PASS (uji PG skipped lokal) | **SETUJU** |
| 5 | `docs/catatan-gfk-ronde2` | (cabang ini) | Dokumentasi saja | Tidak ada | `gofmt` | Menunggu tinjauan PR 5 |

Catatan penting:
- Pada PR 3, kode KFA kosong/tidak resmi disimpan `""` dengan label **"Perlu konfirmasi"**, tidak dihitung menyatu dalam ringkasan jumlah obat (`tanpa-kfa:<nama>`), dan **diblokir dari daftar maupun `POST /gfk/sbbk` (`j_=`)** sampai dilengkapi dengan kode KFA resmi lewat edit cepat.
- Pada PR 4, tabel `lplpo_pengajuan` memakai trigger `tolak_hapus()` (`BEFORE DELETE` dan `BEFORE TRUNCATE`), `CHECK (status IN ('DIAJUKAN', 'DISETUJUI'))`, `ON CONFLICT ... WHERE status = 'DIAJUKAN'`, dan `UPDATE ... WHERE status = 'DIAJUKAN'` agar persetujuan GFK tidak tertimpa.

## 3. Status CI Ronde 1 (Sudah Diverifikasi)

- **PR #281 (`fix/apotek-konkurensi-dan-aman-ekspor`):** sudah **MERGED** ke `origin/main` (`3ea3fb0`).
- **PR #280, #282, #283, #284:** **seluruh 6 pemeriksaan utama LULUS** (`build`, `docker`, `kerentanan`, `kode`, `migrasi`, `rahasia`).
- **Job `sqlc` gagal di #280, #282, #283, #284:** sudah diverifikasi dari log run `51349333033` bahwa penyebabnya adalah langkah `actions/checkout@v4` pada workflow `.github/workflows/ci.yml` yang mencoba melakukan `git fetch` branch PR lintas-fork langsung dari `origin` (`gazali-arch/rme-kapuas-app`), bukan bug pada kode atau query `sqlc`. Lokal `sqlc diff` bersih di PR 1, PR 3, dan PR 4.

## 4. Pengujian HTTP Langsung di Staging (Sudah Diuji)

Pengujian dijalankan dari cabang PR 4 (`feat/lplpo-kirim-dan-persetujuan-gfk`) pada `127.0.0.1:18080` (`APP_ENV=staging APP_SATUSEHAT=mati`, kata sandi demo acak tidak dicatat, tanpa `DATABASE_URL`):
- `GET /healthz` → `200`
- Login `gfk1` (`/login/gfk`) dan `apoteker1` (`/login/rme`) → `200`
- `gfk1`: `GET /gfk`, `/gfk/stok`, `/gfk/lplpo`, `/gfk/lplpo/pkm-mantangai`, `/gfk/radar`, `/gfk/sbbk` → seluruhnya `200`, `0` kemunculan kata kunci pasien (`no. rm`, `nik pasien`, `diagnosis`)
- `apoteker1`: `GET /rme/apotek/lplpo` → `200` (status chip tampil)
- `apoteker1`: `GET /gfk/lplpo` → `403`, `POST /gfk/lplpo/pkm-mantangai/setujui` → `403`
- `gfk1`: `POST /gfk/lplpo/pkm-fiktif/setujui` → `404`
- Server dimatikan, port `18080` dipastikan tertutup, dan berkas biner/cookie sementara dihapus.

Catatan batas uji staging: skenario HTTP PR 3 (`template.xlsx`, unggah Excel, edit cepat) diuji melalui `httptest` di `go test -race`, bukan lewat proses server staging terpisah.

## 5. Saran Ringan Non-Pemblokir dari Peninjau Independen (Tindak Lanjut)

- **PR 3:** validasi `nama` saat `kfa == ""` di jalur SQL `Postgres.Terima` untuk skenario multi-instance; tampilan kolom `Jumlah` untuk baris merah pada pratinjau Excel; uji integrasi PostgreSQL khusus `EditCepat` (optimistic lock + `23505` + `lokasi != ''`).
- **PR 4:** selaraskan rentang muat awal `PakaiPenyimpan` (`-400` hari) dengan `validasiBulanPengajuan` (`-2` tahun); pertimbangkan membedakan aksi audit `"UPDATE pengajuan LPLPO"` saat revisi `DIAJUKAN`; validasi `p.Tujuan` terhadap `h.lk.Units` saat prefill read-only `sbbkDaftar`.

## 6. Menunggu Keputusan Zali

1. **Temuan keamanan luar wilayah ronde 1 (`GFK-06`, `GFK-11`, `GFK-12`):** apakah tetap ditangani sesi lain, atau diizinkan dibuka wilayahnya di ronde berikutnya?
2. **Job CI `sqlc` lintas-fork:** perlu perbaikan di `.github/workflows/ci.yml` (di luar wilayah GFK) agar checkout PR lintas-fork memakai ref/SHA PR, atau pemberian izin push langsung ke repo utama.
3. **Akses `gazali-arch/rme-kapuas-referensi`:** masih HTTP 404 untuk akun integrasi; diperlukan bila ingin verifikasi massal kode KFA resmi.

## 7. Hal yang Belum Terverifikasi

- **Uji PostgreSQL nyata** untuk PR 1 (`TestPostgresSBBKByNomorFallback`) dan PR 4 (`TestPostgresPengajuanLPLPO`, termasuk migrasi `00060`, trigger `tolak_hapus()`, dan klausa `ON CONFLICT ... WHERE`) — `DATABASE_URL_UJI` tidak tersedia di VM ini; menunggu CI GitHub Actions setelah PR dibuka.
- **Konflik merge antar-PR ronde 2:** PR 1, PR 3, dan PR 4 masing-masing bercabang bersih dari `origin/main` dan sama-sama menambah metode pada antarmuka `apotek.Penyimpan` (PR 1 + PR 4 juga menyentuh `db/queries/gfk.sql` dan `internal/db/gfk.sql.go`). Saat di-merge berurutan, PR berikutnya mungkin memerlukan rebase ringan dan `sqlc generate` ulang.
- **Cetak PDF SBBK ber-QR:** Typst belum terpasang di VM ini.
- **Daftar kode KFA resmi lengkap:** `gazali-arch/rme-kapuas-referensi` belum dapat diakses (HTTP 404).
