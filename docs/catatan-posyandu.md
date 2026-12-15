# Catatan e-Posyandu tahap 1

Rujukan: PRD 3.3, AGENTS 3.2 (batas pandang `kader_posyandu`), 7.3 (`client_mutation_id`), 11.5–11.8.

## Yang sudah ada

- **Akun kader.** Satu akun per kader, peran `kader_posyandu`, ditugaskan Admin Puskesmas ke **satu Posyandu**
  (kolom baru `user_roles.posyandu_id`, migrasi 00025) di menu Admin, Akun dan peran. Akun contoh: `kader1` di
  Posyandu Anggrek, Desa Pulau Kaladan (Puskesmas Mantangai). Masuk lewat **Masuk Petugas, e-Posyandu**.
- **Izin.** Kader hanya memegang izin e-Posyandu dan pengaturan akun sendiri. Tidak ada izin pemeriksaan, identitas
  lengkap, loket, Pustu, apotek, lab, atau laporan. Peran lain tidak dapat membuka `/rme/posyandu`.
- **Beranda kader** (`/rme/posyandu`, tampilan HP `mobile_offline.html`): empat tombol besar (Balita, Ibu hamil,
  Remaja, Pra-lansia dan lansia), cari sasaran (nama + tanggal lahir di desa Posyandu, atau NIK/No. RM), daftar
  tercatat hari ini, dan tombol unduh cadangan.
- **Sasaran** yang dapat dicari dan dicatat kader dibatasi warga desa wilayah kerja Puskesmasnya. Sasaran baru masuk
  ke data pasien Puskesmas (formulir dan validasi sama dengan Loket dan Pustu).
- **Pencatatan** per kelompok memakai isian dari `data/posyandu/isian.csv`. Formulir membawa `client_mutation_id`;
  kiriman ulang tidak menggandakan catatan. Catatan tidak dapat diubah atau dihapus (pemicu basis data).
- **Hasil untuk kader**: "Normal" atau "Perlu dirujuk ke nakes" untuk tekanan darah, IMT, lingkar perut, dan LILA;
  nama kategori status gizi untuk balita dan remaja. Saran tindak lanjut klinis diganti "Rujuk ke nakes
  (Pustu/Puskesmas)". Nama program sensitif dan diagnosis tidak ditampilkan (uji otomatis memeriksanya).
- **Perubahan berat badan** dibanding penimbangan sebelumnya ditampilkan sebagai angka saja.
- **Cadangan** catatan hari ini (`.json`, tanpa NIK). Setiap unduhan dicatat di audit log (`EXPORT_DATA`).
- **Rekap Posyandu** untuk Puskesmas induk (menu Laporan, Rekap Posyandu): jumlah catatan per kelompok, sasaran
  berbeda, dan yang perlu dirujuk, per Posyandu per bulan. Posyandu tanpa catatan tetap tampil dengan angka 0.

## Perlu konfirmasi

1. **Naik/tidak naik berat badan (N/T)** belum dinilai karena tabel kenaikan berat badan minimal (KBM) belum ada di
   data aplikasi. Mohon tabel KBM resmi yang dipakai (Buku KIA 2024 atau Permenkes 2/2020).
2. **Ambang LILA**: ibu hamil < 23,5 cm dan balita 6–59 bulan < 11,5 cm diambil dari definisi operasional e-PKP
   Klaster 2. Perlu dicocokkan dengan Buku KIA 2024.
3. **Tekanan darah ibu hamil** sementara memakai ambang dewasa CKG (prehipertensi mulai 130/85 sudah dirujuk). Perlu
   ambang khusus kehamilan bila berbeda.
4. **Rentang umur kelompok**: remaja 10–18 tahun, pra-lansia mulai 45 tahun, ibu hamil 10–54 tahun (pagar salah
   pilih). Kelompok usia dewasa 19–44 tahun belum dibuat.
5. **Daftar isian** per kelompok disusun dari kegiatan meja Posyandu yang umum. Perlu format pencatatan Posyandu ILP
   resmi yang dipakai Dinkes Kapuas (termasuk imunisasi, KB, dan skrining lain yang dicatat kader).
6. **Satu Posyandu per kader.** Bila satu kader bertugas di dua Posyandu, perlu dua penugasan; belum didukung.
7. **Sasaran dari luar wilayah kerja** (mis. tamu dari desa Puskesmas lain) belum dapat dicatat kader.

## Belum dikerjakan (tahap berikutnya)

- Mode tanpa sinyal (PWA + IndexedDB, sinkron dengan `client_mutation_id` yang sama).
- Impor BNBA dan template Excel, timbangan Bluetooth, daftar kunjungan rumah dari PWS (AGENTS 11.7–11.8).
- Pemetaan sasaran ke Posyandu (wilayah binaan RT/dusun) dan PWS sampai tingkat Posyandu (AGENTS 11.1, 11.5).
