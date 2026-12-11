# Data wilayah

- `kecamatan.geojson`, `desa.geojson`, `pulau.geojson`, `konteks.geojson`: batas wilayah (lihat `docs/prototipe.md`).
- `wilayah-kerja.csv`: 231 desa/kelurahan ke 26 Puskesmas.
- `puskesmas.csv`: profil Puskesmas (KMK 1206/2026 dan database Puskesmas).
- `sarana-desa.csv`: jumlah sarana per desa untuk tooltip peta. **Seluruh angka saat ini DATA CONTOH** (kolom `status` = `contoh`),
  dibangkitkan acak tetap hanya untuk menguji tampilan. Ganti dengan data resmi, lalu ubah `status` menjadi nama sumber.
  Kolom: `kode_desa` (sama dengan `wilayah-kerja.csv`), `pustu`, `puskesdes` (termasuk Polindes/Poskesdes), `posyandu`, `sd`, `smp`, `sma`.
  Sumber yang lazim: Dapodik/Kemendikdasmen (sekolah), data Dinkes (Pustu, Puskesdes, Posyandu).
