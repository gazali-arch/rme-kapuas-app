# Catatan selisih laporan dengan Tata Cara Pengisian PMK 31/2019

Hasil pencocokan Formulir 5, 10, 11, 13, dan 15 dengan Tabel 5, 10, 11, 13, dan 15 (transkripsi di
`rme-kapuas-referensi/regulasi/permenkes-31-2019-tata-cara-pengisian.md`) serta halaman instrumen formulir di PDF
lampiran. Catatan ini memuat hal yang belum dapat diputuskan dari lampiran atau pedoman proyek. Tiap butir menunggu
keputusan Puskesmas atau Dinkes Kab. Kapuas; prototipe tetap berjalan dengan perilaku sementara yang tertulis.

## Sudah diselaraskan

| Formulir | Perubahan |
|---|---|
| 5 | Kolom Baduta (sasaran, DPT-HB-Hib 4, Campak/MR 2) dan WUS (sasaran, Td1–Td5) ditambahkan sesuai instrumen. IPV dihitung mulai 4 bulan (Tabel 5 butir 14). Kolom sasaran ada di Excel dan kosong. |
| 10 | Rujukan gigi (III.7) kini mengisi kolom Baru dan Lama. Tombol "?" definisi operasional. Bagian II (rawat inap) otomatis dari modul Rawat Inap; cara hitung dan hal yang perlu konfirmasi di `docs/catatan-rawat-inap.md`. |
| 11, 13 | Tombol "?" definisi operasional (Tabel 11 dan 13). |
| 13 | Hanya kunjungan Poli Gigi yang dihitung (sumber data Tabel 13: Register Rawat Jalan Gigi dan Mulut). |
| 15 | Umur ditulis menurut ulang tahun terakhir (bayi di bawah 1 tahun tertulis "0 th"). |

## Belum diputuskan

Perilaku sementara tertulis di kolom kedua. Tidak ada perubahan kode untuk butir ini sampai ada jawaban.

| No | Formulir | Hal | Perilaku sementara | Yang perlu diputuskan |
|---|---|---|---|---|
| 1 | 10 | Penjamin hanya `UMUM` atau `BPJS`. Tabel 10 butir I.2 dan I.3 menghitung menurut sumber pembiayaan, termasuk "Kartu Sehat" (pada JKN atau pada asuransi lain), tanpa menyebut SKTM atau Jamkesda. | I.3 selalu 0. Pasien SKTM/Jamkesda tercatat `UMUM`, tidak masuk I.2 maupun I.3. | Apakah SKTM/Jamkesda Pemda Kapuas dibiayai lewat premi JKN (masuk I.2) atau di luar JKN (masuk I.3). Setelah itu loket perlu pilihan penjamin tambahan. |
| 2 | 10 | Baru/Lama pada tindakan dan rujukan gigi (bagian III). Tabel 10 menulis "Cukup jelas" tanpa definisi Baru/Lama. | Pasien pertama pada bulan itu = Baru, berikutnya = Lama. Berbeda dengan I.1 yang memakai tahun. | Apakah bagian III mengikuti kunjungan baru/lama tahunan seperti I.1. |
| 3 | 10 | Daftar kode PTM untuk I.5 tidak ada di Tabel 10 (hanya "penyakit tidak menular bermasalah"). | I10–I15, E10–E14, I20–I25, I60–I69, J44, J45, C00–C97. | Daftar kode PTM resmi dari Dinkes atau pedoman Posbindu PTM. |
| 4 | 10 | Kasus ISPA, diare, myalgia, rujukan, dan resep dihitung per kunjungan. Tabel 10 menulis "jumlah pasien". | Satu pasien dengan dua kunjungan terhitung dua kali. | Apakah dihitung per pasien per bulan. |
| 5 | 11 | Definisi Gangguan Psikotik (ODGJ berat) di Tabel 11 menyebut kasus baru adalah pertama kali didiagnosis ODGJ berat pada bulan itu, dan kasus lama sudah didiagnosis pada bulan sebelumnya dan masih hidup. Ini berbeda dari aturan episode sakit Tabel 14 yang dipakai aplikasi. | Memakai status baru/lama yang dicatat pemeriksa (Tabel 14), sama dengan baris lain. | Apakah baris Gangguan psikotik memakai aturan khusus ini. |
| 6 | 11, 13 | Sumber data lampiran mencakup rawat inap, Pustu, Puskesmas Keliling, bidan desa, dan pos KLB. | Hanya rawat jalan Puskesmas karena modul rawat inap dan Pustu belum ada. | Menunggu modul rawat inap dan master Pustu. |
| 7 | 15 | Tempat meninggal. Tabel 15 menyebut kategori: puskesmas, rumah sakit, rumah, di jalan, DoA, faskes lain. | Teks "Unit (Poli)". Hanya kematian saat pemeriksaan yang dapat dicatat. | Apakah perlu pilihan tempat meninggal dan pencatatan kematian di luar kunjungan (Register Kematian Puskesmas). |
| 8 | 15 | Tanggal meninggal memakai waktu pemeriksaan selesai. | Tanggal kematian tidak diisi terpisah. | Ikut keputusan butir 7. |
| 9 | 15 | Sebab dasar kematian. Tabel 15 menyebut penyakit awal dalam rangkaian sebab kematian, dengan kode ICD. | Diagnosis pertama pada pemeriksaan. | Apakah dokter perlu mengisi sebab dasar tersendiri dan kode ICD wajib terisi. |

