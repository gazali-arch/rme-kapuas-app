# Pilihan diagnosis dari daftar penyakit Konsil

Tujuan (permintaan Zali): petugas Puskesmas tidak perlu mengetik kode ICD-10 dan mencari nama penyakit satu per satu.

## Yang dibuat
- `data/klinis/konsil-penyakit.csv`: 516 penyakit daftar Konsil (16 sistem tubuh; 232 kategori tuntas, 284 tata laksana awal lalu rujuk) dengan kode ICD-10 pilihan dokter. Sumber pemetaan: `lembar-kerja-pemetaan-icd10-lengkap.csv` yang diisi dokter (repo referensi, `master-data/konsil/`). Seluruh 516 kode ada di katalog ICD-10 aplikasi.
- **Pencarian diagnosis**: mengetik nama penyakit (mis. "migren", "kejang demam") memunculkan nama Konsil beserta kode ICD-10 pilihan dokter. Penyakit kategori rujuk diberi tanda "rujuk". Dua penyakit dengan kode ICD-10 sama (kejang demam sederhana dan komplikata) sama-sama muncul.
- **Pilih menurut sistem tubuh**: panel "Pilih penyakit menurut sistem tubuh" di bagian Diagnosis. Satu klik menambah diagnosis; kode dan nama diambil dari katalog di server.

## Batas dan perlu konfirmasi
1. Pemetaan belum ditetapkan resmi Dinkes. Lembar kerja mencantumkan pemeriksa "Dokter (Pemetaan ICD-10 e-klaim)" tanpa nama. Dinkes perlu menetapkan dokter penanggung jawab pemetaan.
2. Beberapa kode lebih umum daripada nama penyakit (mis. kejang demam komplikata memakai R56.0 yang sama dengan sederhana). Dokter menilai.
3. Lima nama penyakit terpotong sejak ekstraksi PDF Konsil (nomor 182, 362, 363, 364, 436 pada `konsil-penyakit.csv`). Nama lengkapnya perlu dilengkapi dari dokumen Konsil.
4. Daftar ini bukan 144 diagnosis FKTP; tanda "144 FKTP" tetap dari daftar terpisah.

## Belum dibuat (dari permintaan Konsil sebelumnya)
- Pilihan penyakit otomatis menurut keluhan: butuh pemetaan keluhan ke penyakit yang ditetapkan dokter.
- Normal atau abnormal per sistem tubuh sebagai pilihan penyakit: teks normal per temuan fisik sudah ada (isian cepat), pengaitan ke daftar penyakit belum.
- Edukasi dan obat per penyakit: butuh data dari dokter Dinkes.
