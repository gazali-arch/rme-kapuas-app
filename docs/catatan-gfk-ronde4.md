# Catatan Ronde 4 GFK — Fokus Uji Coba Satu Puskesmas (LPLPO ↔ SBBK)

Tanggal: 24 Desember 2026
Cabang dasar: `origin/main` (`d64cc08`, setelah PR `#305` dan `#306` di-merge)

## 1. Batasan Ronde 4 yang Dipatuhi

Sesuai arahan Zali:
- Fokus hanya pada alur **uji coba satu Puskesmas** (pengajuan & persetujuan LPLPO ↔ distribusi/SBBK ↔ koreksi SBBK). Fitur GFK baru di luar itu ditunda.
- **0 perubahan di `internal/modules/apotek/*`** pada seluruh cabang PR Ronde 4.
- **0 perubahan di luar wilayah GFK** (`rajal/*`, `loket/*`, `ranap/*`, `dinkes/*`, `laporan/*`, `pws/*`, `kualitas/*`, `dokumen/*`, `login*`, `cmd/server/main.go`, `izin.go`, `logistics.html`, `app.css`, `db/queries/*`, `db/migrations/*`).
- Tidak ada migrasi baru yang dibutuhkan; slot migrasi **`00062`–`00069` tetap bersih**.
- Tidak ada PR yang di-merge, tidak ada push ke `main`, dan tidak ada force push.

## 2. Daftar Cabang & PR Ronde 4

| No | Cabang | Commit | Risiko | Berkas yang Disentuh | Verifikasi Lokal | Peninjau Independen |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `feat/gfk-lplpo-tinjau-puskesmas-percontohan` | `6f4fbcc` | Rendah–Menengah (tampilan & retensi form 422) | `internal/modules/gfk/handlers.go`, `internal/modules/gfk/lplpo_pengajuan.go`, `internal/modules/gfk/lplpo_pilot_test.go`, `templates/pages/gfk_lplpo.html`, `templates/pages/gfk_lplpo_unit.html` | `gofmt`, `go vet`, `golangci-lint` (`0`), `TestLPLPO` `-race` PASS | **SETUJU** (4 catatan RENDAH non-blocking) |
| 2 | `feat/gfk-sbbk-prefill-dan-filter-puskesmas` | `0391d8f` | Rendah–Menengah (peringatan lunak & filter riwayat SBBK) | `internal/modules/gfk/handlers.go`, `internal/modules/gfk/sbbk_pilot_test.go`, `templates/pages/gfk_sbbk.html`, `templates/pages/gfk_beranda.html` | `gofmt`, `go vet`, `golangci-lint` (`0`), `go test -race -count=1 ./internal/modules/gfk/...` PASS | **SETUJU** (4 catatan RENDAH non-blocking) |
| 3 | `fix/gfk-sbbk-cetak-koreksi-dan-rekap-sync` | `6bd0f17` | Rendah (UX 422, status cetak batal, sinkron JS `buka`) | `internal/modules/gfk/handlers.go`, `internal/modules/gfk/sbbk_koreksi.go`, `internal/modules/gfk/sbbk_koreksi_test.go`, `templates/pages/gfk_sbbk_cetak.html`, `templates/pages/gfk_rekap_pengajuan.html`, `static/js/gfk-edit.js` | `gofmt`, `node --check`, `go vet`, `golangci-lint` (`0`), `go test -race -count=1 ./internal/modules/gfk/...` PASS | **SETUJU** (5 catatan RENDAH non-blocking) |
| 4 | `test/gfk-uji-coba-satu-puskesmas-e2e` | `2a096d6` | Tes saja (0 ubah kode produksi) | `cmd/server/gfk_pilot_e2e_test.go` | `gofmt`, `go vet`, `golangci-lint` (`0`), `TestGFKUjiCobaSatuPuskesmasE2E` `-race` PASS (`3.28s`) | **SETUJU** (4 catatan RENDAH non-blocking) |
| 5 | `docs/catatan-gfk-ronde4` | (cabang ini) | Dokumentasi saja | `docs/catatan-gfk-ronde4.md` | Tidak ada perubahan kode | — |

