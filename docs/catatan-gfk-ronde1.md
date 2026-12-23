# Catatan Audit & Pengujian GFK — Ronde 1

Tanggal: 23 Desember 2026. Wilayah: ruang kerja GFK (`/gfk`) dan irisan distribusi obat pada `internal/modules/apotek`.
Seluruh perubahan ronde 1 disiapkan pada 5 cabang terpisah di fork `pranklemper-ship-it/rme-kapuas-app` (tanpa merge ke `main`, tanpa menyentuh modul rajal/loket/ranap/dinkes/laporan/pws/kualitas/login/`static/css/app.css`).

## 1. Ringkasan Eksekutif

- **Zero Patient Data (`gfk`):** **Terpenuhi** (sudah diuji kode dan HTTP nyata). Tidak ditemukan kebocoran NIK, No. RM, nama pasien, diagnosis, kunjungan, atau resep per pasien pada `/gfk*`, template `gfk_*.html`, lembar cetak/PDF SBBK, maupun `/rme/notifikasi` (`{"total":0,"butir":[]}`).
- **Hak Akses & TOTP:** Seluruh rute `/gfk*` (GET & POST) dilindungi `authSvc.Wajib(..., IzinGFK)` dan wajib TOTP (`PeranWajibTOTP["gfk"] = true`). Uji HTTP nyata untuk 4 peran non-GFK (`apoteker1`, `pustu1`, `admin1`, `dinkes1`) dan uji otomatis `cmd/server/gfk_keamanan_test.go` untuk seluruh 14 akun demo non-GFK aktif mengembalikan `403`.
- **Isolasi Antar-Puskesmas:** SBBK memvalidasi tujuan terhadap daftar Puskesmas dan menolak tujuan sama dengan asal (`gfk-kapuas`). Distribusi Pustu menolak desa milik Puskesmas lain (`62.03.01.1006`, Murung Keramat / Puskesmas Panamas -> `422`), berhasil ke desa penugasan (`62.03.09.2005`, Pulau Kaladan -> `303`), dan penerimaan oleh `pustu1` berhasil tepat satu kali.
- **Konkurensi / Balapan:** 5 permintaan HTTP `POST /gfk/sbbk` serentak di server staging lokal (masing-masing meminta 40% stok) dan 6 permintaan di `TestGFKSBBKBalapanHTTP` menghasilkan tepat 2 berhasil (`303`, nomor unik) dan sisanya ditolak (`422`), tanpa `500`/panic dan tanpa stok minus.

## 2. Daftar Temuan Audit Keamanan & Data (`GFK-01` s.d. `GFK-20`)

