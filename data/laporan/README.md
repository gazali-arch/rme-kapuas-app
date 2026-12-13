# Data laporan berversi

## `formulir-10.csv`: baris Formulir 10 (Laporan Bulanan Pelayanan Puskesmas)

Ditranskripsi dari Lampiran Permenkes 31/2019 tentang Sistem Informasi Puskesmas (halaman gambar Formulir 10,
`rme-kapuas-referensi/regulasi/permenkes-31-tahun-2019.pdf`). Kolom:

| Kolom | Isi |
|---|---|
| `versi` | `PMK31-2019` |
| `bagian` | nomor romawi bagian (I–V); pada baris judul, `bagian` ditulis ke kolom No |
| `no` | nomor sesuai lampiran |
| `kegiatan` | nama kegiatan sesuai lampiran (wajib terisi) |
| `satuan` | satuan yang dicantumkan lampiran (mis. `orang`, `hari`); kosong bila tidak ada |
| `kolom` | `judul` (baris judul bagian), `jumlah` (satu angka), atau `baru_lama` (kolom Baru dan Lama) |
| `sumber` | kunci perhitungan otomatis, atau `isian` bila data belum tercatat di RME dan diisi Puskesmas; baris judul tanpa sumber |
| `definisi` | definisi operasional dari Tabel 10 Tata Cara Pengisian (Lampiran II PMK 31/2019), disalin apa adanya; ditampilkan sebagai tombol "?" di samping baris. Kosong bila lampiran menulis "Cukup jelas" |

Pemuat (`internal/modules/laporan/formulir10.go`) menolak CSV yang tidak konsisten: baris `jumlah`/`baru_lama` wajib
berisi `isian`, salah satu kunci di bawah, atau berawalan `lab:`/`tindakan:`. Kunci yang dikenal `HitungF10`:

| Kunci | Perhitungan |
|---|---|
| `kunjungan` | kunjungan pertama pasien di unit pada tahun berjalan = Baru, berikutnya = Lama (menurut data yang termuat) |
| `kunjungan_jkn` | kunjungan penjamin BPJS (kolom Baru) |
| `kunjungan_asuransi_lain` | kunjungan penjamin selain BPJS/UMUM (kolom Baru) |
| `rujuk_ranap` | rencana tindak lanjut "Rujuk ke rawat inap" |
| `rujuk_fkrtl` | rencana tindak lanjut "Rujuk ke FKRTL" |
| `rujuk_ptm` | rujuk FKRTL dengan diagnosis kategori PTM (I10–I15, E10–E14, I20–I25, I60–I69, J44, J45, C00–C97) |
| `rujuk_gigi` | rujuk FKRTL dari poli Gigi; rujukan pertama pasien pada bulan = Baru, berikutnya = Lama (aturan sama dengan `tindakan:<kode>`; Tabel 10 tidak mendefinisikan Baru/Lama bagian III, lihat `docs/catatan-selisih-pmk31.md`) |
| `resep_rajal` | kunjungan selesai yang memiliki resep |
| `kasus_ispa` | kasus ISPA non-pneumonia: kategori J00, J01, J04, J05, J06, J10, J11 tanpa pneumonia J12–J18 (Tabel 10 butir V.5) |
| `ab_ispa` | kasus ISPA non-pneumonia yang resepnya memuat antibiotik |
| `kasus_diare` | kasus diare non-spesifik (kategori A09 dan K52, Tabel 10 butir V.6) |
| `ab_diare` | kasus diare non-spesifik yang resepnya memuat antibiotik |
| `kasus_myalgia` | kasus myalgia (kode berawalan M79.1) |
| `injeksi_myalgia` | kasus myalgia yang mendapat injeksi (tindakan `INJEKSI` atau bentuk sediaan resep "injeksi") |
| `item_obat` | jumlah item semua resep rawat jalan |
| `tindakan:<kode>` | kuantitas tindakan per kode; kemunculan pertama tiap pasien pada bulan = Baru, berikutnya = Lama (CSV memakai `tindakan:CABUT_TETAP`, `tindakan:CABUT_SULUNG`, `tindakan:SCALING`) |
| `lab:<kelompok>` | pemeriksaan laboratorium tervalidasi per kelompok, dipasok modul Lab (CSV memakai `hematologi`, `kimia_klinik`, `urinalisa`, `mikrobiologi`, `imunologi`, `tinja`) |

