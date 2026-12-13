# Rencana laporan Puskesmas

Menu Laporan berisi tiga bagian. Daftar laporan disimpan berversi di `data/laporan/katalog.csv`.

1. **Dasbor**: rekap angka penting dari Laporan PMK dan Laporan Klaster (Kepala Puskesmas langsung ke sini).
2. **Laporan PMK 31/2019**: Formulir 1–20 sesuai Lampiran Permenkes 31/2019, nama sesuai lampiran.
3. **Laporan Klaster**: laporan program mengikuti format Dinkes Kab. Kapuas yang sudah tersedia (PWS KIA, KB,
   Catin, Lansia, SPM Usia Produktif). Format lain ditambahkan setelah tersedia.

Setiap formulir diberi penanda klaster ILP (1 Manajemen, 2 Ibu dan Anak, 3 Usia Dewasa dan Lansia, 4 Penanggulangan
Penyakit Menular, 5 Lintas Klaster) dan sumber data (otomatis dari RME, RME + isian Puskesmas/e-PKP, isian
Puskesmas, dari e-PKP). Penanda klaster adalah usulan awal dan dapat dikoreksi Dinkes di katalog.

## Formulir PMK 31/2019

| No | Nama (sesuai lampiran) | Status |
|---|---|---|
| 1 | Laporan Tahunan Data Dasar Puskesmas | **tersedia** (formulir isian; bagian F dan G menyusul) |
| 2 | Laporan Bulanan Promosi Kesehatan | **tersedia** |
| 3 | Laporan Bulanan Kesehatan Lingkungan | **tersedia** |
| 4 | Laporan Bulanan Gizi, Kesehatan Ibu dan Anak | **tersedia** |
| 5 | Laporan Bulanan Imunisasi | **tersedia** |
| 6 | Laporan Bulanan Pengendalian Penyakit Menular | **tersedia** |
| 7 | Laporan Bulanan Pengendalian Penyakit Tidak Menular | **tersedia** |
| 8 | Laporan Bulanan Keperawatan Kesehatan Masyarakat | **tersedia** |
| 9 | Laporan Bulanan Kesehatan Kerja dan Olah Raga | **tersedia** |
| 10 | Laporan Bulanan Pelayanan Puskesmas | **tersedia** |
| 11 | Laporan Bulanan Kesakitan Umum | **tersedia** |
| 12 | Laporan Bulanan Kesakitan Berdasarkan Gejala, Penyebab Penyakit atau Kondisi Pasien | rencana |
| 13 | Laporan Bulanan Kesakitan Gigi dan Mulut | **tersedia** |
| 14 | Laporan Bulanan Kesakitan Terbanyak | **tersedia** |
| 15 | Laporan Bulanan Data Kematian di Puskesmas | **tersedia** |
| 16 | Laporan Bulanan Pemakaian dan Lembar Permintaan Obat (LPLPO) | **tersedia di menu Apotek** |
| 17 | Laporan Data Mingguan Penyakit Menular Potensi KLB (W2) | **tersedia** (isian mingguan) |
| 18 | Laporan KLB 24 Jam (W1) | rencana |
| 19 | Laporan Bulanan Data Kelahiran di Puskesmas | rencana |
| 20 | Laporan Tahunan Program | **tersedia** |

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

Baris laporan yang belum tercatat di RME diisi Kapus, Admin Puskesmas, atau PJ Klaster langsung di layar formulir
(saat ini Formulir 10). Isian disimpan per Puskesmas, formulir, bulan, dan baris (tabel `isian_laporan`, tanpa
DELETE, setiap perubahan tercatat di jejak aktivitas). Lingkup kabupaten menjumlahkan isian semua Puskesmas;
lingkup desa tidak memakai isian. Formulir 1, 2, 3, dan 20 memakai kerangka yang sama.