Tautan compare siap klik untuk membuka PR di GitHub (push lewat fork `pranklemper-ship-it`):
1. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/gfk-lplpo-tinjau-puskesmas-percontohan?expand=1
2. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/gfk-sbbk-prefill-dan-filter-puskesmas?expand=1
3. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/gfk-sbbk-cetak-koreksi-dan-rekap-sync?expand=1
4. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:test/gfk-uji-coba-satu-puskesmas-e2e?expand=1
5. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:docs/catatan-gfk-ronde4?expand=1

### Catatan Konflik Merge Ringan Saat Merge Berurutan
- **PR 1 + PR 2** dan **PR 4 + PR 5**: bersih tanpa konflik.
- **PR 2 + PR 3**: saat digabung berurutan, terdapat 1 blok konflik penyelarasan spasi/baris bersebelahan di `struct page` pada `internal/modules/gfk/handlers.go` (`PrefillBulan..FilterTujuan` dari PR 2 dan `AlasanKoreksi, KoreksiGagal` dari PR 3). Kedua blok dipertahankan seluruhnya (sudah dibuktikan saat uji staging gabungan lokal).

### Ringkasan Catatan RENDAH Non-Blocking dari Peninjau Independen
- **PR 1:** `urlquery` di segmen path URL (aman untuk seluruh 26 slug `[a-z-]+`), judul `<h1>` ikut mengecil saat filter aktif (`len .Rekap` vs `TotalUnitLPLPO`), `ErrBatasJumlah` di `pesanLPLPO` bersifat defensif, pengayaan kasus tepi opsional (303 saat `Diminta > StokGFK`, input `"abc"`/`"0"`).
- **PR 2:** `<select>` di `.gfk-cari` dapat melebar penuh karena `static/css/app.css` hanya membatasi lebar `.gfk-cari .form-input`; parameter `bulan` belum ikut dipertahankan saat filter riwayat `filter_tujuan` dipakai; peringatan lunak anti-kirim ganda memakai cache 20 SBBK terbaru (best-effort/non-blocking); `obatGFK()` terpanggil dua kali in-memory saat prefill.
- **PR 3:** layout `dinkes.html` tidak memuat `gfk-edit.js` (fallback server-side tetap berfungsi bagi `dinkes_bidang`); guard `if (!raw) continue;` pada `getAttribute('href')` dan sinkronisasi `href` tombol `[data-toggle-rekap]` di `static/js/gfk-edit.js`; pengelompokan import `apotek` di `sbbk_koreksi_test.go`; pengayaan asersi kalimat spesifik `ErrBatasJumlah` dan karakter HTML di alasan 422.
- **PR 4:** `cekBebasDataPasien` dapat diperluas dengan nilai identitas aktual `P-0008` (`9999000000000008`, `RM-100008`); isi workbook `.xlsx` belum diparsing di E2E (sudah diuji di unit test `rekap_pengajuan_test.go`); efek balik saldo setelah koreksi SBBK belum dicek di layar Apotek E2E (sudah diuji di unit/PG test `sbbk_koreksi_test.go`); asersi substring atribut HTML input prefill sensitif terhadap urutan atribut.

## 3. Hasil Peran Penguji (Uji HTTP Nyata di Server Staging `127.0.0.1:18080`)

Dijalankan pada cabang gabungan sementara lokal (PR 1 + PR 2 + PR 3 di atas `origin/main`, tidak di-push dan sudah dihapus sesudah uji).
Lingkungan: `APP_ENV=staging APP_SATUSEHAT=mati` tanpa `DATABASE_URL`, kata sandi demo acak (tidak dicatat di kode/log/laporan).

