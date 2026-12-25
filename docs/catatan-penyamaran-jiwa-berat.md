# Catatan penyamaran jiwa berat (ODGJ berat)

Bagian dari keputusan pemilik: data HIV, TB, dan jiwa berat disamarkan (2-3 karakter awal) untuk Admin, Kapus, dan
Dinkes. Lihat `docs/catatan-penyamaran-sensitif.md`. Dokumen ini khusus jiwa berat.

## Yang dikerjakan
- `data/klinis/jiwa-berat-kode.csv` (versi 2026.2; kolom `versi,kode,uraian,sumber,status`). Hanya baris berstatus
  `sumber` yang aktif. Isi: blok psikotik ICD-10 PPDGJ-III, yaitu F20 (skizofrenia), F21 (skizotipal), F22 (waham
  menetap), F23 (psikotik akut dan sementara), F24 (waham terinduksi), F25 (skizoafektif), F28 (psikotik non-organik
  lainnya), dan F29 (psikotik non-organik YTT), beserta turunan yang tertulis di PPDGJ-III.
- `laporan.DxJiwaBerat(dx)` (`internal/modules/laporan/sensitif.go`) mencocokkan kode diagnosis dengan kode di CSV:
  sama persis, atau turunan bertitik (F20 mencakup F20.x). Kode tanpa titik yang lebih panjang (F200, F230) tidak
  cocok, sama seperti `DxHIV`. Huruf kecil dan spasi tepi diabaikan.
- `DxSensitif` = TB atau HIV atau jiwa berat. F15, F19, kunjungan rumah (`kunjunganSensitif`, `tandaiRiwayatSensitif`),
  dan penahanan diagnosis sensitif pada kiriman SATUSEHAT rawat inap memperlakukan jiwa berat seperti HIV dan TB.
- Berkas dibaca dari aset tertanam sekali per proses. Bila gagal dibaca, dipakai cadangan F20-F25, F28, F29, dan
  galatnya dicatat di log. Tes memeriksa cadangan selaras dengan CSV.

## Sumber (repo referensi `gazali-arch/rme-kapuas-referensi`)
1. **Definisi ODGJ berat di sistem pelaporan Puskesmas:** Permenkes 31/2019, tata cara pengisian Formulir 11 (LB1 kesakitan)
   no. 7 "Gangguan Psikotik (ODGJ berat)" (`regulasi/permenkes-31-2019-tata-cara-pengisian.md`, baris 1889; juga
   `data/laporan/formulir-11.csv` baris 139, ICD `F20#`). Termasuk di dalamnya: skizofrenia, gangguan skizotipal,
   gangguan waham menetap, gangguan psikotik akut dan sementara, gangguan waham induksi, gangguan skizoafektif,
   gangguan psikotik non-organik lainnya maupun yang tidak tergolongkan.
2. **Kode tiap kelompok:** PPDGJ-III lewat Buku Saku Diagnosis Gangguan Jiwa, Rusdi Maslim 2013
   (`juknis/kesehatan-jiwa/buku-saku-diagnosis-gangguan-jiwa-ppdgj-iii-dsm5-maslim-2013.pdf`; teks hasil ekstraksi
   kadang kacau, F28 terbaca dari baris F28,F29 pada daftar isi): F20.0-F20.6, F20.8, F20.9; F21; F22, F22.0, F22.8,
   F22.9; F23.0-F23.3, F23.8, F23.9; F24; F25.0-F25.2, F25.8, F25.9; F28; F29. F26 dan F27 tidak ada di PPDGJ-III.
3. **Definisi SPM:** Permenkes 6/2024 SPM huruf j: pelayanan bagi ODGJ berat, "psikotik akut dan Skizofrenia"
   (`regulasi/permenkes-6-tahun-2024.pdf`). Tanpa daftar kode.
4. **Skizofrenia = gangguan jiwa berat:** KMK HK.02.02/MENKES/73/2015 PNPK Jiwa, bagian E; KMK HK.01.07/MENKES/1936/2022
   (F20, F20.0-F20.6).
Pemetaan nama kelompok ke kode adalah penafsiran saya dari butir 1 dan 2 (nama kelompok PMK 31/2019 persis nama
blok F20-F29 di PPDGJ-III). **Perlu konfirmasi dokter pemilik.** Berkas "PPDGJ-III lengkap" (425 halaman) berupa
pindaian tanpa teks, belum dapat dikutip; perlu OCR.

## Yang tidak tercakup (sengaja)
- F31 (bipolar), F32.x (depresi, termasuk berat dengan gejala psikotik), F30 (manik), F41.x (cemas), F10.x (napza),
  F60.x (kepribadian), F70.x, F90.x: tidak disebut PMK 31/2019 no. 7. Bila dokter menghendaki disamarkan, tambahkan
  sebagai baris di CSV (naikkan `versi`) tanpa ubah kode Go.
- Diagnosis rawat inap pada laporan F15/F19 tidak dibaca (sama seperti HIV/TB); penahanan SATUSEHAT rawat inap memakai `DxSensitif`.
- Catatan: "F20.0 Skizofrenia YTT" pada KMK 1936/2022 adalah F20.9 menurut PPDGJ-III; kini tercatat.

## Dampak
Menyamarkan lebih banyak diagnosis daripada daftar sempit F20 saja. Bagi dokter dan perawat tampilan tidak berubah.
Kiriman diagnosis rawat inap ke SATUSEHAT menahan F20-F29 seperti HIV/TB (keputusan lama butir 6: sensitif ditahan).

## Pertanyaan untuk Zali
1. Apakah dokter Dinkes menyetujui seluruh blok F20-F29 (kecuali F26/F27 yang tidak ada) sebagai ODGJ berat?
2. Perlukah F31 (bipolar) atau depresi berat dengan gejala psikotik ikut disamarkan? Tidak disebut di sumber.

## Pengujian
`internal/modules/laporan/jiwa_berat_test.go`: semua kode di CSV tersamar (termasuk F21-F25, F28, F29); F10.2, F30.1,
F31.0, F32.0, F41.1, F60.3, F90.0, F26, F27 tidak; F200, F230 tidak cocok; F15 untuk Dinkes/Kapus/Admin tersamar dan
dokter/perawat/bidan lengkap (F20.0, F23.0, F25.9); F19 dan riwayat kunjungan rumah; cadangan selaras CSV.
