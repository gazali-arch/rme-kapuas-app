# Pemilihan bulan laporan

Berlaku untuk layar laporan di `internal/modules/laporan` (kode: `bulan.go`). Keputusan bawaan per formulir dan perilaku
bulan di luar jendela memori.

## Latar belakang

Laporan dihitung dari kunjungan di memori. Server hanya memuat kunjungan 90 hari terakhir (`loket.JendelaMuat`), jadi
hanya `JendelaBulan` = 3 bulan (bulan berjalan dan dua bulan sebelumnya) yang bisa dihitung ulang. Sebelum perubahan ini
dua hal menyesatkan petugas:

1. Layar tanpa `?bulan=` selalu menampilkan bulan lalu. Petugas yang ingin melihat kunjungan hari ini melihat 0.
2. `?bulan=` di luar jendela diam-diam diganti bulan lalu, sehingga layar menampilkan bulan lain dari yang diminta.

## Bawaan per formulir

| Layar | Bawaan tanpa `?bulan=` | Alasan |
|---|---|---|
| Formulir 11, 13, 14 | Bulan lalu | Laporan resmi yang dikirim ke Dinkes dan disahkan Kapus (tanggal 1–5) adalah laporan bulan yang sudah selesai. Bawaan bulan berjalan berisiko membuat petugas mengirim angka sementara. |
| Formulir 10 | Bulan berjalan | Layar kerja: petugas mengisi isian manual (rujukan, kegiatan program) sepanjang bulan. Formulir ini juga dikirim bulanan, tetapi pengisian terjadi pada bulan berjalan, dan kolom isian terkunci setelah tutup buku. Bulan lalu tinggal satu klik. |
| Dasbor | Bulan berjalan | Ringkasan harian. Tidak berubah. Tautan ke Formulir 11 dan 14 sekarang membawa bulan berjalan, supaya angka di dasbor dan formulir sama. |
| Formulir 5, 15, 19, PWS, rekap wilayah | Bulan lalu | Tidak berubah. Hanya label pemilih yang diperjelas. |

Pemilih bulan di semua halaman bulanan memberi label "bulan berjalan (sementara)" dan "bulan lalu".

## Penanda dan tautan

- Bulan berjalan: penanda "Bulan berjalan (sementara)" dan tautan "Lihat bulan lalu".
- Bulan lain: penanda dan tautan "Lihat bulan berjalan".
- Bulan terpilih tidak punya kunjungan, sedangkan bulan berjalan punya: keterangan "Data bulan ini ada di bulan
  berjalan" dengan tautan. Kriterianya jumlah kunjungan pada lingkup terpilih, bukan jumlah kasus, supaya bulan yang
  berisi kunjungan sehat saja tidak dianggap kosong.
- Unduhan xlsx selalu mengikuti bulan dan lingkup terpilih. Nama berkas memuat bulan, judul lembar menandai
  "(sementara, bulan berjalan)". Tombol unduh membawa `bulan` dan `lingkup` sebagai dua parameter.

## Bulan di luar jendela memori

| Kondisi | Tampilan |
|---|---|
| Formulir 11, lingkup satu Puskesmas, bulan sudah tutup buku (snapshot ada) | Label "Angka resmi saat tutup buku": total kasus per baris, jumlah kunjungan, kasus baru, kasus lama, dan status tutup buku. Seluruh baris daftar tampil, termasuk yang 0 (Zero Reporting): snapshot hanya menyimpan baris berkasus, dan bulan yang punya snapshot berarti datanya lengkap. Kode di snapshot yang tidak ada di daftar dijumlahkan sebagai LAINNYA. |
| Formulir 11, bulan tanpa snapshot | Empty state: ikon, satu kalimat "Data Formulir 11 untuk {bulan} belum tersedia.", satu aksi "Lihat bulan berjalan". Tanpa tabel dan tanpa angka 0. |
| Formulir 13, 14, dan 10 | Sama dengan baris di atas. Snapshot tidak memuat Formulir 13 dan 10, dan tidak memuat jumlah kasus baru per kode yang dibutuhkan peringkat Formulir 14. |
| Lingkup desa, luar wilayah, atau kabupaten | Empty state. Snapshot disimpan per Puskesmas, bukan per desa. Menjumlahkan snapshot kabupaten akan menghasilkan angka yang kurang bila ada Puskesmas tanpa snapshot. |
| Unduhan xlsx bulan di luar jendela | 404 dengan pesan. Snapshot tidak memuat rincian umur dan jenis kelamin, jadi berkas Formulir 11 lengkap tidak bisa disusun jujur. |

