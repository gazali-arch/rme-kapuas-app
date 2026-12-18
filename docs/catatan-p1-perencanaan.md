# Catatan P1 Perencanaan Puskesmas

Sumber: Juknis ILP Klaster 1 Manajemen (KMK HK.01.07/MENKES/2015/2023), `rme-kapuas-referensi/juknis/ilp/klaster-1-manajemen.pdf`,
bagian Perencanaan (Analisis Situasi, Perumusan Masalah, Penyusunan Dokumen Perencanaan).

## Yang dibuat (tahap 1)

Halaman `/rme/manajemen/p1` (grup Manajemen, untuk Kepala Puskesmas, PJ Klaster, dan Admin Puskesmas; AGENTS 8.1):

1. **Identifikasi masalah** per klaster (Klaster 1–4 dan Lintas Klaster): indikator, target, capaian, kesenjangan,
   rumusan masalah (Tabel C1.1/C1.7).
2. **Prioritas masalah** dengan USG atau 3H1P. Total = penjumlahan nilai kriteria, sesuai contoh Tabel C1.2/C1.3
   (4+3+4 = 11; 10+10+10+10 = 40). Diurutkan per klaster.
3. **Akar penyebab** dengan metode 5 Why (Tabel C1.4/C1.10).
4. **Matriks pemecahan masalah**: penyebab, alternatif, pemecahan terpilih, inovasi, kegiatan, indikator output dan
   outcome (Tabel C1.5 dan contoh matriks klaster).
5. **RUK** 14 kolom sesuai petunjuk pengisian juknis. Kebutuhan anggaran (kolom 10) diisi per rincian: volume × harga
   satuan, dijumlahkan dengan bilangan bulat di Go. Lembar RUK siap cetak (HTML).
6. **Penetapan** oleh Kepala Puskesmas dengan PIN. Setelah ditetapkan dokumen terkunci.

Penyimpanan: tabel `rencana_puskesmas_revisi` (migrasi 00022). Setiap simpan adalah revisi baru; revisi lama tidak
dapat diubah atau dihapus (AGENTS 11.9). Salah input ditandai "dibatalkan", tidak dihapus. Isi hanya agregat, tanpa
identitas pasien (AGENTS 8.3).

## Perlu konfirmasi

- **Rentang nilai USG dan 3H1P.** Juknis tidak menulis batas nilai; contohnya memakai 3–5 (USG) dan 6–10 (3H1P).
  Sementara dipakai 1–5 dan 1–10 di `data/manajemen/prioritas.csv`. Mohon konfirmasi Dinkes.
- **Harga satuan.** Data SSH/SBU dan SIPD belum ada di RME (AGENTS 9), jadi harga satuan diisi petugas.
- **Siapa yang boleh menyusun.** Sementara Kepala Puskesmas, PJ Klaster, dan Admin Puskesmas; penetapan hanya Kapus.

## Butuh data dari Dinkes / Zali

- **Bank pertanyaan SMD** (Survei Mawas Diri) yang ditetapkan Dinkes, dan format rekap MMD. AGENTS 8.1 mengunci bank
  pertanyaan di A-Dinkes; juknis tidak memuat daftar pertanyaan baku.
- **Target kinerja klaster** yang ditetapkan SK Kapus (juknis: Januari tahun berjalan) dan **konstanta sasaran
  berversi** untuk kalkulator sasaran (AGENTS 8.2, 8B.B).
- **Format RPK tahunan dan bulanan** yang dipakai Dinkes Kapuas (juknis hanya memuat contoh gambar).

## Belum dibuat

- Pengisian otomatis identifikasi masalah dari capaian laporan (Gap Analyzer, AGENTS 8.2).
- SMD dan MMD, Musrenbang, RKA, RPK tahunan dan bulanan, KAK.
- P3: penilaian kinerja dilakukan di aplikasi e-PKP; RME hanya mengirim agregat (AGENTS 8.3, 12.2).
- PDF resmi ber-QR (Typst) untuk RUK.
- Pantauan Dinkes (`dinkes_bidang`) atas dokumen perencanaan seluruh Puskesmas.

## P2 Lokakarya Mini

Halaman `/rme/manajemen/p2` (izin manajemen; penetapan oleh Kapus dengan PIN). Empat jenis lokakarya mini dan agenda
bakunya dari juknis bagian Penggerakan dan Pelaksanaan (`data/manajemen/lokmin.csv`): Bulanan Pertama, Bulanan Rutin,
Triwulanan Pertama, Triwulanan Rutin. Notulen memuat isi wajib menurut juknis: tanggal dan waktu, tempat, pemimpin,
peserta, agenda yang dibahas, permasalahan dan usulan pemecahan (per klaster), kesimpulan, RTL (kegiatan, penanggung
jawab, tenggat), dan keterangan dokumentasi. RTL notulen yang ditetapkan otomatis masuk "Pemantauan RTL" pada
lokakarya berikutnya; yang belum selesai terbawa lagi. Revisi append-only di tabel `lokmin_revisi` (migrasi 00024).
Lembar notulen siap cetak (HTML).

Dokumentasi (foto dan daftar hadir): keputusan Zali (18 Desember 2026), berkas tidak disimpan di aplikasi dan tidak ada brankas
per Puskesmas, karena bukti kinerja sudah disimpan Puskesmas di e-PKP atau drive sendiri. Notulen memuat keterangan teks dan
satu tautan https opsional ke Google Drive, Google Docs, OneDrive, atau SharePoint (`TautanDokumentasi`); aplikasi hanya mencatat
alamat dan tidak pernah membukanya. Akses tautan perlu diatur "siapa saja yang memiliki tautan dapat melihat" agar Dinkes dapat
membukanya.

Belum ada: tautan otomatis ke data PWS dan PDF ber-QR.
