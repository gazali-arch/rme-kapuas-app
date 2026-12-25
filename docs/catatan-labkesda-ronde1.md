# Catatan Pengembangan Labkesda — Ronde 1

Tanggal: 25 Desember 2026  
Basis cabang PR 1–5: `dbc7100` (saat Ronde 1 dimulai)  
Basis `origin/main` saat uji gabungan & PR 6: `9248c00` (0 PR terbuka; PR `#316`–`#325` sudah *merged*)  
Fork push: `pranklemper-ship-it/rme-kapuas-app`

## 1. Kepatuhan Wilayah Berkas

Seluruh perubahan hanya berada di wilayah izin Labkesda Ronde 1:
- `internal/modules/labkesda/*`
- `templates/layouts/labkesda.html`
- `templates/pages/labkesda_*.html`
- `db/queries/labkesda.sql` dan `internal/db/labkesda.sql.go` (hanya lewat `sqlc generate` v1.31.1)
- `docs/catatan-labkesda-ronde1.md`

Tidak ada perubahan pada `internal/modules/dokumen/*`, `internal/modules/lab/*`, `internal/modules/rajal/*`, `loket/*`, `apotek/*`, `gfk/*`, `dinkes/*`, `laporan/*`, `cmd/server/main.go`, `internal/platform/auth/izin.go`, `static/css/app.css`, `data/klinis/lab-pemeriksaan.csv`, atau `docs/daftar-keputusan.md`. Tidak ada migrasi baru (`00062`–`00069` tetap bersih) dan tidak ada dependensi baru.

## 2. Daftar 6 PR Labkesda Ronde 1

| # | Cabang | Commit | Penanda Risiko | Berkas Utama | Verifikasi Lokal | Peninjau Independen |
|---|---|---|---|---|---|---|
| 1 | `fix/labkesda-atomik-retensi-dan-validasi` | `c373146` | **PERUBAHAN BERISIKO** (mutasi & tampilan) | `internal/modules/labkesda/{ceklis,store,handlers,mandiri_handlers,hardening_test}.go`, `templates/pages/labkesda_{spesimen,mandiri}.html` | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 19.525s`) | **SETUJU** |
| 2 | `test/labkesda-jejak-tanpa-isi-dan-isolasi` | `47126bb` | — (tes saja) | `internal/modules/labkesda/jejak_tanpa_isi_test.go` | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 12.685s`) | **SETUJU** |
| 3 | `feat/labkesda-beranda-filter-dan-fallback-db` | `8750b4c` | **PERUBAHAN BERISIKO** (kueri DB & tampilan) | `db/queries/labkesda.sql`, `internal/db/labkesda.sql.go`, `internal/modules/labkesda/{store,handlers,postgres_test,beranda_filter_test}.go`, `templates/pages/labkesda_beranda.html` | `sqlc diff` bersih, `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 15.495s`) | **SETUJU** |
| 4 | `feat/labkesda-cetak-operasional` | `c955aab` | **PERUBAHAN BERISIKO** (rute & tampilan cetak) | `internal/modules/labkesda/{handlers,cetak,cetak_test}.go`, `templates/pages/labkesda_{spesimen,cetak_hasil,cetak_label,cetak_kuitansi}.html` | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 14.751s`) | **SETUJU** |
| 5 | `feat/labkesda-rekap-harian-dan-xlsx` | `ee9f2be` | **PERUBAHAN BERISIKO** (rute, ekspor `.xlsx` & tampilan) | `internal/modules/labkesda/{handlers,rekap,rekap_test}.go`, `templates/layouts/labkesda.html`, `templates/pages/labkesda_rekap.html` | `gofmt`, `go vet`, `golangci-lint` (`0 issues`), `go test -race` (`ok 13.595s`) | **SETUJU** (diulas pada `6f1334e`; `ee9f2be` hanya menambah catatan jendela 90 hari/Keputusan `#11` + sel `A14` + kasus tepi tes) |
| 6 | `docs/catatan-labkesda-ronde1` | (cabang ini) | Dokumentasi saja | `docs/catatan-labkesda-ronde1.md` | Tidak ada perubahan kode | — |

Tautan compare siap klik untuk membuka PR di GitHub (`gh pr create` lintas-fork ditolak `Resource not accessible by integration`):
1. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:fix/labkesda-atomik-retensi-dan-validasi?expand=1
2. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:test/labkesda-jejak-tanpa-isi-dan-isolasi?expand=1
3. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-beranda-filter-dan-fallback-db?expand=1
4. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-cetak-operasional?expand=1
5. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:feat/labkesda-rekap-harian-dan-xlsx?expand=1
6. https://github.com/gazali-arch/rme-kapuas-app/compare/main...pranklemper-ship-it:docs/catatan-labkesda-ronde1?expand=1

