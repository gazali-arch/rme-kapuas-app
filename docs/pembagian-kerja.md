# Pembagian kerja antar-agen AI

Tiga agen bekerja paralel di repo ini. Semua wajib mematuhi `AGENTS.md`.

| Agen | Tugas | Wilayah berkas (pemilik) |
|---|---|---|
| Kiro | Rekam Medis Pasien (riwayat per pasien, pita warna map) dan tanda tangan pemeriksa (PIN) | `internal/modules/rajal/rekam_medis*.go`, `templates/pages/rm_*.html`, `internal/platform/auth/` |
| Agy (Antigravity) | CKG Sekolah 7–17 tahun (KMK HK.01.07/MENKES/770/2025) | `internal/modules/rajal/ckg_sekolah*.go`, `data/klinis/*sekolah*`, bagian sekolah di `templates/pages/rajal_ckg.html` |
| GitHub Copilot | Housekeeping worker: hapus sesi kedaluwarsa, partisi bulanan otomatis (AGENTS 6 dan 7.3) | `internal/platform/housekeeping/`, `db/queries/housekeeping.sql` |
| Kiro (sesi cloud) | e-Posyandu tahap 1: pencatatan kader, rekap per Posyandu | `internal/modules/posyandu/`, `data/posyandu/`, `templates/pages/posyandu*.html`, `templates/partials/posyandu_head.html`, `db/queries/posyandu.sql` |
| GitHub Copilot (Impor Excel) | Kerangka API impor Excel dengan validasi dan pratinjau dry-run | `internal/platform/impor/`, `go.mod`, `go.sum` |
| Kiro (A-Dinkes) | Ruang kerja A-Dinkes (PRD Workspace 6, AGENTS 7.1 dan 9.3). Tahap 1: pantauan tutup buku 26 Puskesmas dan pantauan antrean sinkronisasi, hanya baca, di alamat `/dinkes`. | `internal/modules/dinkes/`, `templates/layouts/dinkes.html`, `templates/pages/dinkes_*.html`, `cmd/server/dinkes_test.go`, `internal/modules/laporan/pembukaan.go` (buka kunci tutup buku) |
| Kiro (Labkesda) | Ruang kerja Labkesda (PRD 3.5): rujukan spesimen dari lab Puskesmas, pelacakan status, hasil per parameter LOINC, validasi PJ, hasil kembali ke RME pengirim. Di alamat `/labkesda`. | `internal/modules/labkesda/`, `templates/layouts/labkesda.html`, `templates/pages/labkesda_*.html`, `templates/pages/lab_rujukan.html`, `templates/partials/status_spesimen.html`, `db/queries/labkesda.sql`, `cmd/server/labkesda_test.go` |
| Kiro (GFK) | Ruang kerja GFK Kabupaten (PRD 3.4): stok pusat, LPLPO 26 Puskesmas, SBBK. Zero Patient Data. Di alamat `/gfk`. | `internal/modules/gfk/`, `internal/modules/apotek/sbbk*.go`, `templates/layouts/logistics.html`, `templates/pages/gfk_*.html`, `db/queries/gfk.sql`, `cmd/server/gfk_test.go` |

## Aturan bersama
1. Satu tugas = satu branch = satu PR ke `main`. Nama branch: `feat/<tugas>` atau `fix/<tugas>`.
2. Jangan mengubah berkas di wilayah agen lain. Bila terpaksa menyentuh berkas bersama (`cmd/server/main.go`,
   `internal/modules/rajal/handlers.go`, `static/css/app.css`), ubah sesedikit mungkin dan tulis di deskripsi PR.
3. Migrasi: ambil nomor berikutnya setelah yang ada di `main` saat membuat PR. Bila nomor bentrok dengan PR lain yang
   sudah di-merge, ganti nomor sebelum merge.
4. Semua SQL lewat `db/queries/*.sql`. Jangan menulis `internal/db/` dengan tangan: job CI `sqlc` membuatnya otomatis.
5. Data dummy saja. Dilarang NIK, nama, atau foto pasien sungguhan, juga di tangkapan layar.
6. PR baru boleh di-merge bila ketujuh pemeriksaan CI hijau: build, sqlc, migrasi, docker, rahasia, kerentanan, kode.
7. Uji wajib untuk setiap aturan klinis atau keamanan: nilai di bawah, tepat di, dan di atas ambang.
8. Rujukan regulasi dan juknis ada di repo `gazali-arch/rme-kapuas-referensi` (dibaca saja, tidak dibaca aplikasi saat berjalan).
