# Catatan Pengembangan Labkesda — Ronde 3

Tanggal: 26 Desember 2026  
Basis cabang PR 1–4: `origin/main` `f1fba31` (sudah memuat Labkesda Ronde 1 PR `#328`–`#330` dan Ronde 2 PR `#337`–`#342`, serta `#331`, `#332`, `#334`, `#335`, `#336`)  
PR terbuka sesi lain saat mulai & pengerjaan: `0` (`[]`)  
Fork push: `pranklemper-ship-it/rme-kapuas-app`

## 1. Kepatuhan Wilayah Berkas

Seluruh perubahan hanya berada di wilayah izin Labkesda Ronde 3:
- `cmd/server/main.go` *(izin minimal khusus Ronde 3: tepat 1 baris `lkd.Audit = aud`)*
- `cmd/server/gagal_tertutup_test.go` *(izin minimal khusus Ronde 3: menambah `TestLabkesdaGagalTertutup`)*
- `internal/modules/labkesda/store.go`
- `internal/modules/labkesda/validasi_balapan_test.go`
- `cmd/server/labkesda_e2e_test.go`
- `docs/catatan-labkesda-ronde3.md`

Tidak ada migrasi baru (`db/migrations/` tetap sampai `00062_surat_sakit.sql`), tidak ada perubahan SQL/`internal/db/`, tidak ada dependensi baru (`go.mod`/`go.sum` tidak tersentuh), dan tidak ada perubahan pada `internal/modules/dokumen/*`, `internal/modules/lab/*`, `internal/modules/rajal/*`, `internal/modules/loket/*`, `internal/modules/apotek/*`, `internal/modules/gfk/*`, `internal/modules/dinkes/*`, `internal/modules/laporan/*`, `templates/typst/*`, `static/css/app.css`, maupun `docs/daftar-keputusan.md`.

## 2. Daftar 4 PR Labkesda Ronde 3

| # | Cabang | Commit | Penanda Risiko | Ringkasan & Berkas Utama | Verifikasi Lokal | Peninjau Independen |
|---|---|---|---|---|---|---|
| 1 | `feat/labkesda-audit-gagal-tertutup-runtime` | `3999656` | **PERUBAHAN BERISIKO** (audit runtime) | Memasang 1 baris `lkd.Audit = aud` di `cmd/server/main.go` untuk mengaktifkan audit gagal-tertutup PR `#319` pada cetak operasional (`/cetak`, `/label`, `/kuitansi`) & ekspor `.xlsx` (`/rekap/ekspor.xlsx`). Menambah `TestLabkesdaGagalTertutup` di `cmd/server/gagal_tertutup_test.go` (500 + `audit.PesanGagalKeras` tanpa header/data/kode/biner xlsx saat gagal; 200 + tepat 1 entri audit per rute saat pulih). | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `gosec`, `go test -race` (`11.653s`) | **SETUJU** *(perbaikan `QF1008` `sakelar.Terbaru` sudah diamend)* |
| 2 | `fix/labkesda-sanitasi-galat-dan-uji-balapan` | `e641419` | **PERUBAHAN BERISIKO** (galat DB & konkurensi) | Menghapus `%s` (`kode` mentah dari input pengguna) dari pesan galat `Postgres.AmbilByKode` (`internal/modules/labkesda/store.go`). Memperketat `validasi_balapan_test.go`: `errIsi == ErrStatus` + `terkirim["GDS"] == "110"` pada rujukan, serta barrier awal `mulai` + cek `errVal == nil` + konsistensi `sp.Hasil`/`sp.Rujukan` untuk semua permutasi di tes mandiri. | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `gosec`, `go test -race` (`150.009s`) | **SETUJU** |
| 3 | `test/labkesda-e2e-filter-cetak-rekap` | `d017669` | — (tes saja) | Memperluas `cmd/server/labkesda_e2e_test.go`: bayar sebelum tolak untuk uji kuitansi `SPESIMEN DITOLAK` & label `422`, filter beranda (`status=DITOLAK`, `asal=mandiri`/`rujukan`, `q` kode & `q` unik + empty state), helper `assertBersihCSP` (script lokal kosong `/static/`, tolak `<style>`/`style=`/`on*=`/`javascript:`), Pasal 33 pada cetak rujukan & mandiri, rekap HTML & ekspor `.xlsx` (`len(rows) >= 2` di 3 sheet, 0 PII/teks bebas), 6 *positive anchors* audit baru, serta `unikCariQ` bebas bocor PR `#308`. | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`11.822s`) | **SETUJU** *(pasca revisi regex CSP & positive anchors)* |
| 4 | `docs/catatan-labkesda-ronde3` | (cabang ini) | Dokumentasi saja | `docs/catatan-labkesda-ronde3.md` | Tidak ada perubahan kode | — |