- `GET /healthz` → `200`
- Login `gfk1`, `apoteker1`, `dinkes1`, `dinkes0`, `pustu1`, `admin1` → seluruhnya `200`
- `GET /gfk/lplpo?q=Mantangai&status=belum` (`gfk1`) → `200`, chip filter & hasil `Mantangai` tampil
- `GET /gfk/lplpo/pkm-mantangai` (`gfk1`) → `200`, seksi `"SBBK terbaru ke Puskesmas ini"` tampil
- `POST /gfk/sbbk` (`gfk1`, `pkm-mantangai`, `j_92001267=12`) → `303` ke `/gfk/sbbk/cetak?nomor=SBBK%2FGFK%2F2026%2F0001&baru=1`
- `GET /gfk/sbbk?filter_tujuan=pkm-mantangai` (`gfk1`) → `200`, memuat `SBBK/GFK/2026/0001`
- `POST /gfk/sbbk/koreksi` alasan `"ab"` (`gfk1`) → `422`, alasan `value="ab"` dan panel `<details class="stok-aksi no-print" open>` tetap terbuka
- `POST /gfk/sbbk/koreksi` oleh `apoteker1`, `dinkes1`, `pustu1`, `admin1` → seluruhnya **`403`**
- `POST /gfk/sbbk/koreksi` sah (`gfk1`) → `303`, halaman cetak memuat **`DIBATALKAN / DIKOREKSI`**, beranda `/gfk` memuat chip **`Dikoreksi`**
- `GET /gfk/rekap-pengajuan`: `dinkes1` → `200` (`0` panel `data-lipat-rekap open`, atribut sinkron `data-rekap-buka` hadir); `dinkes0`, `apoteker1`, `pustu1`, `admin1` → seluruhnya **`403`**
- Zero Patient Data check (`nik pasien`, `no. rm`, `diagnosis`, `soap`, `paulus dummy`) → **`0` temuan**
- Server dimatikan bersih (`port_18080_after=CLOSED`) dan seluruh berkas sementara dihapus.

## 4. Ringkasan Audit Keamanan & Data

- **Zero Patient Data:** tidak ada data/NIK/No. RM/diagnosis/nama pasien/resep per pasien di layar, ekspor, maupun tes baru.
- **RBAC:** seluruh rute operasional GFK tetap terlindung `IzinGFK`; `/gfk/rekap-pengajuan` tetap baca-saja `GET`/`HEAD` bagi `gfk` dan `dinkes_bidang` berbidang (`dinkes0` tetap `403`); tidak ada perubahan pada `izin.go` atau `cmd/server/main.go`.
- **Escaping, CSP, Anti-Crash:** `html/template` auto-escaping aktif untuk `AlasanKoreksi`, `CatatanGFK`, `NilaiSetuju`, `Q`; `urlquery` dipakai di tautan dinamis; 0 inline `<script>`, 0 `style=`, 0 handler `on*=`; `new URL(...)` di `gfk-edit.js` diurai terhadap `window.location.origin` dan hanya menulis `pathname + search` (bebas open redirect); 0 `panic()`.
- **Kepatuhan batas wilayah:** 0 berkas di `internal/modules/apotek/*` disentuh pada seluruh ronde.

## 5. Temuan di `internal/modules/apotek/*` & `internal/modules/dokumen/*` (Sengaja Tidak Disentuh — Menunggu Izin Zali)

1. **`internal/modules/dokumen/sbbk.go`:** PDF ber-QR dan halaman verifikasi QR SBBK belum menampilkan status `DIBATALKAN / DIKOREKSI` apabila SBBK tersebut sudah dikoreksi. (Saat ini hanya ditandai di lembar cetak HTML & daftar GFK.)
2. **`internal/modules/apotek/handlers.go` & `templates/pages/apotek_lplpo.html`:**
   - Fungsi `aman()` pada ekspor LPLPO masih versi lama (belum menangani LF/spasi di depan — Butir `#35` `docs/daftar-keputusan.md`).
   - Form kirim LPLPO belum mempertahankan `catatan` saat gagal validasi `422`.
   - Halaman LPLPO Apotek belum menampilkan daftar SBBK masuk dari GFK (saat ini terlihat di riwayat mutasi stok `/rme/apotek/stok`).
