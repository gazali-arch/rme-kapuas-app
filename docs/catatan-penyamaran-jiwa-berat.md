# Catatan penyamaran jiwa berat (ODGJ berat)

Bagian dari keputusan pemilik: data HIV, TB, dan jiwa berat disamarkan (2-3 karakter awal) untuk Admin, Kapus, dan
Dinkes. Lihat `docs/catatan-penyamaran-sensitif.md`. Dokumen ini khusus jiwa berat.

## Yang dikerjakan
- `data/klinis/jiwa-berat-kode.csv` (versi 2026.2; kolom `versi,kode,uraian,sumber,status`). Hanya baris berstatus
  `sumber` yang aktif. Isi: blok psikotik ICD-10 PPDGJ-III, yaitu F20 (skizofrenia), F21 (skizotipal), F22 (waham
  menetap), F23 (psikotik akut dan sementara), F24 (waham induksi), F25 (skizoafektif), F28 (psikotik non-organik
  lainnya), dan F29 (psikotik non-organik YTT), beserta turunan yang tertulis di PPDGJ-III. Ditambah atas keputusan
  Zali (26 Desember 2026): F31 (bipolar, seluruh F31.x) dan gangguan mood dengan gejala psikotik: F30.2 (mania), F32.3
  dan F33.3 (depresi berat). F30.2 adalah perluasan saya dari keputusan itu (pasangan manik dari F32.3/F33.3); hapus
  barisnya di CSV bila tidak dikehendaki.
- `laporan.DxJiwaBerat(dx)` (`internal/modules/laporan/sensitif.go`) mencocokkan kode diagnosis dengan kode di CSV:
  sama persis, atau turunan bertitik (F20 mencakup F20.x). Kode tanpa titik yang lebih panjang (F200, F230) tidak
  cocok, sama seperti `DxHIV`. Huruf kecil dan spasi tepi diabaikan.
- `DxSensitif` = TB atau HIV atau jiwa berat. F15, F19, kunjungan rumah (`kunjunganSensitif`, `tandaiRiwayatSensitif`),
  dan penahanan diagnosis sensitif pada kiriman SATUSEHAT rawat inap memperlakukan jiwa berat seperti HIV dan TB.
- Berkas dibaca dari aset tertanam sekali per proses. Bila gagal dibaca, dipakai cadangan (F20-F25, F28, F29, F31,
  F30.2, F32.3, F33.3), dan galatnya dicatat di log. Tes memeriksa cadangan selaras dengan CSV.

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

## Padanan dengan sumber yang lebih baru
PPDGJ-III adalah edisi 1993 (Maslim 2013 mencetak ulang). Sebagai pembanding, daftar dicocokkan dengan **ICD-10 versi
2010 e-klaim Kemenkes** (`master-data/terminologi/icd/icd10-eklaim.xlsx` di repo referensi; di aplikasi
`data/terminologi/icd10.csv`, kolom VERSION `ICD10_2010`; 18.542 kode) yang dipakai untuk klaim:
- Blok F20-F29 di e-klaim memuat **31 kode, sama persis** dengan daftar PPDGJ-III di CSV: F20, F20.0-F20.6, F20.8,
  F20.9, F21, F22, F22.0/.8/.9, F23, F23.0-F23.3, F23.8, F23.9, F24, F25, F25.0-F25.2, F25.8, F25.9, F28, F29.
  Tidak ada kode yang kurang atau berlebih. F26 dan F27 tidak ada di keduanya.
- F30.2, F31 dan F31.0-F31.9, F32.3, F33.3 juga ada di e-klaim dengan judul Inggris yang sesuai ("with psychotic symptoms").
- **Belum terverifikasi:** ICD-10 versi WHO 2019 dan ICD-11 tidak dapat diambil dari sandbox (situs WHO menolak akses,
  HTTP 403, 25 Desember 2026). Daftar dari ingatan tidak dipakai. Bila ingin dicocokkan, unggah paket ClaML atau PDF
  ICD-10 2019 ke repo referensi. ICD-11 (6A20 dst.) hanya rujukan; Indonesia memakai ICD-10.

## Yang tidak tercakup (sengaja)
- Depresi tanpa gejala psikotik (F32.0-F32.2, F33.0-F33.2), hipomania (F30.0) dan mania tanpa psikotik (F30.1), F41.x
  (cemas), F10.x (napza), F60.x (kepribadian), F70.x, F90.x: tidak disamarkan.
- Gangguan mental organik dengan gejala psikotik (mis. F06.2) tidak tercakup.
- Diagnosis rawat inap pada laporan F15/F19 tidak dibaca (sama seperti HIV/TB); penahanan SATUSEHAT rawat inap memakai `DxSensitif`.
- Catatan: "F20.0 Skizofrenia YTT" pada KMK 1936/2022 adalah F20.9 menurut PPDGJ-III dan ICD-10 2010; kini tercatat.

## Dampak
Menyamarkan lebih banyak diagnosis daripada daftar sempit F20 saja. Bagi dokter dan perawat tampilan tidak berubah.
Kiriman diagnosis rawat inap ke SATUSEHAT menahan F20-F29 seperti HIV/TB (keputusan lama butir 6: sensitif ditahan).

## Pertanyaan untuk Zali
1. Dijawab Zali 26 Desember 2026: blok F20-F29 disetujui sebagai ODGJ berat; F31 dan depresi berat dengan gejala psikotik
   disamarkan.
2. Perlu konfirmasi dokter Dinkes: F30.2 (mania dengan gejala psikotik) ikut disamarkan (usulan saya); gangguan mental organik
   psikotik (F06.x) tidak.

## Pengujian
`internal/modules/laporan/jiwa_berat_test.go`: semua kode di CSV tersamar (termasuk F21-F25, F28, F29); F10.2, F30.0,
F30.1, F32.0-F32.2, F33.0, F33.2, F41.1, F60.3, F90.0, F26, F27 tidak; F30.2, F31.x, F32.3, F33.3 tersamar; F200, F230 tidak cocok; F15 untuk Dinkes/Kapus/Admin tersamar dan
dokter/perawat/bidan lengkap (F20.0, F23.0, F25.9); F19 dan riwayat kunjungan rumah; cadangan selaras CSV.
