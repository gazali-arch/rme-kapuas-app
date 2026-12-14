# Rencana laporan Puskesmas

Menu Laporan berisi tiga bagian. Daftar laporan disimpan berversi di `data/laporan/katalog.csv`.

1. **Dasbor**: rekap angka penting dari Laporan PMK dan Laporan Klaster (Kepala Puskesmas langsung ke sini).
2. **Laporan PMK 31/2019**: Formulir 1–20 sesuai Lampiran Permenkes 31/2019, nama sesuai lampiran.
3. **Laporan Klaster**: laporan program mengikuti format Dinkes Kab. Kapuas yang sudah tersedia (PWS KIA, KB,
   Lansia, SPM Usia Produktif; Catin masih rencana menurut `data/laporan/katalog.csv`). Format lain ditambahkan setelah
   tersedia.

Setiap formulir diberi penanda klaster ILP (1 Manajemen, 2 Ibu dan Anak, 3 Usia Dewasa dan Lansia, 4 Penanggulangan
Penyakit Menular, 5 Lintas Klaster) dan sumber data (otomatis dari RME, RME + isian Puskesmas/e-PKP, isian
Puskesmas, dari e-PKP). Penanda klaster adalah usulan awal dan dapat dikoreksi Dinkes di katalog.

## Formulir PMK 31/2019

| No | Nama (sesuai lampiran) | Status |
|---|---|---|
| 1 | Laporan Tahunan Data Dasar Puskesmas | **tersedia** (`/rme/laporan/formulir-1`) (formulir isian; bagian F dan G menyusul) |
| 2 | Laporan Bulanan Promosi Kesehatan | **tersedia** (`/rme/laporan/formulir-2`) |
| 3 | Laporan Bulanan Kesehatan Lingkungan | **tersedia** (`/rme/laporan/formulir-3`) |
| 4 | Laporan Bulanan Gizi, Kesehatan Ibu dan Anak | **tersedia** (`/rme/laporan/formulir-4`) |
| 5 | Laporan Bulanan Imunisasi | **tersedia** (`/rme/laporan/formulir-5`) |
| 6 | Laporan Bulanan Pengendalian Penyakit Menular | **tersedia** (`/rme/laporan/formulir-6`) |
| 7 | Laporan Bulanan Pengendalian Penyakit Tidak Menular | **tersedia** (`/rme/laporan/formulir-7`) |
| 8 | Laporan Bulanan Keperawatan Kesehatan Masyarakat | **tersedia** (`/rme/laporan/formulir-8`) |
| 9 | Laporan Bulanan Kesehatan Kerja dan Olah Raga | **tersedia** (`/rme/laporan/formulir-9`) |
| 10 | Laporan Bulanan Pelayanan Puskesmas | **tersedia** (`/rme/laporan/formulir-10`) |
| 11 | Laporan Bulanan Kesakitan Umum | **tersedia** (`/rme/laporan/formulir-11`) |
| 12 | Laporan Bulanan Kesakitan Berdasarkan Gejala, Penyebab Penyakit atau Kondisi Pasien | rencana |
| 13 | Laporan Bulanan Kesakitan Gigi dan Mulut | **tersedia** (`/rme/laporan/formulir-13`) |
| 14 | Laporan Bulanan Kesakitan Terbanyak | **tersedia** (`/rme/laporan/formulir-14`) |
| 15 | Laporan Bulanan Data Kematian di Puskesmas | **tersedia** (`/rme/laporan/formulir-15`) |
| 16 | Laporan Bulanan Pemakaian dan Lembar Permintaan Obat (LPLPO) | tersedia di modul lain (`/rme/apotek/lplpo`) |
| 17 | Laporan Data Mingguan Penyakit Menular Potensi KLB (W2) | **tersedia** (`/rme/laporan/formulir-17`) (isian mingguan) |
| 18 | Laporan KLB 24 Jam (W1) | rencana |
| 19 | Laporan Bulanan Data Kelahiran di Puskesmas | rencana |
| 20 | Laporan Tahunan Program | **tersedia** (`/rme/laporan/formulir-20`) |

## Kasus baru dan lama (Formulir 11, 13, 14)

Mengikuti Tabel 14 Lampiran Permenkes 31/2019: kasus **baru** adalah kasus yang datang berobat untuk pertama kalinya
pada sakit tersebut; kasus **lama** adalah kasus yang datang berobat kedua kalinya atau lebih pada episode sakit yang
sama. Status dicatat per diagnosis di ruang periksa. Isian awal: baru bila pasien belum pernah berobat dengan kategori
ICD-10 itu pada kunjungan sebelumnya, selain itu lama. Episode sakit adalah penilaian pemeriksa, jadi pemeriksa
mengubahnya ke kasus baru bila kunjungan ini episode sakit yang baru.

## Tutup buku

Data laporan berjalan sebagai draf (LIVE_DRAFT). Tanggal 1–5 bulan berikutnya Kapus mengesahkan laporan di halaman
Laporan PMK (VERIFIED_ON_TIME). Bila sampai tanggal 5 pukul 23.59 WIB belum disahkan, sistem mengunci otomatis
(AUTO_LOCKED_SYSTEM). Saat dikunci, ringkasan angka (kunjungan, kasus baru/lama, total per baris Formulir 11)
disimpan sebagai snapshot resmi di tabel `tutup_buku` yang tidak dapat diubah atau dihapus. Isian Puskesmas bulan
itu ikut terkunci. Data klinis yang tercatat setelahnya tetap masuk RME dan tampil sebagai addendum di Formulir 11.
Dinkes melihat status tutup buku per Puskesmas di Rekap wilayah. Pengecekan kunci otomatis dijalankan saat halaman
laporan dibuka; pekerja terjadwal menyusul bersama server produksi.

## Laporan berjenjang

Satu mesin agregasi (`internal/reporting`): Pustu/UPKDK per desa binaan, Puskesmas per desa wilayah kerja, Dinkes
per Puskesmas. Tutup buku: konfirmasi desa tanggal 1–3, pengesahan Kapus tanggal 1–5, kunci otomatis tanggal 5
pukul 23.59 WIB (AGENTS Bagian 2).

## Isian Puskesmas

Baris laporan yang belum tercatat di RME diisi langsung di layar formulir oleh peran yang memegang izin `laporan.isi`
(`auth.IzinIsiLaporan`): Kapus, Admin Puskesmas, dan PJ Klaster (matriks di `internal/platform/auth/izin.go`). Isian
disimpan per Puskesmas, formulir, periode, dan baris (tabel `isian_laporan`, tanpa DELETE, setiap perubahan tercatat di
jejak aktivitas). Lingkup kabupaten menjumlahkan isian semua Puskesmas; lingkup desa tidak memakai isian.

Formulir 10 memakai baris berjenis isian di dalam tabel hitungannya. Formulir yang seluruhnya formulir isian memakai
mesin `internal/modules/laporan/formisian.go` dan penyimpanan isian yang sama: Formulir 1, 2, 3, 4, 6, 7, 8, 9, 17, dan 20,
serta Laporan Klaster. Susunan kolom berkas CSV-nya dijelaskan di `data/laporan/README.md`.
