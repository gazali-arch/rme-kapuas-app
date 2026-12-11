# Lembar uji alur satu Puskesmas (Fase 0 langkah 9)

Dipakai saat uji coba di Puskesmas percontohan. Alur yang sama diuji otomatis di CI pada PostgreSQL
(`cmd/server/alur_test.go`): Loket, Poli, Kasir, lalu server dinyalakan ulang dan semua data harus tetap ada.

Isi kolom **Hasil** dengan ✓ (sesuai), ✗ (tidak sesuai, tulis catatan), atau – (tidak dicoba).
Pakai pasien uji dengan nama berakhiran "Dummy" pada hari pertama, sebelum memakai pasien sungguhan.

## A. Masuk

| No | Langkah | Yang diharapkan | Hasil | Catatan |
|---|---|---|---|---|
| A1 | Admin Puskesmas masuk pertama kali dengan kata sandi sementara | Diminta memasang aplikasi autentikator, menyimpan 8 kode pemulihan, lalu mengganti kata sandi | | |
| A2 | Petugas Loket masuk pertama kali | Langsung diminta mengganti kata sandi (tanpa autentikator) | | |
| A3 | Salah kata sandi 3 kali | Muncul gambar kode yang harus diketik | | |
| A4 | Biarkan layar 28 menit tanpa aktivitas | Muncul peringatan hitung mundur dengan tombol Tetap masuk | | |
| A5 | Coba masuk memilih Puskesmas lain | Ditolak: akun tidak ditugaskan di Puskesmas itu | | |

## B. Loket

| No | Langkah | Yang diharapkan | Hasil | Catatan |
|---|---|---|---|---|
| B1 | Cari pasien dengan NIK | Pasien lama tampil; NIK tersamar sebagian | | |
| B2 | Daftarkan pasien baru (nama, jenis kelamin, tempat/tanggal lahir, NIK, alamat, desa) | Tersimpan, lanjut ke pendaftaran poli | | |
| B3 | Daftarkan pasien baru dengan NIK yang sudah ada | Ditolak dan diarahkan ke data pasien yang ada | | |
| B4 | Daftarkan ke Poli Umum, penjamin Umum | Tiket antrean tampil dengan nomor | | |
| B5 | Pasien BPJS dengan kepesertaan tidak aktif | Tidak bisa didaftarkan sebagai BPJS | | |
| B6 | Panggil dan batalkan satu antrean | Status berubah; jejak tercatat | | |

## C. Poli

| No | Langkah | Yang diharapkan | Hasil | Catatan |
|---|---|---|---|---|
| C1 | Dokter membuka antrean dan memulai pemeriksaan | Layar pemeriksaan terbuka | | |
| C2 | Isi keluhan, tanda vital, temuan fisik (coba tombol isi otomatis normal) | Tersimpan otomatis; tanda vital di luar rentang diberi peringatan | | |
| C3 | Tambah diagnosis (cari "ISPA" atau "J06") dan resep | Diagnosis dan resep tampil | | |
| C4 | Selesaikan pemeriksaan | Muncul peringatan kesiapan lunak; bisa tetap diselesaikan | | |
| C5 | Coba ubah pemeriksaan yang sudah selesai | Ditolak (terkunci) | | |
| C6 | Petugas Loket mencoba membuka pemeriksaan | Ditolak | | |

## C2. Kunjungan Sehat (imunisasi, ANC, KB, konseling)

| No | Langkah | Yang diharapkan | Hasil | Catatan |
|---|---|---|---|---|
| S1 | Loket mendaftarkan pasien ke Layanan Sehat dan CKG, jenis Sehat | Tiket antrean S-... | | |
| S2 | Perawat/bidan membuka pemeriksaan | Layar ringkas satu halaman, tanpa diagnosis | | |
| S3 | Pilih Imunisasi tanpa nomor batch atau tanggal kedaluwarsa | Tidak bisa diselesaikan | | |
| S4 | Isi tanggal kedaluwarsa yang sudah lewat | Ditolak: vaksin kedaluwarsa | | |
| S5 | Lengkapi vaksin, batch, ED yang berlaku, lalu selesaikan | Selesai dan terkunci | | |

## C3. Cek Kesehatan Gratis dewasa dan lansia

| No | Langkah | Yang diharapkan | Hasil | Catatan |
|---|---|---|---|---|
| K1 | Loket mendaftarkan peserta 18 tahun ke atas ke Layanan Sehat dan CKG, jenis CKG | Tiket antrean S-... | | |
| K2 | Isi TB, BB, lingkar perut, TD, GDS, Hb, dan pemeriksaan mata/telinga/gigi/kulit | Hasil dan tindak lanjut tampil otomatis | | |
| K3 | TD pertama ≥140/90 atau GDS ≥140 | Diminta pengukuran ulang; belum bisa diselesaikan | | |
| K4 | Ada hasil tidak normal, tekan Alihkan ke dokter | Peserta masuk antrean Poli Umum | | |
| K5 | Bandingkan klasifikasi dengan tabel juknis | Sama dengan Tabel 5.3–5.5 KMK 84/2026 | | |
| K6 | Peserta 60 tahun ke atas: isi SKILAS dan AKS | Skor AKS dan kategori tampil; domain SKILAS yang terganggu menampilkan pemeriksaan lanjutan | | |
| K7 | Peserta lansia tanpa SKILAS/AKS lengkap | Tidak bisa diselesaikan | | |

## D. Kasir

| No | Langkah | Yang diharapkan | Hasil | Catatan |
|---|---|---|---|---|
| D1 | Buka rincian pasien Umum | Tarif pemeriksaan dasar sudah terisi | | |
| D2 | Tambah satu tindakan dari daftar tarif | Total bertambah sesuai Perda | | |
| D3 | Bayar tunai dan cetak kuitansi | Nomor kuitansi KW/<PUSKESMAS>/<tahun>/<bulan>/<urut> | | |
| D4 | Pasien BPJS | Ditanggung JKN, tanpa tagihan | | |

## E. Ketahanan data

| No | Langkah | Yang diharapkan | Hasil | Catatan |
|---|---|---|---|---|
| E1 | Tim IT memperbarui atau menyalakan ulang aplikasi di luar jam layanan | Pasien, antrean, pemeriksaan, dan kuitansi hari itu tetap ada | | |
| E2 | Admin membuka Administrasi → Jejak aktivitas | Tampil aksi hari itu dengan akun dan peran; hanya Puskesmas sendiri | | |
| E3 | Esok hari, cek cadangan di server (`deploy/cadangan/`) | Ada berkas cadangan bertanggal kemarin | | |

## Catatan umum

Tulis di sini hal yang membingungkan, lambat, atau kurang, beserta nama layar dan jamnya.