Rujukan, resep, lab, dan tindakan hanya dihitung dari kunjungan yang pemeriksaannya sudah selesai. Pada ekspor XLSX,
baris isian dibiarkan kosong untuk diisi Puskesmas, sedangkan baris otomatis bernilai nol tetap ditulis 0 (Zero
Reporting). Nomor 5, 6, 7 pada bagian V masing-masing dipakai dua baris di lampiran (penggunaan antibiotik dan
jumlah kasusnya); CSV mempertahankan nomor lampiran.

## `formulir-05.csv`: kolom Formulir 5 (Laporan Bulanan Imunisasi)

Urutan kolom mengikuti instrumen Formulir 5 Lampiran Permenkes 31/2019 (kolom 3–62) dan definisi Tabel 5. Kolom:

| Kolom | Isi |
|---|---|
| `versi` | `PMK31-2019` |
| `kolom` | kode kolom (unik) |
| `judul` | judul kolom |
| `jenis` | `sasaran` (dibaca dari tabel sasaran `data/wilayah/sasaran-desa.csv` menurut tahun laporan) atau `antigen` (dihitung dari Kunjungan Sehat yang selesai) |
| `vaksin`, `dosis` | kode vaksin di `data/klinis/vaksin-program.csv` dan dosis ke-n (kosong = dosis berapa pun) |
| `umur_min`, `umur_max` | batas umur saat imunisasi, termasuk kedua batas, dalam `umur_satuan` |
| `umur_satuan` | `hari`, `bulan` (bulan penuh), atau `tahun` (tahun penuh) |
| `jk` | `P` bila hanya perempuan (WUS); kosong bila laki-laki dan perempuan |
| `tampil` | `lpj` (L, P, Jml) atau `jml` (satu kolom, seperti Td pada WUS) |
| `kelompok_sasaran` | untuk `jenis=sasaran`: kode kelompok di `data/wilayah/sasaran-kelompok.csv`; kosong bila KMK tidak memuat kelompok itu (sasaran Baduta 18–24 bulan), maka kolom tampil "–" dan kosong di Excel |

Bayi 0–11 bulan memakai umur dalam hari. IPV dihitung mulai umur 120 hari (4 bulan, Tabel 5 butir 14). Baduta (DPT-HB-Hib 4 dan
Campak/MR 2) memakai 18–24 bulan penuh; WUS (Td1–Td5) memakai perempuan 15–39 tahun penuh. Imunisasi Dasar Lengkap
(`IDL`) dihitung saat bayi mendapat Campak/MR dan riwayatnya sudah memuat HB0, BCG, Polio 1–4, dan DPT-HB-Hib 1–3 (IPV
bukan syarat).

## `formulir-11.csv`: daftar penyakit LB-1 (Formulir 11, Laporan Bulanan Kesakitan Umum)

Ditranskripsi dari Lampiran Permenkes 31/2019 tentang Sistem Informasi Puskesmas (halaman gambar Formulir 11,
`rme-kapuas-referensi/regulasi/permenkes-31-tahun-2019.pdf`). Kolom:

| Kolom | Isi |
|---|---|
| `versi` | `PMK31-2019` |
| `jenis` | `kelompok` (A–O), `penyakit`, atau `sub` (a, b, c di bawah penyakit); penyakit tanpa kode menjadi judul induk |
| `no` | nomor sesuai lampiran |
| `nama` | jenis penyakit sesuai lampiran |
| `icd10` | kode sesuai lampiran, dipisah `;` bila lebih dari satu |
| `catatan` | perbaikan penulisan atau keanehan kode yang perlu diketahui |
| `definisi` | definisi operasional dari Tabel 11 Tata Cara Pengisian, disalin apa adanya; ditampilkan sebagai tombol "?". Lampiran menulis definisi baku ("Diagnosis ditetapkan sesuai Panduan Praktik Klinis ...") pada sel yang menyatu per kelompok, jadi definisi itu dipasang pada baris kelompok; baris yang punya definisi tambahan sendiri (mis. TB ekstra paru, Hepatitis C, gangguan psikiatri, diabetes melitus) membawa definisinya sendiri |

