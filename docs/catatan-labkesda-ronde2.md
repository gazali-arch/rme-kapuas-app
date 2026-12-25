# Catatan Pengembangan Labkesda — Ronde 2

Tanggal: 25 Desember 2026  
Basis cabang PR 1–6: `origin/main` `a488728` (sudah memuat Labkesda Ronde 1 PR `#328`, `#329`, `#330`)  
PR terbuka sesi lain saat pengerjaan: `#331` (`feat/jiwa-berat-f23`) dan `#332` (`feat/p1-cetak-dokumen` — menyentuh `cmd/server/main.go`)  
Fork push: `pranklemper-ship-it/rme-kapuas-app`

## 1. Kepatuhan Wilayah Berkas

Seluruh perubahan hanya berada di wilayah izin Labkesda Ronde 2:
- `internal/modules/labkesda/*`
- `templates/layouts/labkesda.html`
- `templates/pages/labkesda_*.html`
- `db/queries/labkesda.sql` dan `internal/db/labkesda.sql.go` (hanya lewat `sqlc generate` v1.31.1; `internal/db/models.go` tidak tersentuh)
- `cmd/server/labkesda_e2e_test.go`
- `docs/catatan-labkesda-ronde2.md`

**Sengaja ditunda (agar tidak bentrok PR terbuka `#332`):** `cmd/server/main.go` tidak disentuh pada ronde ini. Pemasangan 1 baris `lkd.Audit = aud` akan dikirim pada PR susulan kecil setelah PR `#332` *merged*. Tidak ada migrasi baru, tidak ada dependensi baru, dan tidak ada perubahan pada `internal/modules/dokumen/*`, `internal/modules/lab/*`, `internal/modules/loket/*`, `internal/modules/laporan/*`, maupun `docs/daftar-keputusan.md`.

Cabang `-v2` (PR 1, 2, 3) **menggantikan** cabang lama Ronde 1 PR 3, 4, dan 5 (`feat/labkesda-beranda-filter-dan-fallback-db`, `feat/labkesda-cetak-operasional`, `feat/labkesda-rekap-harian-dan-xlsx`) agar seluruh 5 PR dapat digabung berurutan dengan **0 konflik**.

## 2. Daftar 6 PR Labkesda Ronde 2

| # | Cabang | Commit | Penanda Risiko | Ringkasan & Berkas Utama | Verifikasi Lokal | Peninjau Independen |
|---|---|---|---|---|---|---|
| 1 | `feat/labkesda-beranda-filter-dan-db-v2` | `c1c5a5d` | **PERUBAHAN BERISIKO** (kueri DB & tampilan) | Tab `Ditolak`, filter `asal`/`q` (batas 80 rune), `Reset filter`, fallback DB `SpesimenByKode` (tanpa mencemari cache memori 90 hari/`TotalSpesimen`, log tanpa kode mentah), dan `SpesimenPeriode`/`DaftarPeriode` (`db/queries/labkesda.sql`, `internal/db/labkesda.sql.go`, `store.go`, `handlers.go`, `labkesda_beranda.html`, `postgres_test.go`, `beranda_filter_test.go`) | `gofmt`, `sqlc diff`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 27.817s`) | **SETUJU** |
| 2 | `feat/labkesda-cetak-operasional-v2` | `0d18858` | **PERUBAHAN BERISIKO** (rute & tampilan cetak) | Cetak operasional `@media print` (`cetak`, `label`, `kuitansi`) bebas inline script/style/handler (`data-print`), peringatan Pasal 33 UU PDP, peringatan `SPESIMEN DITOLAK` di kuitansi (Daftar Keputusan `#11`), kode tes singkat dipertahankan di label, hook audit gagal-tertutup `audit.CatatKeras` dengan `context.WithoutCancel` (`cetak.go`, `cetak_test.go`, `handlers.go`, `labkesda_spesimen.html`, `labkesda_cetak_*.html`) | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 28.845s`) | **SETUJU** *(kesiapan paket `labkesda`; sambungan `main.go` menunggu `#332`)* |
| 3 | `feat/labkesda-rekap-harian-dan-xlsx-v2` | `8f73b2a` | **PERUBAHAN BERISIKO** (rute, ekspor `.xlsx` & tampilan) | Rekap operasional & retribusi bulanan, kueri periode DB via interface `pembacaPeriodeStore` (melampaui 90 hari saat digabung dengan PR 1), ekspor `.xlsx` aman rumus (`amanSel` spasi Unicode + `\t\r\n`), catatan adaptif `.DariDB` di UI & sel `A14`, hook audit gagal-tertutup `audit.CatatKeras` dengan `context.WithoutCancel` sebelum header/byte (`rekap.go`, `rekap_test.go`, `handlers.go`, `layouts/labkesda.html`, `labkesda_rekap.html`) | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 28.650s`) | **SETUJU** *(kesiapan paket `labkesda`; sambungan `main.go` menunggu `#332`)* |
| 4 | `fix/labkesda-kunci-validasi-dan-isi-hasil` | `4ac55a8` | **PERUBAHAN BERISIKO** (konkurensi mutasi) | Penguncian `validasiMu` pada `IsiHasil`, `IsiHasilMandiri`, dan `AturRujukan` (hierarki ketat `validasiMu -> mu`, anti-deadlock) + uji balapan deterministik (`store.go`, `ceklis.go`, `validasi_balapan_test.go`) | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 114.627s`) | **SETUJU** |
| 5 | `test/labkesda-e2e-puskesmas-dan-mandiri` | `b4f23c8` | — (tes saja) | Tes E2E mandiri di atas `a488728`: rujukan desimal `118.5` → `118,5` & `AHIV` Pasal 33, `ErrCeklis` `422` dengan PIN benar (tanpa memantulkan PIN), pasien mandiri retensi `422` & simpan atomik, audit PR `#308` lintas fasilitas lewat `bungkusAudit` + 6 *positive anchors*, dan matriks RBAC (`cmd/server/labkesda_e2e_test.go`) | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race -run TestLabkesda ./cmd/server/...` (`ok 12.446s`) | **SETUJU** |
| 6 | `docs/catatan-labkesda-ronde2` | (cabang ini) | Dokumentasi saja | `docs/catatan-labkesda-ronde2.md` | Tidak ada perubahan kode | — |

