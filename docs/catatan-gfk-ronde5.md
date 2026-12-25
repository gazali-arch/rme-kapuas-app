# Catatan Ronde 5 GFK — Opsi A + B1 (Perapian GFK, Pengunci Audit, LPLPO Apotek, & E2E)

Tanggal: 25 Desember 2026
Cabang dasar: `origin/main` (`dbc7100`, setelah PR `#315` di-merge)

## 1. Batasan Ronde 5 yang Dipatuhi

Sesuai persetujuan Zali (Opsi A + B1):
- Perubahan di luar wilayah GFK hanya dilakukan secara minimal pada `internal/modules/apotek/*` dan `templates/pages/apotek_lplpo.html` sesuai Opsi B1.
- **0 migrasi baru** (slot migrasi **`00062`–`00069` tetap bersih**), **0 perubahan SQL/`sqlc`**.
- **0 perubahan** pada `cmd/server/main.go`, `internal/platform/auth/izin.go`, `templates/layouts/logistics.html`, `static/css/app.css`, `docs/daftar-keputusan.md`, maupun modul terlarang (`dokumen/*`, `rajal/*`, `loket/*`, `ranap/*`, `dinkes/*`, `laporan/*`, `pws/*`, `kualitas/*`, `templates/pages/rajal_*`, `login*`).
- Format target persediaan `internal/modules/apotek/stok.go` (`<KFA> <batch> ±n`) sengaja **tidak diubah** sesuai kebijakan PR `#308`.
- Tidak ada tabrakan berkas dengan PR terbuka sesi lain (`#316`–`#321`).
- Tidak ada PR yang di-merge, tidak ada push ke `main`, tidak ada force push, tidak ada penambahan dependensi baru, dan tidak ada kata sandi/PIN/token di kode/tes/log/laporan.

## 2. Daftar Cabang & PR Ronde 5

| No | Cabang | Commit | Risiko | Berkas yang Disentuh | Verifikasi Lokal | Peninjau Independen |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `fix/gfk-lplpo-sbbk-rekap-polish` | `f863bd7` | Rendah (tampilan UI, filter & JS) | `templates/pages/gfk_sbbk.html`, `templates/pages/gfk_lplpo.html`, `static/js/gfk-edit.js`, `internal/modules/gfk/lplpo_pilot_test.go`, `internal/modules/gfk/sbbk_pilot_test.go` | `gofmt`, `node --check`, `go vet`, `golangci-lint` (`0`), `go test -race -count=1 ./internal/modules/gfk/...` PASS | **SETUJU** (3 catatan RENDAH) |
| 2 | `test/gfk-apotek-jejak-tanpa-isi` | `8842e81` | Tes saja (0 ubah kode produksi) | `internal/modules/gfk/jejak_tanpa_isi_test.go`, `internal/modules/apotek/jejak_tanpa_isi_test.go` | `gofmt`, `go vet`, `golangci-lint` (`0`), `TestJejakTanpaIsi` `-race` PASS | **SETUJU** (4 catatan RENDAH) |
| 3 | `feat/apotek-lplpo-retensi-dan-sbbk-masuk` | `8fc19d8` | **PERUBAHAN BERISIKO** (minimal di `apotek`: tampilan baru & retensi form `422`) | `internal/modules/apotek/handlers.go`, `templates/pages/apotek_lplpo.html`, `internal/modules/apotek/lplpo_sbbk_masuk_test.go`, `internal/modules/apotek/lplpo_xlsx_test.go` | `gofmt`, `go vet`, `golangci-lint` (`0`), full `go test -race -count=1 ./internal/modules/apotek/...` PASS (`21.13s`) | **SETUJU** (1 temuan SEDANG pra-ada di luar diff, 5 RENDAH) |
| 4 | `fix/apotek-terima-lokasi-dan-batas` | `dc12b42` | **PERUBAHAN BERISIKO** (minimal di `apotek`: penyimpanan lokasi PG & batas akumulasi) | `internal/modules/apotek/postgres.go`, `internal/modules/apotek/stok.go`, `internal/modules/apotek/terima_batas_lokasi_test.go` | `gofmt`, `go vet`, `golangci-lint` (`0`), full `go test -race -count=1 ./internal/modules/apotek/...` PASS (`18.66s`) | **SETUJU** (3 catatan RENDAH) |
| 5 | `test/gfk-pilot-e2e-perkuat` | `7ba2fa1` | Tes saja (0 ubah kode produksi) | `cmd/server/gfk_pilot_e2e_test.go` | `gofmt`, `go vet`, `golangci-lint` (`0`), `TestGFKUjiCobaSatuPuskesmasE2E` `-race` PASS (`4.56s`) | **SETUJU** (temuan SEDANG pencocokan kolom `.xlsx` & 2 RENDAH telah diperbaiki pada `7ba2fa1`) |
| 6 | `docs/catatan-gfk-ronde5` | (cabang ini) | Dokumentasi saja | `docs/catatan-gfk-ronde5.md` | Tidak ada perubahan kode | — |