| ID | Risiko | Lokasi | Status Bukti | Ringkasan | Status / Usulan |
|---|---|---|---|---|---|
| GFK-01 | Sedang | `apotek/stok.go:168-175`, `gfk/handlers.go:239-247` | Terkonfirmasi kode & HTTP | `jenis` koreksi tak dikenal diam-diam dijadikan `KOREKSI`; error `ParseInt` ID diabaikan | Diperbaiki di sisi handler GFK (`fix/gfk-validasi-input-form`); validasi ketat di `apotek/stok.go` disarankan menyusul |
| GFK-02 | Sedang | `apotek/sbbk.go:81,93,187-190` | Terkonfirmasi kode | Shallow copy slice `Item` pada `SBBKTerbaru`, `SBBKByNomor`, `KirimSBBK` | Diperbaiki (`fix/apotek-konkurensi-dan-aman-ekspor`) |
| GFK-03 | Sedang | `apotek/distribusi.go:134-136` | Terkonfirmasi kode | ID `DO-...` hanya berbasis waktu mikrodetik; berisiko tabrakan | Diperbaiki dengan sufiks `distUrut` per-proses (`fix/apotek-konkurensi-dan-aman-ekspor`); untuk multi-instance pertimbangkan sequence DB/random |
| GFK-04 | Sedang | `apotek/handlers.go:540-545,673-678` | Terkonfirmasi kode | `aman()` belum menangkal LF dan spasi ASCII awal; beberapa sel string `lplpoCSV` belum dibungkus `aman()` | Diperbaiki menyamai pola PR #274 (`fix/apotek-konkurensi-dan-aman-ekspor`); catat PR #278 soal penyatuan `aman()` |
| GFK-05 | Sedang | `gfk/handlers.go:350,356` | Terkonfirmasi kode | `lplpoUnit` menulis `audit_logs` sebelum cek `p.Unit.ID != ""` (polusi audit 404) | Diperbaiki (`fix/gfk-audit-dan-spoofing-sbbk`) |
| GFK-06 | Sedang | `dokumen/handlers.go:37-52` | Terkonfirmasi kode | `AlamatVerifikasi` mempercayai `X-Forwarded-Host` tanpa allowlist saat `TrustProxy` aktif | Ditunda (di luar wilayah GFK); usulan: tambah `APP_PUBLIC_BASE_URL`/allowlist host |
| GFK-07 | Rendah | `gfk/handlers.go:414-416` | Terkonfirmasi kode & HTTP | `sbbkDaftar` memantulkan `?ok=1&nomor=...` palsu ke pesan sukses | Diperbaiki (`fix/gfk-audit-dan-spoofing-sbbk`) |
| GFK-08 | Rendah | `gfk/handlers.go:270-272` | Terkonfirmasi kode | `terimaForm` belum mencatat audit `VIEW` | Diperbaiki (`fix/gfk-audit-dan-spoofing-sbbk`) |
| GFK-09 | Rendah | `gfk/handlers.go:285-295` | Terkonfirmasi kode & HTTP | Validasi obat terlambat dan format tanggal ED rusak dilaporkan sebagai "sudah lewat" | Diperbaiki di sisi GFK (`fix/gfk-validasi-input-form`); hal serupa di `apotek/handlers.go:357-367` disarankan menyusul |
| GFK-10 | Rendah | `gfk/handlers.go:431-443` | Terkonfirmasi kode & HTTP | `sbbkBuat` meneruskan kunci `j_<sembarang>` ke `KirimSBBK` sehingga dipantulkan ke pesan galat stok (ter-escape HTML) | Diperbaiki (`fix/gfk-validasi-input-form`) |
| GFK-11 | Sedang | `auth/service.go:352`, `auth/postgres.go:79-89` | Terkonfirmasi kode | Akun contoh `gfk1` di PostgreSQL berisiko ditugaskan ke semua Puskesmas karena `FacilityID: ""` | Ditunda (wilayah `internal/platform/auth`); usulan: tetapkan `FacilityID: "gfk-kapuas"` |
| GFK-12 | Rendah | `auth/middleware.go:185`, `loket/handlers.go:130-138` | Terkonfirmasi kode | `gfk-kapuas` belum ada di `FasilitasRuang`; peran `gfk` dapat membuka `/rme/pengaturan/preferensi` & `/rme/unit` (tanpa data pasien) | Ditunda (wilayah `auth`/`loket`); usulan: daftarkan `gfk-kapuas` di `FasilitasRuang` |
| GFK-13 | Sedang | `apotek/store.go:181`, `dokumen/sbbk.go:86-96` | Terkonfirmasi kode | `SBBKByNomor` dan verifikasi QR publik SBBK hanya mencari jendela memori 90 hari setelah restart | Ditunda; usulan: fallback kueri PostgreSQL `SBBKByNomor` untuk SBBK >90 hari |
| GFK-14 | Rendah | `dokumen/skl.go:148-167`, `publicportal/handlers.go:562-600` | Terkonfirmasi kode | Perbandingan PIN QR belum constant-time, map `gagal` belum dipangkas global, dan tanpa audit gagal | Ditunda (di luar wilayah GFK) |
| GFK-15 | Rendah | `db/queries/apotek.sql:78-81` | Terkonfirmasi kode | `TerimaDistribusiObat` SQL belum menyertakan `AND desa_kode = @desa_kode` (lapisan aplikasi sudah memvalidasi) | Ditunda (butuh perubahan `sqlc` bersama) |
| GFK-16 | Rendah | `apotek/postgres.go:20` | Terkonfirmasi kode | `jml()` diam-diam meng-clamp nilai di luar ±1.000.000 | Ditunda; usulan: tolak eksplisit bila total batch melebihi batas |
| GFK-17 | Rendah | `templates/pages/gfk_{beranda,sbbk,sbbk_cetak}.html` | Terkonfirmasi kode | Tautan `?nomor={{.Nomor}}` belum memakai `urlquery` eksplisit; kolom Tujuan menampilkan ID mentah `pkm-...` | Diusulkan untuk ronde berikutnya (UX/hardening template) |
| GFK-18 | Rendah | `apotek/lplpo.go:198-209` vs `db/queries/apotek.sql:59` | Terkonfirmasi kode | Mode memori `LPLPO` menghitung `default:` (`KELUAR_SBBK`) ke kolom koreksi, sedangkan SQL hanya `KOREKSI` | Ditunda (belum berdampak karena LPLPO hanya dipanggil untuk Puskesmas) |
| GFK-19 | Rendah | `cmd/server/main.go:240` | Catatan/dugaan | Pastikan konfigurasi produksi selalu menolak start bila `APP_TOTP` bukan `wajib` | Selaras dengan butir keputusan 28 di `docs/daftar-keputusan.md` |
| GFK-20 | Rendah | `apotek/distribusi.go:248-253` | Terkonfirmasi kode | `pindahTx` belum memeriksa kesamaan ED saat menambah ke batch tujuan yang sudah ada | Diusulkan untuk ronde berikutnya |