Aturan pencocokan diagnosis ke baris (`internal/reporting`):
- Kode lampiran berlaku untuk kode itu dan turunannya: `B37.9` mencakup `B37.9`; `A18` mencakup `A18` dan `A18.x`.
- `F40#` berarti semua kode berawalan `F40`; `F80-90#` berarti kategori F80 sampai F90.
- Bila beberapa baris cocok, baris yang kodenya paling spesifik menang (mis. `B35.4` ke Tinea corporis, `B35.8` ke
  Dermatofitosis). Bila dua baris memakai kode yang persis sama di lampiran (glaukoma akut/kronis H40.2, fraktur
  terbuka/tertutup S52.9, dua erupsi obat L27.0, artritis reumatoid/polimialgia M53.3), kasus dihitung di baris
  pertama. Pembedaan memerlukan kode yang berbeda di daftar resmi berikutnya.
- Diagnosis yang tidak tercantum (mis. ISPA J06, kanker payudara selain C50.9) tidak hilang: masuk kelompok
  **P. LAINNYA** per kategori ICD-10 3 karakter.
- Blok Z00–Z99 dikecualikan (AGENTS 8B.C.1), **kecuali Z21** (HIV/AIDS tanpa komplikasi) yang tercantum sendiri di
  Formulir 11.

Perbaikan penulisan dari lampiran: `K.35.9` → `K35.9`, `H.54` → `H54`, `C69.21` → `C69.2`, `O9212` → `O92.1`,
`O92.02` → `O92.0` (lampiran memakai gaya ICD-10-CM; SATUSEHAT memakai ICD-10 WHO). Kode yang tampak tidak lazim
tetapi tertulis demikian di lampiran (Leukemia D55, Limfadenitis B70, Penyakit ginjal kronik N03, Artritis reumatoid
M53.3) dibiarkan dan diberi catatan; perubahan menunggu konfirmasi Dinkes.

Kasus baru dan lama mengikuti status yang dicatat pemeriksa pada diagnosis (Tabel 14 PMK 31/2019, lihat `docs/rencana-laporan.md`). Kolom laporan mengikuti lampiran: kasus baru per 10 kelompok umur (0–7 hr, 8–28 hr, 1–11 bl, 1–4, 5–9, 10–14, 15–19,
20–44, 45–59, >59 th), jumlah kasus baru L, P, JML, lalu kasus lama L, P, JML.

## `formulir-13.csv`: daftar penyakit Formulir 13 (Laporan Bulanan Kesakitan Gigi dan Mulut)

Ditranskripsi dari Lampiran Permenkes 31/2019 tentang Sistem Informasi Puskesmas (halaman gambar Formulir 13,
`rme-kapuas-referensi/regulasi/permenkes-31-tahun-2019.pdf`). Kolom sama dengan `formulir-11.csv` di atas; seluruh
13 baris bertipe `penyakit` (tanpa kelompok/sub).

Aturan pencocokan mengikuti Formulir 11 (`internal/reporting`), dengan dua pembeda:
- Kelompok umur memakai 10 interval tahun Formulir 13 (`reporting.KelompokUmurGigi`): 0–4, 5–6, 7–11, 12, 13–14,
  15–18, 19–34, 35–44, 45–64, >64 th (bukan 10 kelompok umur LB-1).
- Hanya kunjungan Poli Gigi yang dihitung (sumber data Tabel 13: Register Rawat Jalan Gigi dan Mulut), dan hanya diagnosis
  gigi dan mulut: kode pada daftar di atas, atau kategori ICD-10 K00–K14 lainnya (masuk **LAINNYA** per kategori 3
  karakter). Diagnosis yang sama dari poli lain tidak masuk Formulir 13.
- Kolom `definisi` berisi definisi operasional Tabel 13 (tombol "?").

Perbaikan penulisan dari lampiran: `R.51` → `R51` (Nyeri orofasial). Blok Z00–Z99 juga dikecualikan seperti pada
Formulir 11. Kolom laporan sama dengan Formulir 11 (kasus baru per 10 kelompok umur, jumlah kasus baru L, P, JML,
kasus lama L, P, JML) dengan kelompok umur di atas.

## `formulir-01.csv`, `formulir-02.csv`, `formulir-03.csv`, `formulir-20.csv`: formulir isian Puskesmas (Formulir 1, 2, 3, 20)

