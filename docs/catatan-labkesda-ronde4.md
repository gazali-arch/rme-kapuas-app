# Catatan Pengembangan Labkesda — Ronde 4 (Bagian A & B)

Tanggal: 26 Desember 2026  
Basis cabang PR 1–4: `origin/main` `ac1134b` (sudah memuat PR `#343` kop surat, serta Labkesda Ronde 3 `#344`–`#346`)  
PR `#347` (`docs/catatan-labkesda-ronde3`): diperbaiki (commit `1008649`), lulus **7/7 check CI**, dan sudah **`MERGED`**  
PR terbuka sesi lain saat pengerjaan: `#348` (`feat/p1-resep-racikan` — `apotek`/`rajal`, 0 tabrakan berkas)  
Fork push: `pranklemper-ship-it/rme-kapuas-app`

## 1. Perbaikan PR `#347`

- Penyebab gagal sebelumnya (run `51883694687`): timeout transien Go 10 menit (`FAIL cmd/server 600.170s`) saat 5 workflow CI berjalan serentak; 6/7 check lain sudah `SUCCESS`.
- Tindakan: merge `origin/main` (`ac1134b`), perbarui catatan status CI/merge `#344`–`#346`, commit normal (`1008649`, tanpa force push), push ke `fork`.
- Hasil akhir: **7/7 check CI `SUCCESS`** (`build`, `rahasia`, `sqlc`, `kerentanan`, `migrasi`, `kode`, `docker`) dan **`MERGED`**.

## 2. Kepatuhan Wilayah Berkas

Termasuk izin perluasan wilayah dari Zali untuk Bagian B (`internal/modules/dokumen/*` dan `cmd/server/main.go`):
- `internal/modules/labkesda/*` (`store.go`, `mandiri.go`, `handlers.go`, `mandiri_handlers.go`, `db_io_konkurensi_test.go`, `rujukan_filter_test.go`)
- `templates/pages/lab_rujukan.html`, `templates/pages/labkesda_mandiri.html`, `templates/pages/labkesda_spesimen.html`
- `internal/modules/dokumen/*` (`labkesda.go`, `labkesda_test.go`, `handlers.go`, `skl.go`)
- `cmd/server/main.go`, `cmd/server/labkesda_dokumen.go`, `cmd/server/labkesda_rujukan_test.go`, `cmd/server/labkesda_pdf_test.go`
- `docs/catatan-labkesda-ronde4.md`

Tidak ada migrasi baru, tidak ada perubahan `templates/typst/hasil_lab.typ` (template baku dipakai ulang 100% sesuai AGENTS 5), tidak ada perubahan `publicportal` maupun berkas tes lama `labkesda` (import cycle tes diputus lewat antarmuka `dokumen.SumberLabkesda` + adapter `cmd/server/labkesda_dokumen.go`), dan tidak ada dependensi baru.

## 3. Daftar 4 PR Labkesda Ronde 4

| # | Cabang | Commit | Penanda Risiko | Ringkasan & Berkas Utama | Verifikasi Lokal | Peninjau Independen |
|---|---|---|---|---|---|---|
| 1 | `fix/labkesda-lepas-kunci-saat-db-io` | `5dd599b` | **PERUBAHAN BERISIKO** (konkurensi mutasi) | Melepas `s.mu` saat DB I/O (`simpan.Baru`/`simpan.Ubah`) dan `s.rj.Lk.Catat` pada `Rujuk`, `Mandiri`, dan `ubah` dengan penanda in-flight `proses`/`rujukAktif` (hierarki ketat `validasiMu -> mu`, anti double-bayar & anti double-rujuk) + `db_io_konkurensi_test.go`. | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `gosec`, `go test -race` (`ok 165.940s`) | **SETUJU** |
| 2 | `feat/labkesda-rujukan-puskesmas-dan-batas-q` | `05f673c` | **PERUBAHAN BERISIKO** (tampilan, audit & validasi) | Filter status & `AlasanTolak` di `/rme/lab/rujukan`, helper `isiDaftarRujukan` (jaga hitungan tab saat `h.rujuk` `422`), jejak `VIEW rujukan Labkesda`, validasi `?kode=` milik unit sendiri, batas `q` 80 rune di `/labkesda/mandiri`, plus `rujukan_filter_test.go` & `labkesda_rujukan_test.go`. | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `gosec`, `go test -race` targeted (`labkesda 7.203s`, `cmd/server 6.255s`) | **SETUJU** *(pasca perbaikan tab 422, tes unit, & `gofmt`)* |
| 3 | `feat/labkesda-pdf-hasil-qr-typst` | `af25bfb` | **PERUBAHAN BERISIKO** (PDF resmi, QR publik & audit) | PDF resmi hasil Labkesda ber-QR via Typst (`hasil_lab.typ` by-value anti-clobber kop, `JenisLabkesda = "LKD"`, antarmuka `SumberLabkesda` bebas import cycle, adapter `cmd/server/labkesda_dokumen.go`), audit gagal-tertutup PR `#319` (`Audit: aud` di `dokumen.Handler`), `DENIED` tetap PR `#308`, verifikasi QR 2 lapis *fail-closed* Pasal 33 UU PDP (menahan hasil sensitif & catatan bebas, NIK `"—"`), tombol `Unduh PDF ber-QR` + banner `?pdf=tidak\|gagal`, `labkesda_test.go` & `labkesda_pdf_test.go`. | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `gosec`, `go test -race` (`dokumen 2.171s`, `labkesda 3.631s`, `cmd/server 21.015s`) | **SETUJU** *(pasca refaktor interface, fail-closed `Sensitif: true`, & perbaikan tes)* |
| 4 | `docs/catatan-labkesda-ronde4` | (cabang ini) | Dokumentasi saja | `docs/catatan-labkesda-ronde4.md` | Tidak ada perubahan kode | — |