Tautan compare siap klik untuk membuka PR di GitHub (`gh pr create` lintas-fork ditolak `Resource not accessible by integration`):
1. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/gfk-lplpo-sbbk-rekap-polish?expand=1
2. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:test/gfk-apotek-jejak-tanpa-isi?expand=1
3. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/apotek-lplpo-retensi-dan-sbbk-masuk?expand=1
4. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/apotek-terima-lokasi-dan-batas?expand=1
5. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:test/gfk-pilot-e2e-perkuat?expand=1
6. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:docs/catatan-gfk-ronde5?expand=1

### Catatan Penggabungan Antar-PR
- Kelima cabang PR 1–5 berhasil di-merge berurutan pada cabang uji sementara lokal `tmp/uji-staging-ronde5` dengan **0 konflik**.
- Catatan khusus Butir `#35` (`aman()` pada ekspor CSV/XLSX `apotek`): sudah diselaraskan sejak commit `78a49a5` (spasi ASCII di depan + `=+-@\t\r\n`). Pada PR 3 tidak dilakukan penulisan ulang; ditambahkan tes integrasi HTTP CSV/XLSX (`TestHTTPLPLPOEksporCSVDanXLSXAmanRumus`) serta uji langsung `" =1+1"`, `"\n=CMD"`, `"\r+SUM(A1)"` pada `lplpo_xlsx_test.go`.

### Ringkasan Catatan Peninjau Independen (Tindak Lanjut Opsional)
- **Temuan pra-ada [SEDANG] di luar diff PR 3 (`internal/modules/apotek/lplpo.go`):** `Store.LPLPO` dan `HitungLPLPO` mengelompokkan baris hanya berdasarkan `KFA`. Bila ada dua obat berbeda dengan `KFA == ""` di satu Puskesmas yang sama, keduanya akan tergabung menjadi satu baris dan namanya saling menimpa. Layak ditindaklanjuti pada PR terpisah.
- **Catatan [RENDAH] non-blocking:**
  - PR 1: `gfk-edit.js` membuang `#fragment` jika kelak ada tautan ber-hash; kasus pencarian `q` menghasilkan `0 dari Y` belum ditambahkan ke tes.
  - PR 2: suntikkan string `"B20"` ke input dummy untuk menguji penyaringan ICD-10; tambahkan `"CREATE penerimaan obat"`, `"UPDATE stok obat KOREKSI"`, `EditCepat`, dan simpan impor Excel ke cakupan tes; cek nomor `SBBK-KOR/GFK/...` utuh.
  - PR 3: tambahkan penjagaan defensif `if b.Unit.ID != ""` sebelum memanggil `SBBKTerbaru`; `SBBKTerbaru` / `SBBKKoreksiDiMemori` hanya membaca cache memori 90 hari saat DB tersambung; `d.Catatan` saat `422` belum dipotong 300 rune; perkuat asersi `Dikoreksi` belum tampil sebelum koreksi.
  - PR 4: asersi pasca-penolakan di tes PostgreSQL belum mengecek saldo/mutasi tetap utuh di DB; filter `DELETE` cleanup tes PG bisa diperketat dengan `AND facility_id = 'pkm-mantangai'`.

