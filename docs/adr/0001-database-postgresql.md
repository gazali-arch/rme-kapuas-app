# ADR 0001: Basis data produksi memakai PostgreSQL

Status: **diputuskan** (agen pengembang, atas permintaan Tim IT Dinkes). Tinjau ulang bila ada kendala infrastruktur Dinkes.

## Keputusan
Server produksi SIKDA-RME Kab. Kapuas memakai **PostgreSQL 16 atau lebih baru**, diakses dari Go lewat `pgx/v5` dan `sqlc`, migrasi dengan `goose`. Ini sesuai AGENTS Bagian 1.

## Alasan
- **Retensi 25 tahun dan 26 Puskesmas.** PostgreSQL mendukung partisi tabel deklaratif (`audit_logs`, `encounters`, `outbox_jobs`) sehingga data lama tetap cepat diakses dan mudah diarsipkan per periode.
- **Integritas data klinis.** Transaksi penuh, kunci baris (`SELECT ... FOR UPDATE`) untuk stok FEFO dan nomor antrean/kuitansi, serta batasan (constraint) yang memaksa aturan data.
- **Data FHIR.** Tipe `jsonb` menyimpan payload SATUSEHAT apa adanya, dengan indeks.
- **Pencarian pasien.** Ekstensi `pg_trgm` dan `tsvector` untuk pencarian cepat.
- **Biaya dan lisensi.** Sumber terbuka (lisensi PostgreSQL, mirip BSD), tanpa biaya lisensi, cocok untuk instansi pemerintah. Banyak penyedia hosting dan tenaga ahli.
- **Keandalan.** Pemulihan sampai titik waktu tertentu (WAL archiving) dan replikasi bawaan.

## Alternatif yang dipertimbangkan
| Pilihan | Kelebihan | Mengapa tidak dipilih untuk server pusat |
|---|---|---|
| MySQL/MariaDB | Umum dipakai | Partisi dan constraint lebih terbatas, tidak sesuai AGENTS |
| SQLite | Tanpa server | Satu penulis pada satu waktu, tidak cocok untuk 26 Puskesmas serentak. Tetap dipakai hanya untuk agen offline `e-Pustu` |
| Basis data dokumen (MongoDB) | Fleksibel | Data klinis sangat relasional dan perlu transaksi, lisensi lebih rumit |

## Konsekuensi
- Dinkes perlu menyediakan satu server (fisik atau VM) dengan Linux dan disk SSD. Ukuran awal (perkiraan, diukur ulang saat uji beban): 4 vCPU, 16 GB RAM, SSD 500 GB, ditambah ruang terpisah untuk cadangan.
- Wajib ada cadangan harian, arsip WAL, dan **uji pemulihan bulanan** (PRD Bagian 7 dan AGENTS Bagian 6).
- Data pasien tidak boleh ada di mesin pengembang atau CI; hanya data dummy.
- Penghalang pengembangan saat ini: lingkungan pembuatan tidak bisa mengunduh modul Go dan tidak punya PostgreSQL. Verifikasi memakai CI GitHub (layanan PostgreSQL di dalam workflow) lebih dulu.
