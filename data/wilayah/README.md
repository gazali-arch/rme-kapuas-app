# Data wilayah

- `kecamatan.geojson`, `desa.geojson`, `pulau.geojson`, `konteks.geojson`: batas wilayah (lihat `docs/prototipe.md`).
- `wilayah-kerja.csv`: 231 desa/kelurahan ke 26 Puskesmas.
- `puskesmas.csv`: profil Puskesmas (KMK 1206/2026 dan database Puskesmas).
- `sarana-desa.csv`: jumlah sarana per desa untuk tooltip peta. Kolom `pustu`, `poskesdes`, `polindes` berasal dari
  Keputusan Bupati Kapuas 22/DINKES/000/XII.2026 (UPKDK, 295 unit; lihat `rme-kapuas-referensi/master-data/sarana/`).
  Kolom `posyandu` dari data Posyandu 2026 (398 Posyandu di 219 desa; kosong berarti belum tercatat).
  Kolom `sd`, `smp`, `sma` (SD/MI, SMP/MTs, SMA/MA/SMK) dari daftar sekolah 2026-11 (741 sekolah terpetakan ke desa).
  PAUD, kesetaraan, kursus, dan pesantren tidak dihitung. Rincian dan daftar yang masih perlu diperbaiki ada di
  `rme-kapuas-referensi/master-data/sarana/README.md`.
  Kolom `status` memuat nama sumber. Kode desa sama dengan `wilayah-kerja.csv`.
