# Data wilayah

- `kecamatan.geojson`, `desa.geojson`, `pulau.geojson`, `konteks.geojson`: batas wilayah (lihat `docs/prototipe.md`).
- `wilayah-kerja.csv`: 231 desa/kelurahan ke 26 Puskesmas.
- `puskesmas.csv`: profil Puskesmas (KMK 1206/2026 dan database Puskesmas).
- `sarana-desa.csv`: jumlah sarana per desa untuk tooltip peta. Kolom `pustu`, `poskesdes`, `polindes` berasal dari
  Keputusan Bupati Kapuas 22/DINKES/000/XII.2026 (UPKDK, 295 unit; lihat `rme-kapuas-referensi/master-data/sarana/`).
  Kolom `posyandu` dari data Posyandu per Puskesmas 2026 (299 Posyandu di 168 desa; nilai 0 dianggap belum tercatat).
  Kolom `sd`, `smp`, `sma` (SMA/MA/SMK digabung) dari daftar sekolah 2026-11, **hanya untuk 5 kecamatan** yang jumlahnya
  cocok dengan ringkasan PDF (Dadahup, Kapuas Hilir, Kapuas Kuala, Pulau Petak, Timpah); kecamatan lain dikosongkan sampai
  ekspor Excel lengkap tersedia. Kosong berarti belum ada data, bukan nol.
  Kolom `status` memuat nama sumber. Kode desa sama dengan `wilayah-kerja.csv`.