Tautan compare siap klik (buka PR berurutan; tandai **PR 1–2** dengan **`PERUBAHAN BERISIKO`** di awal badan PR, dan sebutkan izin minimal `cmd/server/main.go` & `cmd/server/gagal_tertutup_test.go` di PR 1):
1. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-audit-gagal-tertutup-runtime?expand=1
2. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/labkesda-sanitasi-galat-dan-uji-balapan?expand=1
3. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:test/labkesda-e2e-filter-cetak-rekap?expand=1
4. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:docs/catatan-labkesda-ronde3?expand=1

## 3. Verifikasi Gabungan Nol-Konflik & Uji Staging HTTP Nyata

Dijalankan pada cabang sementara `tmp/uji-staging-labkesda-r3` dari `origin/main` (`f1fba31`, sudah dihapus):
- **Merge berurutan PR 1 → PR 2 → PR 3:** **0 konflik** (`ZERO_CONFLICTS_OK`).
- **Pemeriksaan kode gabungan:**
  - `go vet ./internal/modules/labkesda/... ./cmd/server/...` → lulus
  - `golangci-lint run ./internal/modules/labkesda/... ./cmd/server/...` → `0 issues`
  - `gosec -quiet ./internal/modules/labkesda/... ./cmd/server/` → lulus
  - `go test -race -count=1 ./internal/modules/labkesda/...` → `ok` (`143.391s`)
  - `go test -race -count=1 -run 'TestLabkesda|TestEksporDanBacaPerOrangGagalTertutup|TestKlaimJKNGagalTertutup' ./cmd/server/...` → `ok` (`21.084s`)
  - `go build -o /tmp/rme-labkesda-r3-staging ./cmd/server` → `COMBINED_BUILD_OK`
- **Uji staging HTTP nyata (`127.0.0.1:18080`, `APP_ENV=staging APP_SATUSEHAT=mati`, tanpa `DATABASE_URL`, sandi acak & PIN hanya di memori):**
  - `rujukan=V-0005/LAB-2026-0001` · `desimal_118_5_ke_118_koma_5=OK` (input `"118.5"` tampil baku `"118,5"`, `AHIV` `Reaktif`, peringatan Pasal 33, validasi ceklis `422` tanpa memantulkan PIN)
  - `filter_beranda=OK` (`status=DITOLAK`, `asal=mandiri`, `asal=rujukan`, `q` kode, `q` unik + `"Reset filter"` + `"Belum ada spesimen pada saring ini."`)
  - `cetak_operasional_csp_pasal33_kuitansi_ditolak=OK` (`/cetak` rujukan & mandiri Pasal 33, `/label`, `/kuitansi` lunas & `SPESIMEN DITOLAK`, `/label` ditolak `422`, seluruh halaman bersih CSP)
  - `rekap_xlsx_bebas_pii=OK` (`PK\x03\x04`, 0 kebocoran PII/teks bebas pada HTML & XML `.xlsx`, CSP bersih)
  - `pr308_admin_jejak_leaks=0` (termasuk `unikCariQ` di `/rme/admin/jejak`)
  - `rbac_matrix_7_akun=OK` (`lab1`, `dokter1`, `loket1`, `gfk1`, `dinkes1`, `admin1` → `403`; `labkesda1` `/rme/lab` → `303 /labkesda`)
  - Server dimatikan bersih (`port_18080_after=CLOSED`), biner sementara dihapus (`bin_removed=YES`).

## 4. Ringkasan Audit Keamanan & Data

