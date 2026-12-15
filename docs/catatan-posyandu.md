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

## Tahap 2: mode tanpa sinyal

- Halaman **Catat tanpa sinyal** (`/rme/posyandu/luring`). Service worker (`/rme/posyandu/sw.js`) menyimpan kerangka
  halaman dan berkas statis saja, sehingga halaman tetap terbuka tanpa sinyal.
- **Daftar sasaran di HP** (IndexedDB): warga desa Posyandu ditambah sasaran yang pernah dicatat di Posyandu ini
  (13 bulan). Kolom minimum: ID, nama, jenis kelamin, umur, kelompok yang cocok. Tanpa NIK, alamat, telepon, No. BPJS,
  riwayat, atau diagnosis. Kedaluwarsa 7 hari; setiap unduhan dicatat di audit log (`EXPORT_DATA`). Saat kader menekan
  Keluar, daftar sasaran dihapus dari HP.
- **Antrean catatan di HP**: setiap catatan membawa `client_mutation_id` (UUID) dan waktu pencatatan. Dikirim otomatis
  saat sinyal kembali (atau tombol Kirim sekarang) ke `/rme/posyandu/sinkron`, paling banyak 100 per kiriman. Server
  memeriksa ulang semuanya (sasaran, kelompok menurut umur pada tanggal pencatatan, isian) dan menilai hasilnya;
  peramban tidak menghitung penilaian. Kiriman ulang tidak menggandakan catatan. Catatan yang ditolak tetap di HP
  dengan alasannya sampai kader menghapusnya.
- Antrean hanya dikirim atas nama akun yang mencatatnya (bila HP dipakai bergantian, catatan kader lain menunggu
  kader itu masuk).
- Catatan dari hari sebelumnya dicatat di audit log sebagai `BACKDATE_ENTRY`.
- Peringatan batas diam sesi tidak dipasang di halaman tanpa sinyal; sesi server tetap berakhir 30 menit tanpa
  aktivitas, dan pengiriman antrean meminta masuk kembali bila perlu (antrean tidak hilang).

## Tahap 3: daftar kunjungan rumah

- Halaman **Kunjungan rumah** (`/rme/posyandu/kunjungan`), juga ikut di daftar yang diunduh untuk mode tanpa sinyal
  (hanya dibaca). Isinya **nama, alamat (jalan dan desa), dan tindakan generik** saja (AGENTS 11.7):
  - `KR-RUJUK` "Ingatkan datang ke Pustu atau Puskesmas": catatan terakhir sasaran di Posyandu ini perlu dirujuk
    (dalam 60 hari) dan sasaran belum tercatat mendaftar di Puskesmas induk atau jejaringnya sejak itu. Yang dipakai
    hanya ada/tidaknya pendaftaran, bukan isi pemeriksaan.
  - `KR-AJAK` "Ajak datang ke Posyandu bulan ini": catatan terakhir sasaran ada di bulan lalu, belum ada bulan ini.
- Daftar disusun dari catatan e-Posyandu saja, bukan dari rekam medis, sehingga tidak ada diagnosis atau program
  sensitif yang dapat tersimpulkan. Setiap pembukaan daftar tercatat di audit log.
- Kader mencatat hasil kunjungan (data/posyandu/kunjungan.csv): "Ditemui, sudah disampaikan" dan "Pindah" menutup
  tindak lanjut; "Tidak ditemui" tetap di daftar dengan tanggal kunjungan terakhir. Tabel baru
  `posyandu_kunjungan_rumah` (migrasi 00026), insert-only, `client_mutation_id` unik.

## Tahap 4: impor Excel hasil kegiatan

- Halaman **Impor dari Excel** (`/rme/posyandu/impor`). Template resmi aplikasi per kelompok
  (`/rme/posyandu/impor/templat/{KELOMPOK}.xlsx`): lembar Data (judul kolom, kolom bertipe teks) dan lembar Petunjuk.
  Kolom: NIK atau No. RM, Nama (untuk pengecekan), Tanggal kegiatan, lalu isian kelompok dari `data/posyandu/isian.csv`.
- Memakai `internal/platform/impor`: batas 5 MB, cek magic bytes OOXML, berkas sementara dihapus setelah dibaca,
  pratinjau dry-run **Hijau/Kuning/Merah** sebelum menyimpan, audit `IMPORT_EXCEL` dengan nama berkas dan sumber
  `excel_import` (AGENTS 3.10).
- Merah: sasaran tidak ditemukan di wilayah kerja, tanggal tidak sah/di masa depan/lebih dari 92 hari, kelompok tidak
  cocok umur, isian tidak sah, baris ganda dalam berkas, atau sudah ada catatan sasaran itu pada tanggal dan kelompok
  yang sama (anti-duplikasi `(sasaran, tanggal, Puskesmas, kegiatan)`). Kuning: nama di berkas berbeda dengan data
  Puskesmas, atau sasaran tinggal di desa lain.
- Simpan: hanya baris hijau dan kuning, dengan `client_mutation_id` tetap per (Puskesmas, sasaran, kelompok,
  tanggal), sehingga unggah ulang tidak menggandakan. Catatan bertanggal mundur dicatat `BACKDATE_ENTRY`. Pratinjau
  berlaku 30 menit dan hanya dapat disimpan sekali oleh akun yang mengunggah.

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
8. **Batas mode tanpa sinyal**: daftar sasaran berlaku 7 hari, dan catatan paling lama 31 hari sebelum dikirim
   (lebih lama ditolak dan diserahkan ke nakes). Sasaran baru belum dapat didaftarkan tanpa sinyal.
9. **Daftar kunjungan rumah**: hasil perlu dirujuk dipantau 60 hari; ajakan datang hanya untuk yang datang bulan lalu.
   Daftar tindak lanjut dari PWS/Lokmin (sasaran belum terlayani menurut indikator) belum digabungkan karena mesin PWS
   tingkat Posyandu belum ada (AGENTS 11.1).
10. **Impor BNBA ASIK/SSI**: format berkas ekspor ASIK/SSI belum ada di referensi, sehingga yang dibuat adalah
    template resmi aplikasi. Impor kegiatan paling lama 92 hari ke belakang. Sasaran belum terdaftar tidak dibuat
    otomatis dari Excel (mencegah data ganda); didaftarkan lewat Sasaran baru.

## Belum dikerjakan (tahap berikutnya)

- Pendaftaran sasaran baru tanpa sinyal, dan pemasangan sebagai aplikasi di layar HP (manifest PWA).
- Impor BNBA dan template Excel, timbangan Bluetooth, daftar kunjungan rumah dari PWS (AGENTS 11.7–11.8).
- Pemetaan sasaran ke Posyandu (wilayah binaan RT/dusun) dan PWS sampai tingkat Posyandu (AGENTS 11.1, 11.5).
