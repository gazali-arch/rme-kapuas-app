# Catatan kualitas data individu

Sumber: Petunjuk Teknis Peningkatan Kualitas Data Bidang Kesehatan (Pusdatin), berkas
`rme-kapuas-referensi/172248141466aafb0645ec63.56962287.pdf`, Bab II "Penilaian Kualitas Data Individu" dan Tabel 2.1.

## Yang dibuat

- Halaman **Laporan, Kualitas data** (`/rme/laporan/kualitas-data`, izin laporan) per bulan. Yang dinilai adalah setiap
  individu yang mendapat layanan di Puskesmas pada bulan itu: kunjungan (gedung, Pustu/UPKDK) dan catatan e-Posyandu.
- Empat dimensi data individu menurut juknis, dihitung per individu lalu dirata-rata (seperti contoh studi kasus):
  - **Keunikan**: individu yang variabel uniknya (NIK, No. BPJS) tidak dimiliki catatan individu lain.
  - **Kelengkapan**: variabel identitas wajib yang terisi: nama, NIK, tanggal lahir, jenis kelamin, alamat,
    desa/kelurahan. Untuk individu tanpa NIK, data ibu kandung/wali dihitung sebagai pengganti NIK (ASIK 3.5.0).
  - **Akurasi**: variabel terisi yang sesuai format: NIK dan NIK ibu 16 angka, No. BPJS 13 angka, telepon, jenis
    kelamin L/P, tanggal lahir tidak di masa depan dan umur paling tinggi 130 tahun.
  - **Validitas** (logic): tanggal layanan tidak mendahului tanggal lahir (contoh juknis program gizi dan TB), dan
    pengukuran balita e-Posyandu hanya untuk umur di bawah 5 tahun (contoh juknis program gizi).
- Kategori Tabel 2.1 untuk data individu: ≥ 90% Baik, 80–89% Sedang, < 80% Kurang (`data/laporan/kualitas-data.csv`).
- Daftar **Perlu diperbaiki** memakai No. RM saja (tanpa nama/NIK); tautan ke Master pasien hanya untuk peran yang
  berizin identitas.

## Perlu konfirmasi

1. Tabel 2.1 menuliskan kategori pada baris Kelengkapan, dengan Keunikan, Akurasi, dan Validitas di baris berikutnya
   tanpa angka sendiri; aplikasi memakai kategori yang sama untuk keempat dimensi.
2. Kecocokan NIK dengan tanggal lahir dan jenis kelamin (digit tanggal lahir pada NIK) belum diperiksa karena
   ketentuan struktur NIK tidak ada di referensi.
3. Penilaian kualitas data agregat (kelengkapan laporan, konsistensi, outlier, rasio verifikasi) belum dibuat.