Aturan angka resmi:

- Kode ICD yang dipakai dua baris daftar (H40.2, M53.3, S52.9, L27.0) dihitung pada baris pertama, sama dengan
  `HitungForm`. Baris kembar berikutnya tampil 0 dengan catatan "dihitung pada baris N". Jumlah baris sama dengan jumlah
  Formulir 11 di snapshot.
- Label menyebut status snapshot: disahkan Kepala Puskesmas, atau dikunci otomatis oleh sistem karena lewat batas.
- "Kunjungan" adalah semua kunjungan terdaftar pada bulan itu (termasuk yang pemeriksaannya belum selesai). Kasus hanya
  dari kunjungan yang selesai. Blok Z00–Z99 di luar daftar dan kasus tanpa jenis kelamin tidak dihitung; kasus baru tanpa
  tanggal lahir tidak dihitung, kasus lama tanpa tanggal lahir dihitung.

Pemilih bulan Formulir 11 diperpanjang sampai `JendelaSnapshot` = 24 bulan, hanya dengan bulan yang punya snapshot untuk
unit itu (lama muat tutup buku juga 24 bulan). Bulan yang dibuka lewat URL tetapi tidak punya snapshot tetap muncul di
pemilih dengan keterangan "belum tersedia", agar pemilih sesuai dengan layar.

Bulan yang tidak pernah dikunci (mis. server baru dipasang) tidak diberi snapshot palsu: untuk bulan di luar jendela,
kode hanya membaca `StoreTutup.Ambil` dan tidak memanggil `StatusPeriode`, karena `StatusPeriode` akan membuat kunci
otomatis dari kunjungan di memori yang sudah kosong, yaitu snapshot berisi 0 yang tidak benar.

## Isian Formulir 10 (POST)

`POST /rme/laporan/formulir-10/isian` memakai aturan bulan yang sama dengan layar: tanpa `bulan` berarti bulan berjalan.
Bulan tidak valid, belum tiba, atau di luar jendela 3 bulan ditolak (422) dengan pesan dan isian tidak disimpan.

## Parameter tidak valid

`?bulan=` harus persis `YYYY-MM`. Format lain, bulan 00 atau 13, dan bulan yang belum tiba tidak menimbulkan galat dan
tidak dipantulkan ke halaman. Layar memakai bawaan formulir dan menampilkan "Bulan yang diminta tidak dikenal atau belum
tiba". Bulan valid yang sangat lama (mis. 2019-01) bukan galat; hasilnya empty state.

## Batas yang diketahui

- Bulan dua bulan lalu bisa kehilangan satu sampai dua hari pertama, karena jendela 90 hari tidak selalu mencakup
  seluruh bulan itu. Ini sudah demikian sebelum perubahan ini dan baru teratasi oleh rancangan jangka panjang
  (`docs/rancangan-laporan-jangka-panjang.md`).
- Formulir 1, 20, dan laporan tahunan lain belum bisa dihitung dari kunjungan. Lihat dokumen rancangan.
- Halaman Formulir 5, 15, 19, PWS, dan rekap wilayah masih mengganti bulan di luar jendela dengan bulan lalu (pemilih
  menunjukkan bulan yang sebenarnya tampil). Perilaku empty state baru hanya dipasang pada Formulir 10, 11, 13, dan 14.