## 3. Hasil Uji Penguji (HTTP Nyata di `127.0.0.1:18080`)

Lingkungan: `APP_ENV=staging APP_SATUSEHAT=mati` tanpa `DATABASE_URL` (server sudah dimatikan bersih setelah uji, port `18080` tertutup).

- **Sudah diuji langsung lewat HTTP:**
  - Login 5 peran (`gfk1`, `apoteker1`, `pustu1`, `admin1`, `dinkes1`).
  - Matriks akses `403` seluruh rute GFK (GET & POST) untuk 4 peran non-GFK.
  - Zero Patient Data peran `gfk1` pada seluruh halaman GFK, `/rme/notifikasi`, `/dinkes`, `/labkesda`, dan rute klinis.
  - Form terima barang (valid, kosong, tanpa obat + ED kosong, ED rusak/lewat, jumlah 0/negatif/ekstrem, batch HTML, dokumen HTML >40 karakter).
  - Form koreksi (valid, alasan pendek, fisik negatif/ekstrem, `jenis` asing, `KELUAR_ED` belum kedaluwarsa).
  - Form SBBK (spoofing `?ok=1&nomor=...`, tujuan kosong/asing/GFK sendiri, jumlah kosong/ekstrem, kunci `j_<script>`, valid, cetak HTML, `/gfk/sbbk/pdf` mengalihkan ke `pdf=tidak` karena Typst tidak terpasang lokal).
  - Uji balapan HTTP 5 `POST /gfk/sbbk` serentak (stok awal 25.084, masing-masing 10.033 -> 2 berhasil `303`, 3 ditolak `422`, sisa 5.018).
  - LPLPO rekap, detail valid, bulan `2000-01`/rusak, detail unit asing (`404`), dan `/gfk/radar`.
  - Distribusi `apoteker1` ke desa asing (`422`) dan desa sendiri (`303`).
- **Sudah diuji lewat `go test -race`:**
  - End-to-end penerimaan kiriman oleh `pustu1` di desa `62.03.09.2005` (`cmd/server/gfk_keamanan_test.go`).
  - Matriks 14 akun demo non-GFK aktif (`cmd/server/gfk_keamanan_test.go`).
  - Uji balapan `Store.KirimSBBK`, `Store.Kirim` (jam dibekukan), `Store.TerimaKiriman` ganda, deep-copy `SBBK`, dan `aman()` (`internal/modules/apotek/{aman_test,balapan_gfk_test}.go`).