Tautan compare siap klik (buka PR berurutan; tandai **PR 1–3** dengan **`PERUBAHAN BERISIKO`** di awal badan PR):
1. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/labkesda-lepas-kunci-saat-db-io?expand=1
2. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-rujukan-puskesmas-dan-batas-q?expand=1
3. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-pdf-hasil-qr-typst?expand=1
4. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:docs/catatan-labkesda-ronde4?expand=1

## 4. Verifikasi Gabungan Nol-Konflik & Uji Staging HTTP Nyata

Dijalankan pada cabang sementara `tmp/uji-staging-labkesda-r4` dari `origin/main` (`ac1134b`, sudah dihapus):
- **Merge berurutan PR 1 → PR 2 → PR 3:** **0 konflik** (`ZERO_CONFLICTS_OK`; `handlers.go` auto-merge bersih).
- **Pemeriksaan kode gabungan:**
  - `go vet ./internal/modules/dokumen/... ./internal/modules/labkesda/... ./cmd/server/...` → lulus
  - `golangci-lint run ./internal/modules/dokumen/... ./internal/modules/labkesda/... ./cmd/server/...` → `0 issues`
  - `gosec -quiet ./internal/modules/dokumen/... ./internal/modules/labkesda/... ./cmd/server/` → lulus
  - `go test -race -count=1 ./internal/modules/dokumen/... ./internal/modules/labkesda/...` → `ok` (`dokumen 2.266s`, `labkesda 145.664s`)
  - `go test -race -count=1 -run 'TestLabkesda|TestEksporDanBacaPerOrangGagalTertutup' ./cmd/server/...` → `ok` (`23.618s`)
  - `go build -o /tmp/rme-labkesda-r4-staging ./cmd/server` → `COMBINED_BUILD_OK`
- **Uji staging HTTP nyata (`127.0.0.1:18080`, `APP_ENV=staging APP_SATUSEHAT=mati`, tanpa `DATABASE_URL`, sandi/PIN/kunci uji hanya di memori):**
  - `rujukan_filter_alasan_dan_batas_q=OK`
  - `pdf_qr_fallback_csp=OK` (`303 ?pdf=tidak` di VM tanpa Typst, banner bersih CSP)
  - `qr_publik_pasal33=OK` (lapis 1 bebas hasil; lapis 2 menampilkan `118,5` / `95 mg/dL`, menahan `Reaktif` / `Anti-HIV` / `HBsAg` / catatan bebas)
  - `pr308_admin_jejak_leaks=0`
  - `rbac_matrix_7_akun_dan_pdf=OK` (6 akun non-Labkesda `403` pada `/labkesda` & `/labkesda/spesimen/{kode}/pdf`; `labkesda1` `/rme/lab` `303 /labkesda`)
  - Server dimatikan bersih (`port_18080_after=CLOSED`), biner sementara dihapus (`bin_removed=YES`).

## 5. Pemisahan Jujur: Sudah Diuji vs Belum Terverifikasi

- **Sudah diuji di VM ini:**
  - `gofmt`, `go vet`, `golangci-lint` v2.16.0 (`0 issues`), `gosec`, `go test -race` di PR 1–3 dan gabungan nol-konflik.
  - Uji `labkesdaPDF` end-to-end dengan skrip `fake-typst` (anti-clobber kop, `403`, `404`, audit gagal-tertutup `500` → `200`, `DENIED` tanpa kode mentah).
  - Uji HTTP staging nyata lintas 7 akun di `127.0.0.1:18080` (`CLOSED`, biner dihapus).
  - Tinjauan independen sub-agen `research`: **PR 1–3 seluruhnya `SETUJU`**.
- **Belum terverifikasi:**
  - Kompilasi PDF fisik dengan biner `typst` nyata untuk spesimen Labkesda (biner `typst` tidak terpasang di VM; di CI GitHub Actions langkah `Pasang Typst` tersedia dan akan memverifikasi jalur nyata `200 application/pdf` di `cmd/server/labkesda_pdf_test.go`).
  - CI GitHub Actions untuk Ronde 4 PR 1–4 (belum dibuka/di-merge).
  - Verifikasi QR publik untuk spesimen berusia >90 hari (saat ini `DaftarSelesai` membaca cache memori 90 hari, selaras pola `lab` dan `sbbk`).
  - `gazali-arch/rme-kapuas-referensi`: akun `pranklemper-ship-it` masih belum dapat mengakses repositori privat tersebut.

## 6. Temuan Pra-Ada & Menunggu Keputusan Zali

1. **Temuan data pra-ada (`data/tarif/tarif-labkesda.csv`):** `LK-26` (`TBC/BTA`) belum ditandai `sensitif=ya`. Mohon konfirmasi kebijakan Zali/Dinkes apakah TBC/BTA pasien mandiri juga perlu ditandai sensitif agar ditahan dari verifikasi QR publik lapis kedua.
2. **Daftar Keputusan `#8`:** nilai rujukan alat Labkesda per pemeriksaan dari PJ Laboratorium.
3. **Daftar Keputusan `#11`:** alur setor retribusi pasien mandiri ke kas daerah & snapshot tarif kuitansi.
4. **Daftar Keputusan `#12`:** pencatatan konsultasi dokter umum di Labkesda.
5. **Akses baca `gazali-arch/rme-kapuas-referensi`** untuk akun `pranklemper-ship-it`.
6. **Penguatan opsional pasca-merge:** memakai `defer` untuk pembersihan `s.proses`/`s.rujukAktif` bila `simpan.Baru`/`simpan.Ubah` *panic* lalu tertangkap `recover()`, serta uji retry `errBaru != nil` di `db_io_konkurensi_test.go`.