### Catatan Penggabungan Antar-PR
- Saat digabungkan berurutan di atas `origin/main` (`9248c00`) pada cabang sementara `tmp/uji-staging-labkesda-r1` (sudah dihapus), terjadi konflik kecil aditif di **`struct page` (`internal/modules/labkesda/handlers.go`)** saat merge PR 3, PR 4, dan PR 5 karena masing-masing menambah field halaman sendiri.
- Resolusi: pertahankan seluruh field tambahan dari semua PR (`IsiRujukan`..`CekDicentang`, `Asal`, `TotalSpesimen`, `ValidatorNama`..`RincianTarif`, `Bulan`, `Pilihan`, `Rekap`). `Routes()` ter-merge otomatis tanpa konflik.
- `origin/main` (`9248c00`) sudah memuat PR `#319` (audit gagal-tertutup) dan PR `#321` (klasifikasi rute laporan). Keduanya tidak menyentuh `labkesda`, dan tes penjaga `cmd/server` lulus saat digabungkan.

## 3. Hasil Peran Penguji (Uji HTTP Nyata di Server Staging `127.0.0.1:18080`)

Dijalankan pada cabang gabungan sementara lokal `tmp/uji-staging-labkesda-r1` di atas `origin/main` (`9248c00`).
Lingkungan: `APP_ENV=staging APP_SATUSEHAT=mati` tanpa `DATABASE_URL`, kata sandi demo acak 24 byte, `DemoPIN` dibaca dinamis di memori (tidak dicetak/disimpan).

- Verifikasi gabungan sebelum build:
  - `go vet ./internal/modules/labkesda/... ./cmd/server/...` → lulus
  - `golangci-lint run ./internal/modules/labkesda/...` → `0 issues`
  - `go test -race -count=1 ./internal/modules/labkesda/...` → `ok` (`31.635s`)
  - `go test -race -count=1 -run 'TestLabkesda|TestGagalTertutup|TestKlasifikasi|TestRute' ./cmd/server/...` → `ok` (`7.952s`)
- **Alur rujukan Puskesmas:** `loket1` daftar `P-0008` (`V-0005`) → `dokter1` order `GDS` + `AHIV` → `lab1` rujuk (`LAB-2026-0001`) → `labkesda1` filter `/labkesda?status=DIKIRIM&asal=rujukan&q=LAB-2026-0001` (`200`, bebas identitas lengkap pasien) → terima dengan teks bebas unik → isi hasil (`GDS=118`, `AHIV=Reaktif`) → peringatan **Pasal 33 UU PDP** tampil → validasi `422` mempertahankan ceklis tanpa memantulkan PIN → validasi sah dengan PIN (`303`) → cetak hasil (`200`, Pasal 33, bebas inline script/style/handler) & label (`200`, bebas inline script/style/handler) → hasil masuk kembali ke `/rme/lab/V-0005` (`PJ Labkesda: ATLM Labkesda Contoh`, `Dikerjakan Labkesda`, nilai `118`).
- **Catatan percobaan staging pertama & kedua:** percobaan pertama gagal karena asersi skrip uji menolak tag eksternal `<script src="/static/...">` milik layout (diperbaiki agar hanya menolak inline `<script>`, `<style>`, `style=`, `on*=`); percobaan kedua memakai nilai desimal `"118.5"` yang tidak ditemukan persis di `/rme/lab/V-0005` (diganti `"118"` dan lulus; format desimal hasil rujukan layak dicek terpisah).
- **Alur pasien mandiri:** daftar `422` mempertahankan `pengirim` → daftar sah (`LK-01` + `LK-21`, `LAB-2026-0002`) → bayar (`303`) → cetak kuitansi (`200`, bebas inline script/style/handler) → terima (`303`) → `422` atomik saat nilai rujukan `>40` karakter (input dipertahankan, data tidak tersimpan parsial) → simpan hasil sah (`303`) → validasi (`303`) → cetak hasil (`200`, Pasal 33, bebas inline script/style/handler) → daftar kedua & tolak dengan alasan unik → filter `?status=DITOLAK&asal=mandiri&q=...` (`200`).
- **Rekap & ekspor `.xlsx`:** `GET /labkesda/rekap` (`200`, memuat `"90 hari terakhir"` dan `"Daftar Keputusan #11"`, bebas inline script/style/handler, 0 PII); `GET /labkesda/rekap/ekspor.xlsx` (`200`, magic bytes `PK\x03\x04`, 0 `9999000000000008`/`RM-100008`/`Paulus Dummy`).
- **Kebijakan PR `#308`:** `admin1` `GET /rme/admin/jejak` (`200`) → **`0`** kebocoran teks bebas unik (kondisi, catatan, rujukan, pengirim, alasan), nilai hasil, maupun identitas pasien.
- **Matriks RBAC:** `lab1`, `dokter1`, `loket1`, `gfk1`, `dinkes1`, `admin1` → seluruhnya **`403`** pada `/labkesda`, `/labkesda/rekap`, `/labkesda/rekap/ekspor.xlsx`, dan `/labkesda/spesimen/LAB-2026-0001/cetak`; `labkesda1` membuka `/rme/lab` dialihkan (`303` ke `/labkesda`).
- Server dimatikan bersih (`port_18080_after=CLOSED`), biner dan direktori sementara dihapus.

## 4. Audit Keamanan, Privasi, & PR `#308`