Ditranskripsi dari Lampiran Permenkes 31/2019 (Formulir 1 Data Dasar Puskesmas tahunan, Formulir 2 Promosi Kesehatan
bulanan, Formulir 3 Kesehatan Lingkungan bulanan, Formulir 20 Laporan Tahunan Program). Datanya belum tercatat di RME,
sehingga angka dan pilihannya diisi Puskesmas; baris berjenis `otomatis` dibaca dari data berversi (lihat di bawah).
Yang boleh mengisi adalah peran aktif yang memegang izin `laporan.isi` (`auth.IzinIsiLaporan`, diperiksa fungsi
`BolehIsi` di `internal/modules/laporan/isian.go`). Menurut matriks peran di `internal/platform/auth/izin.go`, izin itu
dimiliki `kapus`, `admin_puskesmas`, dan `pj_klaster`; peran lain (termasuk `dinkes_bidang`) hanya melihat. Pemuat:
`internal/modules/laporan/formisian.go` (fungsi `MuatFormIsian`). Kolom:

| Kolom | Isi |
|---|---|
| `versi` | `PMK31-2019` |
| `kunci` | penanda baris unik dalam satu berkas (mis. `1.a`, `A.1.8`); dipakai sebagai kunci simpan isian, JANGAN diubah setelah dipakai |
| `jenis` | `judul`, `angka`, `pilihan`, `desa`, `daftar`, `otomatis`, atau `catatan` |
| `label` | teks baris sesuai lampiran (wajib terisi) |
| `satuan` | satuan dari lampiran (mis. `buah`, `orang`); boleh kosong |
| `kolom` | untuk `angka`, `desa`, dan `daftar`: judul kolom dipisah titik koma; kosong berarti satu kolom `Jumlah` |
| `pilihan` | untuk `pilihan`: opsi dipisah titik koma, minimal dua (mis. `Ya;Tidak`); untuk `otomatis`: kunci sumber nilai; untuk `daftar`: sumber master sarana |
| `definisi` | definisi operasional dari Tabel Tata Cara Pengisian (Lampiran II PMK 31/2019), disalin apa adanya; ditampilkan sebagai tombol "?" di samping baris. Boleh kosong. Kolom ke-8 ada di baris pertama keempat berkas; pemuat membacanya bila baris punya lebih dari 7 kolom (`len(r) > 7`) |

Jenis baris:

| Jenis | Isi |
|---|---|
| `judul` | judul bagian, tanpa isian |
| `angka` | satu baris angka, satu atau beberapa kolom |
| `pilihan` | satu pilihan dari daftar opsi |
| `desa` | tabel dengan baris per desa wilayah kerja (dari `data/wilayah/wilayah-kerja.csv`) dan baris JUMLAH |
| `daftar` | tabel satu baris per sarana dari master sarana (lihat "Sumber otomatis tambahan" di bawah) |
| `otomatis` | nilai dibaca dari data berversi, bukan diisi pengguna; kunci sumbernya ditulis di kolom `pilihan`. Berlaku untuk satu Puskesmas: di lingkup kabupaten nilainya kosong sehingga tampil "–" (`nilaiOtomatis` mengembalikan teks kosong bila lingkup bukan satu Puskesmas). Pemuat menolak kunci yang tidak ada di daftar di bawah |
| `catatan` | bagian lampiran yang belum dapat diisi di aplikasi (tampil dengan tanda `Menyusul`) |

Kunci sumber `otomatis` yang dikenal (`sumberOtomatis` dan `nilaiOtomatis` di `internal/modules/laporan/formisian.go`).
Nilai kosong tampil "–":