## Pendekatan yang perlu diketahui

- **HB0 <24 jam (Formulir 5):** jam lahir tidak tercatat, jadi dihitung sebagai imunisasi pada hari yang sama dengan tanggal lahir.
- **Baduta 18–24 bulan (Formulir 5):** dihitung dalam bulan penuh, batas bawah dan atas termasuk. Umur tepat 24 bulan sampai
  sebelum 25 bulan ikut terhitung.
- **WUS (Formulir 5):** Td dihitung untuk perempuan 15–39 tahun penuh, termasuk ibu hamil. Lampiran menyebut "berdasarkan hasil
  skrining"; aplikasi belum mencatat hasil skrining status imunisasi.
- **Sasaran Formulir 5:** dibaca dari tabel sasaran KMK 920/2025 (`data/wilayah/sasaran-desa.csv`) menurut tahun laporan,
  tersedia 2027–2030; laporan tahun 2026 menampilkan "–". Sasaran bayi memakai kelompok "Bayi (0 tahun)", surviving infant
  memakai "Surviving infant", WUS memakai "Wanita usia subur (15–49 tahun)". Sasaran Baduta (Tabel 5 butir 17: anak 18–24
  bulan) tidak ada di KMK (yang ada: Baduta 0–1 tahun, Balita 12–23 bulan, anak 1–2 tahun), jadi dibiarkan kosong sampai
  Dinkes menetapkan kelompok yang dipakai. Sasaran tahunan ditampilkan sama pada setiap bulan.
- **Total sasaran desa vs baris 3 KMK:** jumlah semua desa berbeda tipis dari baris 3 berkas sumber (angka kabupaten);
  aplikasi memakai angka per desa.
- **Kunjungan baru I.1:** dihitung dari data yang termuat di aplikasi pada tahun berjalan.

## Formulir 1 Data Dasar

Formulir 1 (28 halaman lampiran) memakai mesin formulir isian (`data/laporan/formulir-01.csv`, tahunan). Urutan dan
nomor mengikuti halaman instrumen; definisi "?" dari Tabel 1.

- **Bagian III.B disusun menurut klaster Permenkes 19/2024 (Pasal 40–44)**, bukan UKM Esensial, UKM Pengembangan, dan UKP
  seperti lampiran PMK 31/2019: Klaster 1 Manajemen (9 kegiatan Pasal 41), Klaster 2 Ibu dan Anak, Klaster 3 Dewasa dan
  Lanjut Usia (sasaran, pelayanan komprehensif menurut siklus hidup, pemantauan situasi kesehatan sampai desa, pembinaan
  jejaring: Pasal 42), Klaster 4 Penanggulangan Penyakit Menular dan Kesehatan Lingkungan (Pasal 43), Lintas Klaster
  (7 dukungan pelayanan, Pasal 44). Kunjungan keluarga (PIS-PK) tetap dari lampiran. Pelayanan lampiran yang belum disebut
  Pasal 40–44 (promosi kesehatan, kesehatan lingkungan, KIA/KB, gizi, pencegahan penyakit, tradisional, olah raga, indera,
  kerja, haji, rawat jalan, satu hari, di rumah, keperawatan kesehatan masyarakat) dipertahankan di butir 7 sampai Dinkes
  menetapkan pemetaannya ke klaster.
