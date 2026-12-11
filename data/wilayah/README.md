# Data wilayah

- `kecamatan.geojson`, `desa.geojson`, `pulau.geojson`, `konteks.geojson`: batas wilayah (lihat `docs/prototipe.md`).
- `wilayah-kerja.csv`: 231 desa/kelurahan ke 26 Puskesmas.
- `puskesmas.csv`: profil Puskesmas (KMK 1206/2026 dan database Puskesmas).
- `sarana-desa.csv`: jumlah sarana per desa untuk tooltip peta. Kolom `pustu`, `poskesdes`, `polindes` berasal dari
  Keputusan Bupati Kapuas 22/DINKES/000/XII.2026 (UPKDK, 295 unit; lihat `rme-kapuas-referensi/master-data/sarana/`).
  Kolom `posyandu`, `sd`, `smp`, `sma` **masih kosong** (tooltip menampilkan "belum ada data") sampai data resmi tersedia
  (sekolah: ekspor Excel dari data Kemendikdasmen; Posyandu: data Dinkes). Kosong berarti belum ada data, bukan nol.
  Kolom `status` memuat nama sumber. Kode desa sama dengan `wilayah-kerja.csv`.
