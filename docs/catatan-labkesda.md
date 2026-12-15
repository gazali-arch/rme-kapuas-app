# Catatan Labkesda Kabupaten (tahap 1)

Ruang kerja Labkesda (PRD 3.5) di alamat `/labkesda`, layout `templates/layouts/labkesda.html`. Alur rujukan:
analis lab Puskesmas membuat rujukan spesimen dari halaman hasil lab (`/rme/lab/{kunjungan}`), Labkesda menerima, mengisi
hasil, PJ Laboratorium memvalidasi dengan PIN, lalu hasil masuk ke kunjungan pengirim.

## Yang ada

- **Rujukan dari Puskesmas** (`/rme/lab/rujukan`): memilih pemeriksaan dari permintaan lab kunjungan; sistem memberi kode
  `LAB-<tahun>-<urut>` untuk ditempel pada tabung. Pemeriksaan yang sedang dirujuk tidak dapat dirujuk ganda; spesimen yang
  ditolak dapat dirujuk ulang.
- **Pelacakan status**: DIKIRIM, DITERIMA, DIPERIKSA (semua parameter terisi, menunggu PJ), SELESAI, atau DITOLAK (alasan
  wajib). Setiap perubahan tercatat di riwayat spesimen dan jejak aktivitas. Perubahan memakai penguncian optimis pada status.
- **Hasil per parameter** dengan kode LOINC dan validasi nilai yang sama dengan lab Puskesmas. Pencarian lewat kode (ketik
  atau pindai; pemindai bekerja sebagai papan ketik).
- **Validasi PJ** dengan PIN tanda tangan. Hasil dikirim ke RME Puskesmas pengirim sebagai hasil tervalidasi atas nama
  "PJ Labkesda: <nama>" dengan catatan "Dikerjakan Labkesda, spesimen <kode>". Hasil yang sudah divalidasi Puskesmas tidak
  ditimpa. Spesimen SELESAI atau DITOLAK terkunci di aplikasi dan di database (trigger).
- **Data minimum**: spesimen hanya memuat nama tersamar (`B*** S***`), jenis kelamin, dan umur. Tanpa NIK, alamat, dan No. RM.
- **Akses**: peran `lab_analyst` dipakai di Puskesmas dan Labkesda. Karena itu `/labkesda` mewajibkan peran aktif bertugas di
  fasilitas `labkesda-kapuas` (migrasi 00031), dan petugas Labkesda diarahkan keluar dari seluruh layar `/rme/` Puskesmas
  (kecuali ganti sandi, TOTP, peran, pengaturan, dan keluar). Akun contoh `labkesda1`.

## Perlu konfirmasi

- **Peran PJ Laboratorium.** Katalog peran hanya punya `lab_analyst`. Sementara analis Labkesda yang memegang PIN memvalidasi.
  Apakah PJ perlu peran tersendiri (mengubah katalog peran, hanya oleh Tim IT Dinkes).
- **Pemeriksaan yang boleh dirujuk.** Sementara semua pemeriksaan pada permintaan lab kunjungan boleh dirujuk. Daftar
  pemeriksaan yang memang dikerjakan Labkesda dan nilai rujukan alatnya dari Dinkes.
- **Nilai rujukan dan batas kritis** memakai katalog lab Puskesmas yang sama (contoh).

## Belum dibuat

- PDF hasil ber-QR lewat Typst dan pemeriksaan keaslian QR di portal publik (butuh modul cetak terpusat, AGENTS 5).
- Integrasi alat otomatis (LIS), etiket barcode cetak, dan pengiriman spesimen luar Puskesmas (rumah sakit).
- Notifikasi ke dokter bila hasil kritis dari Labkesda.