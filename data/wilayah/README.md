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
- `sasaran-desa.csv` dan `sasaran-kelompok.csv`: sasaran program per desa/kelurahan per tahun 2027–2030 menurut KMK
  HK.01.07/MENKES/920/2025 (berkas "Target Penduduk Pusdatin 2027-2030.xlsx", lembar 2027–2030, di
  `rme-kapuas-referensi/master-data/sasaran/`). `sasaran-kelompok.csv` mendaftar 59 kelompok (kode, nama sesuai KMK,
  `rincian`: `lpj` = laki-laki, perempuan, jumlah; `jml` = hanya jumlah, mis. ibu hamil dan wanita usia subur).
  `sasaran-desa.csv` berbentuk panjang: `kode_desa, tahun, kelompok, laki_laki, perempuan, jumlah` (231 desa × 4 tahun ×
  59 kelompok). Desa dicocokkan ke `wilayah-kerja.csv` menurut nama dan jumlah penduduk laki-laki/perempuan yang sama
  dengan `penduduk-desa.csv` (dua desa non-definitif berpenduduk 0 dilewati). Angka dibaca apa adanya dari KMK per desa;
  aplikasi tidak menghitung ulang sasaran. Jumlah semua desa tidak persis sama dengan baris 3 (target tingkat kabupaten)
  pada berkas sumber, karena kedua angka dibulatkan secara terpisah oleh sumber. Tahun 2026 belum ada di berkas.
  Belum dimuat ke database (menyusul bersama server).
- `upkdk.csv`, `posyandu.csv`, `sekolah.csv`, `jenjang-sekolah.csv`: master sarana per desa (Pustu/Poskesdes/Polindes,
  Posyandu, sekolah) dengan id stabil dan `kode_desa`. Sumber dan cara pencocokan di `docs/catatan-selisih-pmk31.md` bagian
  Master sarana. `sarana-desa.csv` (jumlah untuk tooltip peta) tetap ada untuk portal publik.
- `fasyankes-kecamatan.csv`: jumlah rumah sakit, rumah bersalin, Puskesmas, dokter, paramedis, apotek, apoteker, penyehat tradisional, dan toko obat tradisional per kecamatan, tahun 2026, dari surat Dinas Kesehatan Kab. Kapuas tanggal 16 Desember 2026 (`rme-kapuas-referensi`, berkas "Permintaan data kesehatan Polres.xlsx"). Baris `RSUD` memuat tenaga RSUD dr. H. Soemarno Sostroadmodjo yang dihitung terpisah dari kecamatan. Hanya angka agregat; daftar nama dan alamat apotek tidak dimasukkan. Belum diverifikasi (mis. 51 rumah bersalin di Selat perlu dicek Dinkes).

