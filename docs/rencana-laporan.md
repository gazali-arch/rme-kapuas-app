# Rencana laporan Puskesmas

Status per Desember 2026. Sumber format: Lampiran Permenkes 31/2019 (`rme-kapuas-referensi/regulasi/`) dan contoh
laporan Dinkes Kapuas (`rme-kapuas-referensi/laporan/`).

## Laporan Permenkes 31/2019

| Formulir | Laporan | Status |
|---|---|---|
| 1 | Laporan tahunan data dasar Puskesmas | Belum |
| 5 | Laporan bulanan imunisasi (per desa) | Belum; data imunisasi sudah dicatat di Kunjungan Sehat |
| 6 | Laporan bulanan pengendalian penyakit menular (per desa) | Belum |
| 10 | Laporan bulanan pelayanan Puskesmas (kunjungan, rawat inap, laboratorium, farmasi) | Belum; sebagian angka sudah ada di dasbor |
| 11 | Laporan bulanan kesakitan umum (LB-1) | **Ada**, mengikuti daftar dan kolom lampiran |
| 12 | Laporan bulanan kesakitan berdasarkan gejala (kode unik) | Belum |
| 13 | Laporan bulanan kesehatan gigi dan mulut | Belum |
| 14 | Laporan bulanan kesakitan terbanyak | **Ada** (dari LB-1) |
| lainnya | Promosi kesehatan, kesehatan lingkungan, PTM (IVA/SADANIS), keperawatan kesehatan masyarakat, kematian, register bayi baru lahir | Judul dan nomor formulir sedang dicocokkan dengan lampiran |

## Laporan program Dinkes (contoh di repo referensi)

PWS KIA, KB, Lansia, SPM usia produktif, Catin: format mengikuti berkas Excel contoh, dikerjakan setelah Formulir 5,
6, 10, dan 13.

## Laporan berjenjang

Satu mesin agregasi (`internal/reporting`) dengan lingkup:

| Lingkup | Pengguna | Baris pertama tabel rekap |
|---|---|---|
| Desa / titik layanan | Pustu, Poskesdes, Polindes (UPKDK) | Desa/kelurahan binaan titik layanan |
| Puskesmas | Kapus, admin, PJ klaster | Desa/kelurahan wilayah kerja, ditambah luar wilayah |
| Kabupaten | Dinkes | Nama Puskesmas (26) |

Desa dibaca dari alamat pasien dan pemetaan wilayah kerja berversi (`data/wilayah/`). Laporan tingkat atas adalah
penjumlahan tingkat di bawahnya dari mesin yang sama, sehingga angka Dinkes selalu sama dengan jumlah laporan
Puskesmas. Tutup buku: konfirmasi desa tanggal 1–3, pengesahan Kapus tanggal 1–5, kunci otomatis tanggal 5 pukul
23.59 WIB (AGENTS Bagian 2).