| Kunci | Nilai |
|---|---|
| `puskesmas_nama` | nama Puskesmas (`data/wilayah/puskesmas.csv`) |
| `puskesmas_kode` | kode Puskesmas |
| `puskesmas_alamat` | alamat Puskesmas |
| `puskesmas_kecamatan` | kecamatan Puskesmas |
| `puskesmas_kabupaten` | bagian kedua dari belakang pada alamat yang dipisah ", " (kabupaten); kosong bila alamat kurang dari dua bagian |
| `puskesmas_provinsi` | bagian terakhir alamat (provinsi); kosong bila alamat kurang dari dua bagian |
| `puskesmas_koordinat` | "lintang, bujur" Puskesmas; kosong bila salah satunya tidak ada |
| `kategori_wilayah` | karakteristik wilayah Puskesmas (kolom karakteristik di `puskesmas.csv`) |
| `kategori_kemampuan` | kemampuan Puskesmas (kolom kemampuan di `puskesmas.csv`, mis. Rawat Inap) |
| `jumlah_desa` | jumlah desa/kelurahan wilayah kerja menurut `data/wilayah/wilayah-kerja.csv`; kosong bila tidak ada desa |
| `jumlah_penduduk` | jumlah penduduk (laki-laki ditambah perempuan) semua desa wilayah kerja menurut `data/wilayah/penduduk-desa.csv` untuk tahun laporan (data ada untuk 2027–2030); kosong ("–") bila satu desa saja tidak punya data tahun itu |
| `jumlah_pustu` | jumlah Pustu di desa wilayah kerja menurut master UPKDK (`upkdk:Pustu`) |
| `jumlah_poskesdes` | jumlah Poskesdes menurut master UPKDK (`upkdk:Poskesdes`) |
| `jumlah_polindes` | jumlah Polindes menurut master UPKDK (`upkdk:Polindes`) |
| `jumlah_posyandu` | jumlah Posyandu menurut master Posyandu (`posyandu`) |
| `jumlah_sd` | jumlah sekolah jenjang SD menurut master sekolah (`sekolah:sd`) |
| `jumlah_sltp` | jumlah sekolah jenjang SLTP (`sekolah:sltp`) |
| `jumlah_slta` | jumlah sekolah jenjang SLTA (`sekolah:slta`) |

Kunci `jumlah_pustu` sampai `jumlah_slta` kosong bila master sarana belum termuat.

Judul kolom boleh diberi rumus setelah tanda sama dengan, dengan nomor kolom (mulai 1) dalam baris yang sama:

- `Total=1+2+3`: jumlah kolom 1, 2, 3.
- `Cakupan (%)=2/1`: kolom 2 dibagi kolom 1 dikali 100, satu desimal; kosong bila penyebut 0 atau belum diisi.

Kolom rumus dihitung aplikasi dan tidak diisi pengguna. Rumus yang merujuk nomor kolom di luar baris ditolak saat
server mulai.

Bagian yang masih `catatan` pada Formulir 2, 3, dan 20 adalah alamat, sumber pembiayaan, dan kegiatan tiap UKBM serta UKBM
lain (Formulir 2, A.2.3) dan daftar nama mitra kemitraan (Formulir 20, 1.c): keduanya isian teks yang belum didukung.
Daftar UKBM (Posyandu, Poskesdes, Polindes) dan imunisasi anak sekolah per sekolah sudah berjenis `daftar`.

### Formulir 1 (`formulir-01.csv`)

Formulir tahunan (`Periode: "tahunan"`; kunci rute `/rme/laporan/formulir-1`). Bagian III.B disusun menurut klaster
Permenkes 19/2024 Pasal 40 sampai 44, bukan UKM Esensial, UKM Pengembangan, dan UKP seperti lampiran PMK 31/2019.
Bagian F (data pegawai) dan G (peralatan), serta isian teks dan tanggal (desa/kelurahan, kode pos, telepon, fax, email,
tanggal dan nomor SK izin, registrasi, dan akreditasi), belum didukung: baris itu berjenis `catatan` dan tampil
"Menyusul". Rincian ada di `docs/catatan-selisih-pmk31.md`, bagian "Formulir 1 Data Dasar".

## Sumber otomatis tambahan pada formulir isian

- Kolom `Judul=sasaran:<kelompok>[:L|:P]`: dibaca dari `data/wilayah/sasaran-desa.csv` per desa dan tahun laporan.
- Kolom `Judul=master:<sumber>`: jumlah sarana di desa itu dari master sarana (`upkdk:Pustu`, `upkdk:Poskesdes,Polindes`,
  `posyandu`, `sekolah:sd`, `sekolah:sltp`, `sekolah:slta`).
- Rumus persen dapat menjumlah lebih dulu: `% T=3+4/1+2` berarti (kolom 3 + kolom 4) dibagi (kolom 1 + kolom 2).
- Jenis baris `daftar`: tabel satu baris per sarana dari master (sumber ditulis di kolom `pilihan`, mis. `sekolah:sd`,
  `posyandu`); lingkup kabupaten menampilkan satu baris per Puskesmas.
- Kunci otomatis `jumlah_pustu`, `jumlah_poskesdes`, `jumlah_polindes`, `jumlah_posyandu`, `jumlah_sd`, `jumlah_sltp`,
  `jumlah_slta` membaca jumlah sarana wilayah kerja Puskesmas.