- **Baris otomatis** (dibaca dari data berversi, bukan diisi): nama dan kode Puskesmas, alamat, kecamatan, kabupaten,
  provinsi, koordinat, kategori wilayah dan kemampuan (`puskesmas.csv`), jumlah desa (`wilayah-kerja.csv`), dan jumlah
  penduduk (`penduduk-desa.csv`, KMK 920/2025; tersedia 2027–2030, laporan tahun lain tampil "–"). Hanya untuk lingkup satu
  Puskesmas.
- **Menyusul (isian teks atau tanggal belum didukung; tabel isian hanya menyimpan angka):** desa/kelurahan, kode pos,
  telepon, fax, email, izin penyelenggaraan, registrasi, dan akreditasi (tanggal, nomor SK, penerbit, masa berlaku).
- **Menyusul:** jumlah dana kapitasi per tahun (rupiah) karena melebihi batas isian angka 1.000.000 aplikasi.
- **Menyusul (data per orang atau per alat):** bagian F Sumber Daya Manusia Kesehatan (Formulir Data Kepegawaian, data
  pribadi per pegawai) dan bagian G Daftar peralatan (per alat).
- **Menyusul (ditentukan Puskesmas pada lampiran):** Sasaran Program A butir penduduk menurut kelompok umur dan jenis
  kelamin ("Umur ...") dan menurut pekerjaan ("..."). Kolom lain bertanda "... dst" pada pendidikan belum dimuat.
- **Satuan seperti tercetak di lampiran:** jumlah genset yang berfungsi (III.D.2.a.4) tercetak "watt" pada formulir; dicatat
  apa adanya.
- **Pilihan jawaban ganda** ("bisa lebih dari satu"): setiap pilihan menjadi satu baris Ya/Tidak.
- **Ruangan (III.D.1.v):** kolom ketersediaan, tahun pendirian, tahun renovasi, dan kondisi diisi sebagai angka sesuai kode
  lampiran (1 ada, 2 tidak ada; kondisi 1 sampai 4).

## Bagian lipat dan penanda kelengkapan (formulir isian)

Formulir isian (Formulir 1, 2, 3, 20 dan formulir isian berikutnya) menampilkan bagian yang dapat dilipat. Satu bagian
dimulai dari baris judul berkunci sampai dua tingkat (mis. `A`, `III.B`) dan isinya muncul setelah judul diklik. Tiap bagian
diberi penanda lembut dan keterangan kata: merah (belum ada yang diisi), kuning (sebagian), hijau (lengkap); sel rumus tidak
dihitung, bagian tanpa sel isian tidak diberi penanda. Di atas formulir ada ringkasan kelengkapan dan daftar bagian yang
belum lengkap. Isian tetap disimpan semua sekaligus walaupun bagiannya sedang tertutup.

## Rencana: menghubungkan isian tahunan ke e-PKP (belum dikerjakan)

Sebagian isian Formulir 1 sudah dikelola di e-PKP sehingga Puskesmas tidak perlu mengisi dua kali. Kandidat (perlu dicocokkan
dengan data e-PKP sebelum dipetakan): dokumen perencanaan dan penggerakan (III.A.1, III.A.2), hasil penilaian kinerja
(III.A.3 dan III.A.5), dan akreditasi (I.3). Cara yang sesuai AGENTS Bagian 12 butir 2: pertukaran agregat non-identitas lewat
Internal API dengan kode indikator e-PKP, bukan salinan data. Hal yang perlu diputuskan: (1) isian mana saja yang sumber
resminya e-PKP; (2) arah pertukaran (e-PKP ke RME saja, atau dua arah); (3) tempat e-PKP berjalan setelah server RME ada.
## Formulir 4, 6, 7, 8, 9 (formulir isian bulanan)

Formulir 4, 6, 7, 8, dan 9 memakai mesin formulir isian (`data/laporan/formulir-04.csv` dan seterusnya). Label dan urutan
baris mengikuti halaman instrumen lampiran; definisi "?" dari Tabel 4, 6, 7, 8, dan 9.

