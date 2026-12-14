# Catatan Pustu / UPKDK (tahap 1)

Ruang kerja nakes Pustu/UPKDK (PRD 3.2). Pustu, Polindes, dan Poskesdes memakai alur yang sama (keputusan Zali,
Desember 2026). Tahap 1 berjalan daring (perlu sinyal internet).

## Keputusan

- **Satu akun per nakes, ditugaskan ke satu desa.** PRD 3.2 menulis "satu akun menaungi 1 desa", tetapi juga meminta
  identitas nakes pemeriksa tetap tercatat, dan AGENTS 8B.A melarang akun bersama. Dipilih: setiap nakes punya akun dan
  PIN sendiri; Admin Puskesmas menetapkan desa penugasan pada peran `nakes_pustu` (menu Admin, Akun dan peran). Kolom
  `user_roles.desa_kode` (migrasi 00021).
- **Titik layanan** dibaca dari `data/wilayah/upkdk.csv` (Kepbup UPKDK, 295 titik). Kunjungan mencatat ID titik di
  `encounters.titik_layanan`; kosong berarti gedung Puskesmas.
- **Izin.** Peran `nakes_pustu` memegang izin baru `pustu` dan izin `periksa` (layar pemeriksaan Rawat Jalan yang sama).
  Tanpa antrean poli, Loket, Apotek, Laboratorium, dan UGD. UGD, Rawat Inap, dan PONED kini memakai izin baru `igd`
  (dokter, dokter gigi, perawat, bidan; sama dengan sebelumnya) agar nakes Pustu tidak ikut membukanya.
- **Batas desa.** Nakes Pustu hanya membuka dan mengubah kunjungan di titik layanan desanya. Pemeriksaan ini dipasang
  pada semua rute `/rme/poli/{vid}/...`, yang sekaligus memastikan kunjungan milik Puskesmas yang sedang dipakai.
  Dokter dan perawat Puskesmas induk tetap boleh membuka kunjungan Pustu (pembinaan jejaring). Rekam medis pasien
  (riwayat terpadu) terbuka bagi nakes Pustu seperti nakes Puskesmas.
- **Pendaftaran tanpa Loket.** Nakes Pustu mencari pasien (NIK/No. RM/No. BPJS, atau nama dan tanggal lahir warga desa)
  dan mendaftarkannya sendiri. Pasien baru memakai validasi yang sama dengan Loket (`loket.ValidasiPasienBaru`).
- **Antrean terpisah.** Kunjungan Pustu tidak tampil di Loket, TV, antrean Rawat Jalan, Apotek, dan Laboratorium
  Puskesmas, tetapi tetap terhitung sebagai kunjungan Puskesmas pada laporan (Formulir 10, LB-1) dan pada Jejak
  Layanan Saya. Nomor antrean berawalan `J`, berurut per titik layanan per hari.
- **Jenis kunjungan.** Tahap 1 hanya kunjungan sakit (layar pemeriksaan yang tersedia).

## Perlu konfirmasi

- **Retribusi.** Data tarif Perda 1/2024 di repo tidak memuat tarif Pustu/Polindes/Poskesdes. Kunjungan umum di Pustu
  dicatat `TANPA_RETRIBUSI`; kunjungan BPJS `DITANGGUNG_JKN`. Perlu dipastikan apakah Pustu memungut retribusi dan
  berapa.
- **Resep dan lab dari Pustu.** Order lab dan resep yang ditulis di Pustu belum diteruskan ke Laboratorium dan Apotek
  Puskesmas (tidak tampil di worklist). Penyerahan obat dari sub-stok desa direncanakan pada tahap 2.
- **Akun contoh** `pustu1` (Bd. Pustu Contoh) ditugaskan di Puskesmas Mantangai, Desa Pulau Kaladan. Data contoh.

## Belum dibuat

- Tahap 2: sub-stok obat desa (memotong stok Puskesmas induk), penyerahan obat di Pustu.
- Tahap 3: mode tanpa sinyal (PWA IndexedDB atau agen Go dengan SQLite), sinkronisasi dengan `client_mutation_id`.
- Layout khusus `mobile_offline.html` (tahap 1 memakai layout RME).
- Kolom "Titik Layanan" pada laporan e-Pustu (AGENTS 2, kolom pertama adaptif).
- Kunjungan sehat (ANC, imunisasi, KB) di Pustu.
