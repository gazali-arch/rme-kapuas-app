# Penghapusan modul P1-P2-P3 dari repo RME

Keputusan: PRD dan AGENTS v4.0 memindahkan seluruh Siklus Manajemen P1-P2-P3 (SMD, MMD, Lokmin, USG/3H1P, RUK/RPK, RTL)
ke aplikasi `e-PKP`. Rencana langkah ada di `docs/rencana-hapus-p1-p3-dan-prioritas-golive.md`.

## Yang dihapus

- `internal/modules/manajemen/` (kode dan tiga berkas tesnya), lima templat `manajemen_*.html`, `db/queries/rencana.sql`
  beserta hasil `sqlc` (`internal/db/rencana.sql.go`, tipe tabel di `models.go`), `data/manajemen/`, dan
  `docs/catatan-p1-perencanaan.md`.
- Rute `/rme/manajemen/*`, aturan izinnya di `cmd/server/main.go`, ubin menu "P1 Perencanaan" dan "P2 Lokakarya Mini",
  kartu katalog "Manajemen P1-P2-P3", izin `IzinManajemen` (tidak ada pemakai lain), dan fungsi templat `manajemen.Funcs()`.
- Tes: `cmd/server/manajemen_test.go`, `TestUjiCelahManajemenPINKosong`, satu alamat di daftar `gfk_test.go`, dan suntikan
  `manajemen.Funcs()` di 11 berkas tes paket lain.

## Migrasi

Migrasi lama `00022` dan `00024` tidak diubah. `00064_hapus_p1_p3.sql` menghapus hanya tabel `lokmin_revisi` dan
`rencana_puskesmas_revisi` serta fungsi penjaga ubahnya (trigger ikut terhapus bersama tabel). `Down` membuat ulang
struktur kosong. **Isi tabel yang sudah ada tidak dapat dipulihkan setelah migrasi berjalan**; cadangkan dulu bila ada
revisi perencanaan atau notulen yang masih diperlukan.

## Yang sengaja tidak disentuh

`konfigurasi_berversi` (termasuk jenis `smd_pertanyaan` dan jadwal siklus P1; jenis ini kini tidak punya pemakai di
RME), `brankas_dokumen` (kategori `mmd`, KAK/TOR/RAB), `tutup_buku`, `pembukaan_tutup_buku`, `isian_laporan`,
`audit_logs`, `facilities`, `outbox_jobs`, fungsi umum `tolak_hapus()`, dan paket `platform/konfigurasi`.

## Belum dikerjakan

- Rujukan lama ke berkas yang dihapus masih ada di `docs/daftar-keputusan.md` (butir 13 sampai 15) dan catatan lama.
- Arsip tag Git `archive-p123-prototype` belum dibuat (pembuatan tag dari sesi ini diblokir). Kode P1-P3 tetap ada di
  riwayat `main` sampai commit penggabungan PR ini, jadi tag dapat dibuat dari commit sebelum PR ini.