- **PR `#319` (Audit gagal-tertutup):** Aktif di runtime (`lkd.Audit = aud`). Saat pencatat audit gagal, `/cetak`, `/label`, `/kuitansi`, dan `/rekap/ekspor.xlsx` mengembalikan `500` + `audit.PesanGagalKeras` tanpa header unduhan, tanpa kode spesimen, dan tanpa byte XLSX.
- **PR `#308` (Audit tanpa isi):** Pencarian `q`, kondisi, catatan, rujukan, pengirim, alasan tolak, nilai hasil klinis (`118.5`, `118,5`, `Reaktif`, `99 mg/dL`), dan identitas pasien tidak bocor ke `audit_logs` maupun `/rme/admin/jejak`. Kode mentah input pengguna dihapus dari galat `Postgres.AmbilByKode`.
- **CSP:** Seluruh halaman cetak operasional dan rekap bulanan lolos pemeriksaan `assertBersihCSP` (hanya `<script src="/static/...">` kosong, tanpa `<style>`, `style=`, `on*=`, atau `javascript:`).
- **Pasal 33 UU PDP:** Peringatan konseling langsung tampil pada detail & lembar cetak hasil sensitif (`AHIV` rujukan dan `LK-21` HBsAg mandiri). Daftar beranda hanya menampilkan nama tersamar, JK, umur.

## 5. Pemisahan Jujur: Sudah Diuji vs Belum Terverifikasi

- **Sudah diuji di VM ini:**
  - `gofmt`, `go vet`, `golangci-lint` v2.16.0 (`0 issues`), `gosec`, `go test -race` di PR 1–3 serta gabungan nol-konflik di atas `f1fba31`.
  - Uji HTTP staging nyata lintas 7 akun di `127.0.0.1:18080`, server dimatikan (`CLOSED`), biner sementara dihapus (`YES`).
  - Tinjauan independen sub-agen `research`: **PR 1–3 seluruhnya `SETUJU`**.
- **Status CI GitHub Actions (pembaruan pasca-merge):**
  - PR `#344` (`da6d51b`), `#345` (`1934d26`), dan `#346` (`ac1134b`) telah lulus **7/7 check CI** (termasuk `migrasi` PostgreSQL & `build`) dan sudah *merged* ke `main`.
  - PR `#347` sempat mengalami timeout transien 10 menit (`FAIL cmd/server 600.170s`, run `51883694687`) saat 5 workflow berjalan serentak (6/7 check lain lulus). Cabang disinkronkan ke `origin/main` (`ac1134b`) untuk memicu ulang CI bersih.
- **Belum terverifikasi:**
  - Tampilan cetak fisik `@media print` di browser nyata.
  - Dokumen `gazali-arch/rme-kapuas-referensi`: akun `pranklemper-ship-it` masih belum dapat mengakses repositori privat tersebut.
  - Cetak PDF hasil Labkesda ber-QR via Typst (dikerjakan di Ronde 4 setelah izin perluasan wilayah dari Zali).

## 6. Menunggu Keputusan Zali

1. **Daftar Keputusan `#8`:** nilai rujukan alat Labkesda per pemeriksaan dari PJ Laboratorium.
2. **Daftar Keputusan `#11`:** alur setor retribusi tunai pasien mandiri ke kas daerah & snapshot tarif kuitansi.
3. **Daftar Keputusan `#12`:** apakah konsultasi dokter umum di Labkesda dicatat di aplikasi atau tetap di luar aplikasi.
4. **Opsi perluasan wilayah (bila diinginkan di Ronde 4):** izin menyentuh `internal/modules/dokumen/*` dan `templates/typst/hasil_lab.typ` untuk cetak PDF hasil Labkesda ber-QR via Typst (dengan hasil sensitif Pasal 33 UU PDP ditahan dari verifikasi QR publik lapis kedua).
5. **Akses baca `gazali-arch/rme-kapuas-referensi`** untuk akun `pranklemper-ship-it`.
6. **Status 2 PR lama GFK Ronde 5 di fork** (`fix/gfk-lplpo-sbbk-rekap-polish`, `test/gfk-apotek-jejak-tanpa-isi`) bila masih ingin diangkat ke `main`.