## 4. Pemetaan Cabang PR Ronde 1

1. `fix/gfk-audit-dan-spoofing-sbbk` (*PERUBAHAN BERISIKO*) — GFK-05, GFK-07, GFK-08.
2. `fix/gfk-validasi-input-form` — GFK-01 (handler GFK), GFK-09 (GFK), GFK-10.
3. `test/gfk-akses-dan-zero-patient-lengkap` (*PERUBAHAN BERISIKO*) — jaring pengaman 14 akun, Zero Patient Data lanjutan, isolasi desa nyata `62.03.01.1006`, terima Pustu, dan balapan HTTP SBBK.
4. `fix/apotek-konkurensi-dan-aman-ekspor` (*PERUBAHAN BERISIKO*, berkas bersama `internal/modules/apotek/*`) — GFK-02, GFK-03, GFK-04.
5. `docs/catatan-gfk-ronde1` — catatan ronde 1 ini.

## 5. Menunggu Keputusan Zali

1. **SBBK langsung ke Pustu vs lewat Apotek Puskesmas induk** (`docs/catatan-gfk.md`). *Usulan:* pertahankan lewat Apotek Puskesmas induk terlebih dulu agar alur serah terima dua langkah tetap konsisten; evaluasi pengiriman langsung untuk Pustu terpencil bila diminta Dinkes.
2. **Alur pengajuan & persetujuan LPLPO** (`docs/catatan-gfk.md`). *Usulan:* tambahkan status `DIAJUKAN` / `DISETUJUI` di fase berikutnya bila Dinkes membutuhkan persetujuan manual atas angka permintaan otomatis.
3. **Daftar obat dan stok awal nyata GFK dari Dinkes** (`docs/catatan-gfk.md`). *Usulan:* impor lewat migrasi seed berversi setelah daftar resmi dan kode KFA terverifikasi tersedia.
4. **Radar stok kritis/ED 26 Puskesmas** (`docs/catatan-gfk.md`). *Usulan:* perluas radar GFK agar juga mencakup indikator stok menipis dan sub-stok Pustu bila diperlukan Dinkes.
5. **Tindak lanjut temuan di luar wilayah GFK:** `GFK-06` (`APP_PUBLIC_BASE_URL` / allowlist `X-Forwarded-Host`), `GFK-11` (`FacilityID: "gfk-kapuas"` untuk `gfk1`), `GFK-12` (`FasilitasRuang`), dan `GFK-13` (fallback DB untuk SBBK >90 hari). *Usulan:* jadwalkan ke sesi inti/keamanan.
6. **Penyatuan fungsi `aman()`** (selaras PR #278 butir keputusan 35). *Usulan:* tetap salin per paket dulu seperti PR #274, lalu satukan ke paket platform bersama bila Zali setuju.

## 6. Hal yang Belum Terverifikasi

- **Repo privat `gazali-arch/rme-kapuas-referensi`:** tidak dapat diakses oleh akun integrasi GitHub; belum bisa memeriksa `master-data/` dan kode KFA resmi.
- **CI GitHub Actions & uji PostgreSQL (`DATABASE_URL_UJI`):** menunggu PR dibuka/dijalankan di `gazali-arch/rme-kapuas-app` (pembuatan PR lintas-fork otomatis ditolak `HTTP 403 Resource not accessible by integration`).
- **`go test -race ./...` penuh lintas seluruh paket repo:** pada lokal baru dijalankan terarah untuk `internal/modules/gfk`, `internal/modules/apotek`, `internal/modules/dokumen`, dan tes GFK di `cmd/server` (sementara `gofmt -l .`, `go vet ./...`, dan `golangci-lint run ./...` sudah dijalankan penuh dan lulus `0 issues`).
- **Cetak PDF SBBK via Typst:** Typst belum terpasang di lingkungan uji lokal; hanya jalur redirect `pdf=tidak` yang teruji.