- **Formulir 4 (gizi, KIA, kesehatan anak, lansia):** instrumen berkolom per desa; aplikasi menampilkannya sebagai tabel
  desa (baris) × kegiatan (kolom) per program, dengan baris JUMLAH yang dihitung. Usaha Kesehatan Sekolah memakai kolom Kelas 1,
  Kelas 7, Kelas 10, dan Jumlah (kolom abu-abu pada lampiran tidak diberi pembatas). Definisi pada tombol "?" tiap tabel
  menggabungkan definisi tiap kolom.
- **Label mengikuti instrumen, bukan Tabel.** Pada beberapa baris Formulir 6, tulisan Tabel berbeda dari instrumen:
  butir B.6 sampai B.12 (DBD: instrumen menyebut sekolah, RS/puskesmas/klinik, dan tempat umum lainnya, Tabel menyebut
  kelompok lain) dan H.7 (kusta default: instrumen "PB", Tabel "PB dan MB"). Baris yang labelnya tidak sama dengan Tabel
  tidak diberi definisi "?" (B.6 sampai B.10, B.12, E.8 pada Formulir 6; satu definisi dipakai untuk B.11).
- **Persentase (Formulir 7 A.2)** diisi sebagai bilangan bulat; hasil hitung otomatis dari sasaran perempuan 30–50 tahun
  (KMK 920/2025 memuat kelompok itu) belum dikerjakan.
- **Formulir 9 butir 1.d** (jenis kasus penyakit pada pekerja, "Kasus ...") ditentukan Puskesmas, belum dapat diisi di aplikasi.
- **Pengambilan otomatis dari RME menyusul** untuk baris yang bersumber dari kunjungan (mis. diagnosis malaria, TB, diare pada
  Formulir 6; ANC dan persalinan pada Formulir 4 menunggu modul persalinan). Sampai itu ada, seluruh baris diisi Puskesmas.

### Formulir yang belum dibuat

- **Formulir 12 (kesakitan menurut gejala, penyebab, atau kondisi):** baris seperti "diare dengan dehidrasi ringan-sedang" dan
  "pneumonia berat" ditetapkan dari tanda klinis (dehidrasi, tarikan dinding dada), bukan dari kode ICD-10 saja, dan kolom "Kode
  unik" di lampiran tidak dijelaskan di Tabel 12. Perlu pemetaan kode unik dari Dinkes dan isian tanda klinis di ruang periksa.
- **Formulir 18 (W1, KLB 24 jam):** laporan insidental berisi uraian penyelidikan; belum ada rancangan isian.
- **Formulir 19 (kelahiran):** menunggu modul persalinan.

## Formulir 17 (W2) dan Buku Pedoman SKDR

Formulir 17 memakai mesin formulir isian dengan periode mingguan (`data/laporan/formulir-17.csv`). Jenis penyakit mengikuti
Daftar Prioritas Penyakit Potensial KLB (Lampiran 1 Buku Pedoman SKDR, `rme-kapuas-referensi/Buku Pedoman SKDR Penyakit
Potensial KLB atau Wabah.pdf`): 24 penyakit dengan kode SMS A sampai AC (tanpa I, O, dan X), ditambah X jumlah total kunjungan.
Tiap penyakit berisi tabel per desa dengan kolom Kasus (K) dan Meninggal (M) sesuai instrumen PMK, lalu jumlah total kunjungan
dan jumlah total meninggal per desa.

- **Minggu epidemiologi** dimulai hari Minggu dan berakhir Sabtu (Buku Pedoman SKDR). Nomor minggu memakai aturan minggu ke-1 =
  minggu yang memuat 4 Januari (aturan MMWR). Aturan nomor minggu tidak tertulis di bagian buku yang terbaca; perlu dicocokkan
  dengan aplikasi SKDR nasional. Pilihan bawaan adalah minggu lalu karena laporan dikirim awal minggu berikutnya.
- **Definisi kasus, masa inkubasi, kriteria KLB, dan nilai ambang batas** (Lampiran 2) belum ditranskripsi: teks PDF tersusun
  dua kolom sehingga ekstraksi otomatis tercampur. Tombol "?" tiap penyakit merujuk Lampiran 2. Transkripsi menyusul (sebaiknya
  di repo referensi, seperti Tata Cara Pengisian PMK 31/2019).