## 3. Hasil Peran Penguji (Uji HTTP Nyata di Server Staging `127.0.0.1:18080`)

Dijalankan pada cabang gabungan sementara lokal (`tmp/uji-staging-ronde5`, gabungan PR 1–5 di atas `origin/main`, sudah dihapus sesudah uji).
Lingkungan: `APP_ENV=staging APP_SATUSEHAT=mati` tanpa `DATABASE_URL`, kata sandi demo acak 24 byte (tidak dicatat).

- Tes gabungan sebelum build: `go test -race -count=1 ./internal/modules/gfk/... ./internal/modules/apotek/...` (`ok`, `53.87s` / `29.64s`) dan `TestGFKUjiCobaSatuPuskesmasE2E` (`ok`, `4.51s`).
- `GET /healthz` → `200`
- Login `gfk1`, `apoteker1`, `pustu1`, `admin1`, `dinkes1`, `dinkes0`, `loket1`, `dokter1` → seluruhnya `200`
- Alur klinis pemakaian (`loket1` daftar `P-0008` -> `V-0005`, `dokter1` resep 250 satuan + selesai `303`, `apoteker1` serahkan `303`) berhasil
- `GET /gfk/lplpo` (`gfk1`) → `200`, memuat `LPLPO 26 Puskesmas`
- `GET /gfk/lplpo?q=Mantangai&status=belum` (`gfk1`) → `200`, memuat `LPLPO 1 dari 26 Puskesmas`
- `POST /rme/apotek/lplpo/kirim?bulan=<bulan>` (`apoteker1`, bulan `2099-01`, catatan `UjiRetensi422Ronde5`) → `422`, nilai catatan dipertahankan di input
- `POST /rme/apotek/lplpo/kirim` sah (`apoteker1`) → `303`
- `POST /gfk/lplpo/pkm-mantangai/setujui` (`gfk1`, 40 satuan) → `303`
- `GET /gfk/rekap-pengajuan` (`dinkes1`) → `200` (`open_panels=0`, atribut `data-rekap-buka` hadir); `ekspor.xlsx` → `200` (`PK\x03\x04`); `dinkes0` → **`403`**
- `GET /gfk/sbbk?tujuan=pkm-mantangai&bulan=<bulan>&filter_tujuan=pkm-mantangai` (`gfk1`) → `200`, mempertahankan `<input type="hidden" name="bulan">` (`1`) dan tautan reset berisi `bulan=` (`2`)
- `POST /gfk/sbbk` (`gfk1`, `j_92001267=40`) → `303` (`SBBK/GFK/2026/0001`)
- `GET /rme/apotek/lplpo?bulan=<bulan>` (`apoteker1`) → `200`, memuat `SBBK/GFK/2026/0001` dan chip `Masuk ke stok`
- `POST /gfk/sbbk/koreksi` (`gfk1`, alasan teks bebas uji) → `303`; `/rme/apotek/lplpo` memuat `Dikoreksi`, `/rme/apotek/stok` memuat `SBBK-KOR/GFK/`
- **Dampak PR P0 `#308`:** `GET /rme/admin/jejak` (`admin1`) → `200`, **`0`** kebocoran catatan LPLPO unit/GFK maupun alasan koreksi SBBK
- **Matriks RBAC:** `apoteker1`, `pustu1`, `admin1`, `dinkes1` → seluruhnya **`403`** pada `POST /gfk/sbbk` dan `POST /gfk/sbbk/koreksi`; `dinkes0`, `apoteker1`, `pustu1`, `admin1` → seluruhnya **`403`** pada `GET /gfk/rekap-pengajuan`
- **Zero Patient Data** (`Paulus Dummy`, `9999000000000008`, `RM-100008`, `NIK`, `No. RM`, `Diagnosis`, `SOAP`) pada `/gfk/lplpo`, `/gfk/lplpo?q=...`, `/gfk/sbbk`, dan `/gfk/rekap-pengajuan` → **`0` temuan**
- Server dimatikan bersih (`port_18080_after=CLOSED`), biner dan direktori sementara dihapus.

