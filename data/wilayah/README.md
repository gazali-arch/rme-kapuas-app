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
- `penduduk-desa.csv`: penduduk laki-laki dan perempuan per desa/kelurahan per tahun 2027–2030 menurut
  KMK HK.01.07/MENKES/920/2025 (proyeksi Pusdatin; 231 desa definitif, 443.276 jiwa tahun 2027). Dua desa
  non-definitif berpenduduk 0 di Kec. Dadahup (Sri Mulya/F2 dan Sumber Makmur/F5) dilewati. Nama desa di KMK yang
  berbeda ejaan (mis. Sakalagun, Sei Hanyu, Menteng Raya/G3) dicocokkan ke kode desa di `wilayah-kerja.csv`.
  Sumber: `rme-kapuas-referensi/master-data/sasaran/`. Juga dimuat ke database lewat migrasi `00008`.
