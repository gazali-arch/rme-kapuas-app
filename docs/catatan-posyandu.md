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

## Tahap 5: penyesuaian dengan Buku KIA 2024, ASIK/SSI, dan Juknis Kualitas Data Pusdatin

Sumber di `rme-kapuas-referensi` (dibaca Desember 2026): `juknis/buku-pasien/buku-kia-2024.pdf` (teks dan gambar
KMS), panduan ASIK (Panduan Data Sasaran, Update September 2026, Sosialisasi ASIK 3.5.0 November 2026, Deteksi Dini
PTM, BIAN), halaman Pusat Bantuan SSI (berkas `.md`), dan Petunjuk Teknis Peningkatan Kualitas Data Bidang
Kesehatan (Pusdatin, berkas `172248141466aafb0645ec63.56962287.pdf`).

- **N/T dengan KBM** (KMS Buku KIA 2024 hlm. 131 dan 143, baris "KBM (gr)"; `data/posyandu/kbm.csv`): 1 bln 800 g,
  2 bln 900 g, 3 bln 800 g, 4 bln 600 g, 5 bln 500 g, 6–7 bln 400 g, 8–11 bln 300 g, 12–60 bln 200 g. Naik (N) bila
  kenaikan dibanding penimbangan bulan lalu sama dengan KBM atau lebih; Tidak naik (T) bila kurang, dan dirujuk
  ("Rujuk bila berat badan anak tidak naik (T)"). Bulan lalu tidak ditimbang atau penimbangan pertama: belum dapat
  dinilai. Rekap Posyandu menampilkan jumlah balita N dan T.
- **LiLA balita** (Buku KIA hlm. LiLA dan Lembar Pencatatan LiLA): 6–59 bulan dirujuk bila kurang dari 12,5 cm (gizi
  kurang 11,5–12,4 dan gizi buruk < 11,5 diperiksa lanjut nakes); di bawah 6 bulan dirujuk bila kurang dari 11,0 cm.
- **Ibu hamil** (Buku KIA, Pelayanan Pemeriksaan Kehamilan): LiLA < 23,5 cm dan tekanan darah 140/90 mmHg atau lebih
  dirujuk (sebelumnya memakai ambang dewasa CKG).
- **Data orang tua/wali** (ASIK 3.5.0, Update Pencatatan Data Orangtua/Wali; Panduan ASIK Sept 2026 hlm. 31–32):
  sasaran tanpa NIK wajib mengisi salah satu, nama ibu kandung atau nama wali; NIK ibu kandung boleh diisi dan dipakai
  untuk mencari anak (ASIK: pencarian dengan data ibu/wali). Berlaku di formulir Loket, Pustu, dan e-Posyandu.
  Kolom baru `patients.nik_ibu`, `nama_ibu`, `nama_wali` (migrasi 00029; semula 00028, diganti karena bentrok dengan 00028_labkesda).
- **Impor Excel** mengikuti Juknis Kualitas Data Pusdatin: tanggal ditulis DD/MM/YYYY (YYYY-MM-DD tetap diterima,
  mm/dd/yyyy ditolak), dan validitas "tanggal pengukuran tidak mendahului tanggal lahir" diperiksa per baris.

## Tahap 6: Posyandu lansia lebih lengkap (Desember 2026)

Rujukan: SPEC web-kesehatan-lansia di repo referensi (`repo-terkait/web-kesehatan-lansia`, Form 3 sampai 5, berasal dari Buku Kesehatan Lansia Kemenkes 2025 Bab 3A-3C).
Isian pra-lansia dan lansia bertambah dari 5 menjadi 16: LiLA, lingkar betis, gula darah sewaktu, kolesterol total, enam domain SKILAS
(Tidak terganggu, Terganggu, Tidak dapat diperiksa), dan skor AKS (0-20). Kader tetap hanya melihat "Normal" atau "Perlu dirujuk ke nakes".
- LiLA kurang dari 23 cm, lingkar betis kurang dari 34 cm (laki-laki) atau 33 cm (perempuan), dan kolesterol 200 mg/dL atau lebih: dirujuk
  (`data/posyandu/ambang.csv`).
- Gula darah sewaktu memakai ambang CKG KMK 84/2026 yang sudah ada di aplikasi (140 mg/dL atau lebih dirujuk), bukan batas 200 pada SPEC.
- Satu domain SKILAS terganggu atau tidak dapat diperiksa: dirujuk untuk asesmen lanjutan di Puskesmas.
- AKS memakai kategori `aks-kategori.csv` (hanya skor 20 yang tidak dirujuk).

Perlu konfirmasi: (1) ambang LiLA, lingkar betis, dan kolesterol diambil dari SPEC dan belum dicocokkan dengan halaman Buku Kesehatan Lansia
(buku itu berupa gambar); (2) kader mengisi hasil tiap domain SKILAS dan jumlah skor AKS, belum butir-butir pertanyaannya (butir ada pada
layar CKG lansia Puskesmas); (3) KB, imunisasi, dan kelompok dewasa 19-44 tahun masih menunggu format Posyandu ILP resmi Dinkes.

## Perlu konfirmasi

1. **KBM**: angka dibaca dari gambar KMS Buku KIA 2024 (teks PDF tidak memuat tabelnya). Batas kolom 400 g (6–7 bulan)
   dan 300 g (8–11 bulan) dibaca dari posisi sel pada gambar. KMS menyebut KBM dipakai bila ada keraguan membaca arah
   kurva; aplikasi memakainya sebagai aturan N/T karena kurva tidak digambar.
2. **LiLA balita di bawah 6 bulan 10,0–10,9 cm**: Buku KIA hanya menyebut < 10,0 cm (berisiko) dan ≥ 11,0 cm (baik);
   rentang di antaranya ikut dirujuk.
3. **Format BNBA ASIK/ePPGBM**: panduan ASIK hanya menyebut unduhan BNBA "sesuai format tabel yang telah disediakan"
   tanpa daftar kolom; ePPGBM (sistem pencatatan penimbangan Posyandu menurut Juknis Pusdatin) tidak ada di referensi.
   Impor dari berkas ekspor ASIK/ePPGBM menunggu contoh berkas.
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
10. **Impor**: kegiatan paling lama 92 hari ke belakang. Sasaran belum terdaftar tidak dibuat otomatis dari Excel
    (mencegah data ganda); didaftarkan lewat Sasaran baru.

## Belum dikerjakan (tahap berikutnya)

- Pendaftaran sasaran baru tanpa sinyal, dan pemasangan sebagai aplikasi di layar HP (manifest PWA).
- Impor dari berkas ekspor ASIK/ePPGBM (menunggu contoh berkas), timbangan Bluetooth, daftar kunjungan rumah dari PWS
  (AGENTS 11.7–11.8).
- Pemetaan sasaran ke Posyandu (wilayah binaan RT/dusun) dan PWS sampai tingkat Posyandu (AGENTS 11.1, 11.5).