- **PR `#308` (jejak tanpa isi sensitif):** 11 aksi audit wajib Labkesda terkunci lewat `jejak_tanpa_isi_test.go` (PR 2) dan dikonfirmasi di staging HTTP (`0` kebocoran di `/rme/admin/jejak`). Kode spesimen `LAB-YYYY-NNNN` tetap utuh melewati `audit.SamarkanEntri`.
- **Pasal 33 UU PDP:** peringatan hasil sensitif kini tampil juga pada spesimen rujukan Puskesmas (`!sp.Mandiri`) dan pada cetakan hasil operasional.
- **CSP & escaping:** halaman cetak operasional (`cetak`, `label`, `kuitansi`) memakai `data-print` tanpa inline `<script>`, `<style>`, `style=`, atau handler `on*=`; `html/template` aktif; seluruh kolom ekspor `.xlsx` memakai sanitasi anti-injeksi rumus (`amanSelLabkesda`, termasuk spasi, `\t`, `\r`, `\n`, `+`, `-`, `=`, `@`).
- **Retensi form `422`:** PIN tanda tangan tidak pernah dipantulkan kembali pada respons `422`.

## 5. Pemisahan Jujur: Sudah Diuji vs Belum Terverifikasi

- **Sudah diuji di VM ini:**
  - `gofmt`, `sqlc diff`, `go vet`, `golangci-lint run` (`0 issues`), `go test -race -count=1 ./internal/modules/labkesda/...`, dan tes penjaga `cmd/server` (`TestLabkesda|TestGagalTertutup|TestKlasifikasi|TestRute`).
  - Uji staging HTTP nyata lintas 7 akun (`labkesda1`, `lab1`, `dokter1`, `loket1`, `gfk1`, `dinkes1`, `admin1`), verifikasi PR `#308`, dan `port_18080_after=CLOSED`.
  - Tinjauan independen sub-agen `research` untuk PR 1–5 (**SETUJU** seluruhnya).
- **Belum terverifikasi:**
  - `TestPostgresSpesimen` (membutuhkan PostgreSQL nyata; hanya diuji kompilasi lokal dan dijalankan penuh oleh CI GitHub Actions).
  - CI GitHub Actions untuk PR 1–6 (PR lintas-fork belum dibuka di GitHub).
  - Cetak PDF ber-QR via Typst & verifikasi QR publik (di luar cakupan Ronde 1; `typst` tidak terpasang di VM).
  - Tampilan cetak fisik di browser nyata (`@media print` untuk kertas A4/thermal).
  - Format penampilan nilai desimal hasil Labkesda (mis. `118.5`) di halaman `/rme/lab/{vid}` Puskesmas.

## 6. Temuan Lanjutan & Menunggu Keputusan Zali

1. **Bug lintas modul `internal/modules/loket/handlers.go:79-80`:** helper `tgl` tidak mengonversi `.In(WIB)` sementara `jam` mengonversi — tanggal pada jam `00:00–06:59 WIB` berisiko tercetak mundur 1 hari. (Di luar wilayah Labkesda.)
2. **Keputusan tarif & retribusi (Daftar Keputusan `#11`):**
   - Kuitansi Labkesda saat ini menghitung tarif dari katalog CSV terbaru (belum memakai snapshot tarif saat pendaftaran).
   - Kuitansi belum menampilkan catatan khusus bila spesimen kemudian `DITOLAK`.
   - Dropdown rekap mendukung 12 bulan, namun cache memori mode DB memuat 90 hari terakhir (sudah diberi catatan jelas di UI dan sel `A14` `.xlsx`).
3. **Kode tes sensitif pada label tabung (`labkesda_cetak_label.html`):** label fisik saat ini mencetak kode tes seperti `AHIV` (Anti-HIV), `LK-21` (HBsAg), atau `LK-25` (NAPZA). Perlu arahan PJ Lab/Dinkes apakah kode tes sensitif sebaiknya disamarkan di label luar tabung.
4. **Penyelarasan audit gagal-tertutup (PR `#319`):** modul Labkesda belum memakai `audit.Keras` pada ekspor `.xlsx` / cetak hasil. Layak dipertimbangkan pada Ronde 2.
5. **Penguncian `validasiMu` (`internal/modules/labkesda/store.go`):** saat ini `validasiMu` menyerialisasi `Validasi` vs `Validasi`, belum menyerialisasi `Validasi` vs `IsiHasil` (temuan pra-ada PR 1, peluang balapan kecil bila hasil diedit bersamaan dengan validasi).
6. **Status 2 PR awal GFK Ronde 5:** pada `origin/main` (`9248c00`), PR `#322`–`#325` sudah *merged*, sedangkan cabang `fix/gfk-lplpo-sbbk-rekap-polish` dan `test/gfk-apotek-jejak-tanpa-isi` belum tampak di `main` (dan 0 PR terbuka). Mohon cek apakah kedua PR tersebut masih ingin dibuka/digabung.
7. **`gazali-arch/rme-kapuas-referensi`:** masih menunggu akses baca (*Collaborator — Read*) untuk akun `pranklemper-ship-it` agar verifikasi resmi katalog/tarif bisa dicocokkan langsung.
