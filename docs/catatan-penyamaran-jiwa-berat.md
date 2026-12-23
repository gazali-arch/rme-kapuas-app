# Catatan penyamaran jiwa berat (ODGJ berat)

Bagian dari keputusan pemilik: data HIV, TB, dan jiwa berat disamarkan (2-3 karakter awal) untuk Admin, Kapus, dan
Dinkes. Lihat `docs/catatan-penyamaran-sensitif.md`. Dokumen ini khusus jiwa berat.

## Yang dikerjakan
- `data/klinis/jiwa-berat-kode.csv` (versi 2026.1; kolom `versi,kode,uraian,sumber,status`). Hanya baris berstatus
  `sumber` yang aktif. Isi saat ini: F20 dan F20.0 sampai F20.6.
- `laporan.DxJiwaBerat(dx)` (`internal/modules/laporan/sensitif.go`) mencocokkan kode diagnosis dengan kode di CSV:
  sama persis, atau turunan bertitik (F20 mencakup F20.0, F20.9, dst.). Kode tanpa titik yang lebih panjang (F200)
  tidak cocok, sama seperti `DxHIV`. Huruf kecil dan spasi tepi diabaikan.
- `DxSensitif` kini = TB atau HIV atau jiwa berat. Maka F15, F19, dan kunjungan rumah (`kunjunganSensitif`,
  `tandaiRiwayatSensitif`) memperlakukan jiwa berat seperti HIV dan TB. Daftar HIV dan TB tidak diubah.
- Berkas dibaca dari aset tertanam (`rmekapuas.Assets`) sekali per proses. Bila gagal dibaca, dipakai cadangan `F20`
  agar penyamaran tidak terbuka diam-diam.

## Sumber yang dipakai
- Permenkes 6/2024, SPM huruf j (`ref-teks/permenkes-6-tahun-2024.txt`, sekitar baris 6446-6570): ODGJ berat adalah
  pelayanan bagi "psikotik akut dan Skizofrenia". Tidak ada daftar kode ICD-10.
- KMK HK.01.07/MENKES/1936/2022 (perubahan PPK FKTP), bagian "Gangguan Skizofrenia Tanpa Penyulit" (ICPC-2 P72),
  baris sekitar 7776-7785 teks hasil ekstraksi:
  `F20. Skizofrenia`, `F20.0 Skizofrenia paranoid`, `F20.1 ... hebefrenik`, `F20.2 ... katatonik`,
  `F20.3 ... tak terinci`, `F20.4 Depresi pasca skizofrenia`, `F20.5 ... residual`, `F20.6 ... simpleks`.
  Teks itu menyebut skizofrenia "gangguan jiwa berat".

## Yang belum tercakup (PERLU KONFIRMASI)
Tidak dimasukkan ke CSV sebagai aktif karena tidak tertulis sebagai daftar jiwa berat di sumber mana pun.
- **Psikotik akut (mis. F23.x)**: disebut di Permenkes 6/2024 tanpa kode. Kode F23 tidak ada di repo referensi dan
  tidak dikarang. F23.0 diuji sebagai tidak tersamar.
- **F20.9 (Skizofrenia YTT)**: KMK 1936/2022 baris sekitar 7785 menulis `F20.0 Skizofrenia YTT`, kode F20.0 ganda
  (paranoid dan YTT). Kemungkinan salah ketik untuk F20.9, tetapi tidak ditebak. Catatan: karena F20 sudah aktif,
  diagnosis F20.9 tetap ikut tersamar lewat induk F20. Konfirmasi hanya menentukan apakah barisnya dicatat sendiri.
  Lembar kerja `master-data/konsil/lembar-kerja-pemetaan-icd10.csv` memetakan "Skizofrenia" ke F20.9 untuk e-klaim;
  itu pemetaan klaim, bukan definisi ODGJ berat.
- **F29 (psikosis nonorganik YTT)**: lembar kerja yang sama memetakan "Gangguan psikotik" ke F29 untuk e-klaim. Bukan
  daftar ODGJ berat. PPK 1186/2022 (baris sekitar 16376) hanya menulis `ICD-10 PC: F20 Chronic Psychotic Disorder`.
- **F25 (skizoafektif)**: tidak ada di sumber.
- **F31 (bipolar)**: KMK 1936/2022 baris sekitar 7239 menyebut `F31` hanya sebagai kemungkinan diagnosis pada alur
  skrining depresi (riwayat episode manik), bukan sebagai daftar jiwa berat.
- Gangguan lain (F32.x depresi, F41.x cemas) tidak tercakup; diuji sebagai tidak tersamar.
- Diagnosis rawat inap tidak dibaca (sama seperti HIV/TB).

## Pertanyaan untuk Zali
File peraturan daftar kode jiwa berat yang Anda unggah tidak ditemukan di repo referensi; mohon nama/jalur berkas.
Setelah daftarnya ada, kode tambahan cukup ditambahkan sebagai baris `status=sumber` di
`data/klinis/jiwa-berat-kode.csv` (naikkan `versi`), tanpa ubah kode Go.

## Pengujian
`internal/modules/laporan/jiwa_berat_test.go`: kode F20 dan F20.0-F20.6 tersamar; F32.0, F41.1, F23.0, F29, F25, F31
tidak; F200 tidak cocok; F15 dan F19 untuk Dinkes/Kapus/Admin tersamar sedangkan dokter/perawat/bidan lengkap;
riwayat kunjungan rumah ditandai sensitif.