- **Kolom "Diperiksa laboratorium"** pada format W2 SKDR tidak ada di instrumen PMK; belum dimuat.
- **Baris "Minggu sebelumnya"** pada instrumen PMK belum dimuat (dapat dihitung dari isian minggu sebelumnya).
- **Menyusul:** pengambilan kasus otomatis dari diagnosis RME (perlu pemetaan penyakit SKDR ke diagnosis yang ditetapkan Dinkes,
  karena SKDR memakai definisi kasus sindromik, bukan kode ICD-10 saja), jumlah total kunjungan dari RME, peringatan (alert)
  menurut nilai ambang batas, dan format pesan SMS (mis. `#2#A10,B15,X110`).

## Tampilan formulir isian

- Judul anak (mis. "3. Jumlah perempuan usia 30–50 tahun dengan:" di bawah "A.") tetap di dalam bagian induknya. Judul induk
  tanpa isi (mis. "III. SUMBER DAYA PUSKESMAS") tampil sebagai judul biasa, dan anak-anaknya menjadi bagian lipat.
- Formulir bulanan yang bulan lalunya sudah ditutup buku langsung membuka bulan berjalan; bila bulan yang dipilih terkunci, ada
  tautan ke bulan berjalan. Isian yang sudah disimpan dapat diubah selama laporan belum ditutup buku.
- Tabel lebar (Formulir 5 dan tabel per desa) digeser di dalam kotaknya sendiri; Formulir 5 menahan baris judul dan kolom
  No/Desa saat digeser.
- Lipat bertingkat: bagian utama adalah judul tingkat teratas (mis. I, II, 1, 2, A); judul satu tingkat di bawahnya (mis.
  III.A, 5.a, A.3) dilipat di dalam induknya; baris setingkat sub-bagian sesudahnya (mis. 5.d) kembali ke induk; baris
  tingkat teratas tanpa judul (mis. Formulir 9 butir 3) tampil lepas. Formulir 10 dilipat per bagian I sampai V (penanda
  kelengkapan hanya untuk baris isian); Formulir 11 dilipat per kelompok A sampai O dengan jumlah kasus (tanpa warna
  merah/kuning/hijau karena angkanya otomatis). Formulir 13 tanpa kelompok tetap satu tabel. Lipat hanya di layar; unduhan
  Excel tetap memuat semua baris.

## Laporan Klaster (format Dinkes Kab. Kapuas)

Laporan Klaster memakai mesin formulir isian (`data/laporan/klaster-*.csv`), satu formulir per lembar format Dinkes di
`rme-kapuas-referensi/laporan/`: PWS KIA (ANC, Bersalin, ANC Terpadu, Data Bumil Komplikasi, Pelatihan), KB, Lansia
(Capaian dan Morbiditas), dan SPM Usia Produktif. Format Dinkes berbaris per Puskesmas; di aplikasi Puskesmas mengisi per desa
dan lingkup kabupaten menampilkan satu baris per Puskesmas (jumlah desanya), sehingga rekap Dinkes sama dengan format.

- **Kolom sasaran otomatis** dari tabel sasaran KMK 920/2025 per desa dan tahun laporan (tersedia 2027–2030): sasaran ibu hamil
  (PWS ANC, Komplikasi), sasaran ibu bersalin/nifas (PWS Bersalin), sasaran pra lansia 45–59, lansia 60+, dan lansia risiko
  tinggi 70+ (Lansia), dan target usia produktif 15–64 tahun (SPM Usia Produktif). Angka sasaran pada format 2026 dicocokkan
  dengan kelompok KMK tahun 2027 dan berselisih kecil (sekitar 0,5% untuk usia produktif, 2–5% untuk lansia) karena beda tahun.
- **Persen** dihitung bila pembaginya jelas: terhadap kolom sasaran (K4, TTD 90, ANC 6x/8x, persalinan nakes di faskes, KF1,
  KF4), komplikasi ditangani terhadap perkiraan komplikasi, dan SPM Usia Produktif total terhadap target (rumus terlihat dari angka
  format 2026). **Belum dihitung** karena pembaginya tidak tertulis: persen deteksi risiko tinggi dan rujukan risti (PWS ANC),
  persen KB aktif, KB pasca persalinan, dan KB pasca abortus, persen Posyandu lansia aktif, long term care, dan tenaga terlatih
  (tingkat kabupaten).