3. **Catatan non-blocking Ronde 3 pada `internal/modules/apotek/*`:** `Postgres.Terima` belum meneruskan `Lokasi: b.Lokasi`, dan `Store.Terima` mode memori belum mengecek batas akumulasi `1.000.000`.
4. **Repo referensi `gazali-arch/rme-kapuas-referensi`:** masih mengembalikan `404` (*repository not found*) karena akun `pranklemper-ship-it` belum diberi akses baca (*Collaborator — Read*).

## 6. Checklist Operasional Uji Coba Satu Puskesmas (LPLPO ↔ SBBK)

1. **Apoteker Puskesmas** membuka `/rme/apotek/lplpo`, memilih bulan berjalan, memeriksa angka permintaan dari mutasi/penyerahan, lalu menekan **Kirim LPLPO ke GFK** (status berubah *Diajukan ke GFK*).
2. **Petugas GFK** membuka `/gfk/lplpo`, memakai chip **Diajukan** atau pencarian nama Puskesmas percontohan, lalu membuka **Rincian**.
3. **Petugas GFK** membandingkan kolom **Diminta** dengan **Stok GFK** (perhatikan peringatan lunak *Stok GFK kurang* bila ada), menyesuaikan jumlah disetujui + catatan bila perlu, lalu menekan **Setujui LPLPO**.
4. **Pimpinan / Bidang Dinkes** (opsional) membuka `/gfk/rekap-pengajuan` untuk melihat ringkasan agregat pengajuan kabupaten tanpa data pasien (rincian tertutup bawaan, dapat dibuka/ditutup atau diunduh `.xlsx`).
5. **Petugas GFK** menekan **Buat SBBK sesuai persetujuan** → memeriksa banner prefill, peringatan stok kosong/kurang, dan peringatan lunak anti-kirim ganda → menekan **Simpan SBBK** → cetak SBBK. Bila salah kirim, batalkan lewat panel **Koreksi / batalkan SBBK ini** (jurnal balik tanpa hapus data).
6. **Apoteker Puskesmas** membuka `/rme/apotek/stok` dan memastikan mutasi penerimaan `SBBK/GFK/...` sudah menambah stok Apotek Puskesmas.

## 7. Pemisahan Jujur: Sudah Diuji vs Belum Terverifikasi

- **Sudah diuji di VM ini:**
  - `gofmt -l`, `go vet`, `golangci-lint run` (`0 issues`), `node --check static/js/gfk-edit.js`, dan `go test -race` lulus pada PR 1–4.
  - Uji E2E penuh `TestGFKUjiCobaSatuPuskesmasE2E` (`PASS`, `3.28s`).
  - Uji HTTP nyata server staging (gabungan PR 1–3) lintas 6 peran demo, Zero Patient Data (`0` temuan), `port_18080_after=CLOSED`.
  - Seluruh 4 PR kode/tes ditinjau sub-agen independen terpisah dan mendapat verdict **SETUJU**.
- **Belum terverifikasi (dugaan/menunggu CI & akses):**
  - CI GitHub Actions untuk 5 PR Ronde 4 (baru dijalankan setelah PR dibuka dari tautan compare).
  - Pengujian PostgreSQL nyata (tidak ada perubahan SQL/migrasi di Ronde 4, namun CI `migrasi` tetap perlu dijalankan).
  - Cetak PDF SBBK ber-QR via Typst (Typst belum terpasang di VM lokal).
  - Perilaku interaktif JavaScript `sinkronBukaRekap()` di browser nyata (VM hanya mengecek sintaks via `node --check` dan keberadaan atribut HTML via HTTP).
  - Verifikasi silang daftar kode KFA resmi dari `gazali-arch/rme-kapuas-referensi` (belum ada akses baca).