Tautan compare siap klik (buka PR berurutan; tandai **PR 1–4** dengan `PERUBAHAN BERISIKO` di awal badan PR):
1. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-beranda-filter-dan-db-v2?expand=1
2. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-cetak-operasional-v2?expand=1
3. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-rekap-harian-dan-xlsx-v2?expand=1
4. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/labkesda-kunci-validasi-dan-isi-hasil?expand=1
5. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:test/labkesda-e2e-puskesmas-dan-mandiri?expand=1
6. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:docs/catatan-labkesda-ronde2?expand=1

## 3. Verifikasi Gabungan Nol-Konflik & Uji Staging HTTP Nyata

Dijalankan pada cabang sementara `tmp/uji-staging-labkesda-r2` dari `origin/main` (`a488728`, sudah dihapus):
- **Merge berurutan PR 1 → PR 2 → PR 3 → PR 4 → PR 5:** **0 konflik** (`ZERO_CONFLICTS_OK`).
  - `struct page` hanya diubah PR 1 (`cetakPage` dan `rekapPage` tertanam terpisah).
  - `Handler.Audit` dan komentarnya identik di PR 2 & PR 3 sehingga auto-merge bersih.
  - `Routes()` menyisipkan di posisi berbeda (setelah `/bayar` vs setelah `/mandiri/daftar`).
- **Pemeriksaan kode gabungan:**
  - `go vet ./internal/modules/labkesda/... ./cmd/server/...` → lulus
  - `golangci-lint run ./internal/modules/labkesda/...` → `0 issues`
  - `go test -race -count=1 ./internal/modules/labkesda/...` → `ok` (`144.623s`)
  - `go test -race -count=1 -run 'TestLabkesda|TestGagalTertutup|TestKlasifikasi|TestRute' ./cmd/server/...` → `ok` (`10.882s`)
- **Uji staging HTTP nyata (`127.0.0.1:18080`, `APP_ENV=staging APP_SATUSEHAT=mati`, tanpa `DATABASE_URL`):**
  - `rujukan=V-0005/LAB-2026-0001` · `filter_beranda=OK` (bebas identitas pasien lengkap)
  - `err_ceklis_422_dan_retensi=OK` (PIN benar memicu `"Centang semua butir"`, retensi ceklis, tanpa memantulkan PIN)
  - `cetak_hasil_label_csp=OK` (Pasal 33 UU PDP, bebas inline `<script>`/`<style>`/`style=`/`on*=`)
  - `desimal_118_5_ke_118_koma_5=OK` (input `"118.5"` tampil baku Indonesia `"118,5"` di `/rme/lab/V-0005`)
  - `mandiri_dan_pasal33_csp=OK` (retensi `422`, bayar, kuitansi bersih CSP, `422` atomik, cetak hasil Pasal 33)
  - `kuitansi_ditolak=OK` (bayar → tolak → kuitansi `200` memuat `"SPESIMEN DITOLAK"`, bersih CSP)
  - `rekap_xlsx_bebas_pii=OK` (`PK\x03\x04`, 0 kebocoran identitas pasien, CSP bersih)
  - `pr308_admin_jejak_leaks=0` (cek lintas fasilitas penuh juga terkunci oleh `bungkusAudit` pada PR 5)
  - `rbac_matrix=OK` (`lab1`, `dokter1`, `loket1`, `gfk1`, `dinkes1`, `admin1` → `403`; `labkesda1` `/rme/lab` → `303 /labkesda`)
  - Server dimatikan bersih (`port_18080_after=CLOSED`), biner & berkas sementara dihapus.