- **Diisi Puskesmas sampai ada angka berversi:** bumil risiko tinggi, sasaran bulin risiko tinggi, dan perkiraan bumil dengan
  komplikasi (biasanya persentase sasaran; AGENTS Bagian 8 melarang koefisien ditulis tetap, perlu tabel konstanta berversi Dinkes).
- **Kumulatif:** format KB dan kolom 4T PWS ANC bersifat kumulatif dari Januari; di aplikasi diisi angka kumulatif seperti pada
  format. Penjumlahan otomatis antarbulan menyusul.
- **Belum dimuat:** kolom "Laporan bulan/Pelaporan bulan" pada format (tanggal laporan) dan target bulanan di judul lembar PWS ANC.
- **Catin** (`Form Lap. Catin 2026 Kab. Kapuas.xlsm`) belum dibuat: buku kerja bermakro dengan banyak lembar (Form 1–7, review,
  form cepat) dan data per orang; perlu pembahasan bentuk laporannya.
- **Pengambilan otomatis dari RME menyusul** (mis. K1, K4, persalinan, KF dari modul KIA dan persalinan; KB dari kunjungan KB;
  lansia dari modul lansia).

## Master sarana (Langkah 6)

Master sarana wilayah kerja dimuat dari data berversi `data/wilayah/` (sumber `rme-kapuas-referensi/master-data/sarana/`):
`upkdk.csv` (295 Pustu, Poskesdes, Polindes; Keputusan Bupati Kapuas 22/DINKES/000/XII.2026), `posyandu.csv` (398 Posyandu
dari data Posyandu Dinkes 2026, dicocokkan ke kode desa menurut kecamatan dan nama desa; sama dengan hitungan referensi), dan
`sekolah.csv` (1.350 satuan pendidikan dengan kode desa). Kelompok jenjang SD/sederajat, SLTP/sederajat, dan SLTA/sederajat ada
di `jenjang-sekolah.csv` (SD/MI; SMP/MTs; SMA/MA/SMK). Halaman **Laporan > Data sarana** menampilkan rekap per desa atau per
Puskesmas.

- **Dipakai otomatis:** Formulir 1 III.E.1.a (Pustu), III.E.4.b (Poskesdes), III.E.4.j (Polindes), III.E.7.a–c (sekolah);
  Formulir 4 H.1 kolom Jumlah Pustu; Formulir 2 A.2 daftar UKBM (Posyandu, Poskesdes, Polindes) dengan isian jumlah kader dan
  kader terlatih; Formulir 20 3.a BIAS DT dan Campak/MR serta 3.b Td kelas 2 dan 5 per sekolah SD/MI, dengan persen cakupan L, P,
  dan T (T = hasil L+P dibagi sasaran L+P).
- **Lingkup desa binaan:** pilihan lingkup desa menampilkan Pustu/Poskesdes/Polindes yang berada di desa itu. Desa binaan
  dianggap desa tempat unit berada, karena master belum memuat cakupan desa binaan per unit (satu Pustu bisa membina lebih dari
  satu desa). Perlu data desa binaan dari Dinkes.
- **Belum termuat (catatan referensi):** 5 sekolah tanpa desa, 4 Posyandu di desa di luar daftar wilayah kerja (Sri Mulya, Sumber
  Makmur, Handel Patung, Tumbang Onah), 12 desa tanpa data Posyandu, dan satu UPKDK berkategori "perlu konfirmasi".
- **Belum ada di master:** strata Posyandu (Pratama sampai Mandiri), Posyandu remaja dan lansia, Posbindu PTM, Pos UKK,
  Poskestren, Posmaldes, mitra kemitraan, serta isian teks UKBM (alamat, sumber pembiayaan, kegiatan). Baris itu tetap diisi
  Puskesmas atau bertanda Menyusul.
- **Belum dimuat ke database** (menyusul bersama server); perubahan master melalui Dinkes (AGENTS Bagian 12).