## 4. Audit Keamanan, Data, & Keselarasan PR `#308`

- **Keselarasan PR `#308`:** seluruh 20 titik `.Catat(...)` di `gfk/*` dan `apotek/*` sudah diaudit; `audit_logs` bebas dari teks bebas catatan LPLPO, alasan koreksi SBBK, alasan opname, maupun identitas pasien. Nomor dokumen `SBBK/GFK/...` dan `SBBK-KOR/GFK/...` tetap utuh saat melewati `audit.SamarkanEntri`. Dikunci dengan tes otomatis PR 2.
- **Format `apotek/stok.go`:** tetap dipertahankan `<KFA> <batch> ±n` (persediaan, bukan data pasien) sesuai keputusan PR `#308`; menunggu konfirmasi Zali bila kelak ingin diubah menjadi ID batch teknis.
- **Isolasi tenant, CSP, & escaping:** panel SBBK masuk di LPLPO Apotek hanya mengambil `b.Unit.ID` dan hanya menautkan `/rme/apotek/stok` (tanpa tautan `/gfk/*`); `value="{{.Catatan}}"` di-auto-escape; `gfk-edit.js` hanya menulis ulang `pathname + search`; 0 inline `<script>` / `style=` / `on*=`.

## 5. Hal di Luar Wilayah GFK yang Masih Menunggu

1. **`internal/modules/dokumen/sbbk.go`:** PDF ber-QR & halaman verifikasi QR SBBK belum menampilkan status `DIBATALKAN / DIKOREKSI` setelah SBBK dikoreksi.
2. **`gazali-arch/rme-kapuas-referensi`:** masih mengembalikan error tidak ditemukan (`Could not resolve to a Repository`, ekuivalen `404`) karena akun `pranklemper-ship-it` belum diberi akses baca (*Collaborator — Read*).
3. **`docs/daftar-keputusan.md` Butir `#35`:** fungsi `aman()` di `apotek` sudah diperbaiki sejak `78a49a5` dan kini diuji end-to-end pada PR 3; dokumen keputusan belum disunting karena di luar wilayah izin Ronde 5.
4. **Temuan pra-ada `internal/modules/apotek/lplpo.go`:** pengelompokan baris LPLPO hanya memakai `KFA` sehingga beberapa obat tanpa KFA di satu Puskesmas dapat tergabung menjadi satu baris.

## 6. Pemisahan Jujur: Sudah Diuji vs Belum Terverifikasi

- **Sudah diuji di VM ini:**
  - `gofmt -l .`, `go vet`, `golangci-lint run` (`0 issues` — berhasil dipasang di `/go/bin/golangci-lint`), `node --check static/js/gfk-edit.js`, dan `go test -race -count=1` lulus pada PR 1–5 dan pada cabang gabungan sementara.
  - Uji staging HTTP nyata lintas 6 peran (+ `loket1`/`dokter1`), Zero Patient Data (`0` temuan), audit PR `#308` (`leak_count=0`), `port_18080_after=CLOSED`.
  - Seluruh PR 1–5 ditinjau sub-agen `research` independen dan mendapat verdict **SETUJU**.
- **Belum terverifikasi (menunggu CI / akses / browser nyata):**
  - CI GitHub Actions untuk ke-6 PR Ronde 5 (baru berjalan setelah PR dibuka dari tautan compare).
  - Uji PostgreSQL nyata `TestPostgresTerimaLokasiDanBatas` pada PR 4 (dilewati di VM lokal karena `DATABASE_URL_UJI` kosong; akan dijalankan oleh CI `migrasi`).
  - Cetak PDF SBBK ber-QR via Typst (Typst belum terpasang di VM lokal).
  - Perilaku interaktif JavaScript `sinkronBukaRekap()` di browser nyata (VM hanya mengecek sintaks via `node --check` dan keberadaan atribut HTML via HTTP).
  - Verifikasi silang daftar kode KFA resmi dari `gazali-arch/rme-kapuas-referensi` (belum ada akses baca).