## 4. Perbaikan dari Tinjauan Independen (Putaran Revisi)

- **PR 1 (`1e9b24d` → `c1c5a5d`):** menghapus cache permanen hasil fallback `Ambil` ke `s.data`, menghapus `kode` mentah dari `log.Printf`, dan membatasi panjang `q` 80 rune di server.
- **PR 2 (`cb126c9` → `0d18858`):** memakai `context.WithoutCancel(ctx)` saat memanggil `audit.CatatKeras`.
- **PR 3 (`fec05b8` → `8f73b2a`):** memakai `context.WithoutCancel(r.Context())` saat memanggil `audit.CatatKeras`, memperkuat `amanSel` untuk spasi Unicode (kecuali `\t`/`\r`/`\n`), dan memakai `.In(loket.WIB)` pada `rekap_test.go`.
- **PR 5 (`283b748` → `b4f23c8`):** mengganti cek PR `#308` yang semula *vacuous pass* (`/rme/admin/jejak` hanya memfilter `pkm-mantangai`) dengan hook `bungkusAudit` lintas 3 cakupan fasilitas (`labkesda-kapuas`, `""`, `pkm-mantangai`) + 6 *positive anchors*, memperbaiki skenario `ErrCeklis` memakai `auth.DemoPIN`, serta memperketat asersi desimal/sensitif/atomik.

## 5. Pemisahan Jujur: Sudah Diuji vs Belum Terverifikasi

- **Sudah diuji di VM ini:**
  - `gofmt`, `sqlc diff`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` di tiap PR 1–5 dan gabungan nol-konflik di atas `a488728`.
  - Uji HTTP staging nyata lintas 7 akun + `port_18080_after=CLOSED`.
  - Tinjauan ulang independen sub-agen `research`: **PR 1–5 seluruhnya `SETUJU`**.
- **Belum terverifikasi / belum aktif penuh:**
  - **Audit gagal-tertutup di runtime server (`cmd/server/main.go`):** hook `Handler.Audit` di PR 2 & PR 3 sudah diuji unit (`500` tanpa header/byte saat gagal), **namun belum aktif di server nyata** sampai baris `lkd.Audit = aud` dipasang di `cmd/server/main.go` (menunggu PR `#332` *merged*).
  - `TestPostgresSpesimen` (termasuk `AmbilByKode` & `MuatPeriode`) terhadap PostgreSQL nyata — dijalankan otomatis oleh CI GitHub Actions.
  - CI GitHub Actions untuk PR 1–6 (PR lintas-fork belum dibuka).
  - Cetak PDF resmi ber-QR via Typst & verifikasi QR publik (`typst` tidak terpasang di VM).
  - Tampilan cetak fisik `@media print` di browser nyata.

## 6. Tindak Lanjut Non-Blocker

1. **Setelah PR `#332` *merged*:** kirim PR 1-baris untuk memasang `lkd.Audit = aud` di `cmd/server/main.go` dan menambahkan rute cetak/ekspor `.xlsx` Labkesda ke `cmd/server/gagal_tertutup_test.go`.
2. **PR 1 (`store.go`):** `AmbilByKode` masih membungkus `fmt.Errorf("ambil spesimen %s: %w", kode, err)`; bila kelak ingin log DB sepenuhnya bebas input pengguna, hapus `%s` kode dari pesan error `AmbilByKode`.
3. **PR 4 (`validasi_balapan_test.go`):** opsional perketat `errIsi == ErrStatus` dan barrier awal di tes mandiri; untuk skala multi-proses PostgreSQL kelak, `validasiMu` bersifat lokal per proses (sementara `TerimaHasilRujukan` sendiri sudah idempoten per `kode`).
4. **Lintas modul (ditahan sesuai arahan Zali):** perbaikan `tgl` `.In(WIB)` di `internal/modules/loket/handlers.go:79-80` diserahkan ke sesi agen rajal/loket.
5. **Keputusan terbuka lama:** snapshot tarif kuitansi & alur setor kas daerah (Daftar Keputusan `#11`), akses baca `pranklemper-ship-it` ke `gazali-arch/rme-kapuas-referensi`, serta 2 PR awal GFK Ronde 5 (`fix/gfk-lplpo-sbbk-rekap-polish`, `test/gfk-apotek-jejak-tanpa-isi`) bila masih ingin digabung ke `main`.
