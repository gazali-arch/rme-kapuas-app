# Catatan Pustu / UPKDK (tahap 1)

Ruang kerja nakes Pustu/UPKDK (PRD 3.2). Pustu, Polindes, dan Poskesdes memakai alur yang sama (keputusan Zali,
Desember 2026). Tahap 1 berjalan daring (perlu sinyal internet).

## Keputusan

- **Satu akun per nakes, ditugaskan ke satu desa.** PRD 3.2 menulis "satu akun menaungi 1 desa", tetapi juga meminta
  identitas nakes pemeriksa tetap tercatat, dan AGENTS 8B.A melarang akun bersama. Dipilih: setiap nakes punya akun dan
  PIN sendiri; Admin Puskesmas menetapkan desa penugasan pada peran `nakes_pustu` (menu Admin, Akun dan peran). Kolom
  `user_roles.desa_kode` (migrasi 00021).
- **Titik layanan** dibaca dari `data/wilayah/upkdk.csv` (Kepbup UPKDK, 295 titik). Kunjungan mencatat ID titik di
  `encounters.titik_layanan`; kosong berarti gedung Puskesmas.
- **Izin.** Peran `nakes_pustu` memegang izin baru `pustu` dan izin `periksa` (layar pemeriksaan Rawat Jalan yang sama).
  Tanpa antrean poli, Loket, Apotek, Laboratorium, dan UGD. UGD, Rawat Inap, dan PONED kini memakai izin baru `igd`
  (dokter, dokter gigi, perawat, bidan; sama dengan sebelumnya) agar nakes Pustu tidak ikut membukanya.
- **Batas desa.** Nakes Pustu hanya membuka dan mengubah kunjungan di titik layanan desanya. Pemeriksaan ini dipasang
  pada semua rute `/rme/poli/{vid}/...`, yang sekaligus memastikan kunjungan milik Puskesmas yang sedang dipakai.
  Dokter dan perawat Puskesmas induk tetap boleh membuka kunjungan Pustu (pembinaan jejaring). Rekam medis pasien
  (riwayat terpadu) terbuka bagi nakes Pustu seperti nakes Puskesmas.
- **Pendaftaran tanpa Loket.** Nakes Pustu mencari pasien (NIK/No. RM/No. BPJS, atau nama dan tanggal lahir warga desa)
  dan mendaftarkannya sendiri. Pasien baru memakai validasi yang sama dengan Loket (`loket.ValidasiPasienBaru`).
- **Antrean terpisah.** Kunjungan Pustu tidak tampil di Loket, TV, antrean Rawat Jalan, Apotek, Laboratorium, dan
  daftar Kasir Puskesmas, tetapi tetap terhitung sebagai kunjungan Puskesmas pada laporan (Formulir 10, LB-1) dan pada Jejak
  Layanan Saya. Nomor antrean berawalan `J`, berurut per titik layanan per hari.
- **Jenis kunjungan.** Sakit, Sehat (ANC, imunisasi, KB, konseling), dan CKG, memakai layar yang sama dengan gedung
  Puskesmas. Kunjungan sehat dan CKG tidak dikenai retribusi pemeriksaan (sama dengan di gedung Puskesmas).
- **Rekap per titik layanan.** Halaman Pustu memuat rekap bulan berjalan desanya; Puskesmas induk membuka menu
  Laporan, Rekap Pustu / UPKDK (`/rme/laporan/jejaring`) untuk semua titik wilayah kerja per bulan. Kolom pertama
  "Titik Layanan (Pustu/Polindes/Poskesdes)" (AGENTS 2); titik tanpa kunjungan tetap tercantum dengan 0.

## Retribusi, laboratorium, dan bukti layanan (keputusan Zali, Desember 2026)

- **Retribusi.** Pustu memungut retribusi pasien umum dan menyetorkannya ke Puskesmas sebagai pendapatan Puskesmas.
  Tarif memakai A.1 (Pemeriksaan Kesehatan Umum Rawat Jalan) Perda Kab. Kapuas 1/2024; Pasal 67 Perda menyebut
  retribusi pelayanan kesehatan juga berlaku di puskesmas pembantu. Kuitansi bernomor sama dengan kuitansi Puskesmas
  dan masuk rekap harian kasir. Alur setoran dua langkah: nakes Pustu menekan "Catat setoran ke Puskesmas", lalu kasir
  Puskesmas menekan "Terima uang setoran". Kuitansi yang sudah disetor tidak dapat dibatalkan.
- **Laboratorium.** Sejak tahap PoCT (lihat bagian Laboratorium PoCT di bawah) Pustu mengerjakan pemeriksaan PoCT
  sendiri; pemeriksaan lain tidak dapat dipesan dan order di luar PoCT diabaikan server.
- **Bukti layanan petugas.** Jejak Layanan Saya kini memuat bagian "Tempat layanan" (gedung Puskesmas atau titik
  layanan desa), juga di unduhan Excel.

## Sub-stok obat desa (tahap 2)

- Stok obat dicatat per **lokasi** di dalam Puskesmas (migrasi 00023): Apotek (lokasi kosong, stok lama), sub-stok
  Pustu satu desa (`desa:<kode desa>`), dan obat dalam perjalanan (`kirim:<kode desa>`).
- **Distribusi dua langkah.** Apoteker mencatat kiriman di menu Apotek, Distribusi ke Pustu (per batch, tanpa batch
  kedaluwarsa). Stok Apotek langsung berkurang dan obat berstatus "dalam perjalanan". Nakes Pustu menekan "Terima
  kiriman"; obat masuk sub-stok desa. Tabel `distribusi_obat` hanya boleh berubah dari DIKIRIM ke DITERIMA.
- **Mutasi PINDAH.** Setiap perpindahan dicatat sebagai pasangan mutasi keluar dan masuk pada saat yang sama, sehingga
  LPLPO gabungan Puskesmas tidak berubah. Pemakaian resep di Pustu tercatat KELUAR_RESEP dan ikut LPLPO Puskesmas.
- **Penyerahan di Pustu.** Setelah pemeriksaan selesai, nakes Pustu menyerahkan obat dari sub-stok desa (FEFO, aman
  untuk penyerahan bersamaan). Telaah resep tidak diwajibkan karena kewenangan apoteker; penerima wajib diisi. Resep
  kunjungan Pustu tidak dapat diserahkan dari Apotek.

## Tampilan HP dan tablet

Halaman Pustu memakai layout `templates/layouts/mobile_offline.html` (AGENTS 2): kepala ringkas dengan nama desa,
indikator koneksi permanen (Daring / Tanpa sinyal, PRD 3.2), lonceng, dan menu akun; menu bawah empat tombol besar
(Kunjungan, Daftar, Obat, Setoran); tombol dan isian minimal 48px dan huruf 16px agar tidak diperbesar otomatis di HP.
Saat sinyal hilang muncul pita peringatan; penyimpanan tanpa sinyal yang sesungguhnya adalah tahap 3. Layar
pemeriksaan (Rawat Jalan, Kunjungan Sehat, CKG) masih memakai layout RME.

## Perlu konfirmasi

- Zali menyebut retribusi "sesuai SK Bupati". Yang ada di repo adalah Perda 1/2024; bila ada SK Bupati dengan tarif
  Pustu yang berbeda, mohon dikirim agar tarifnya dimasukkan ke data berversi.
- Telaah resep di Pustu: apakah Dinkes mewajibkan telaah sederhana oleh nakes Pustu, atau cukup dicek apoteker saat
  supervisi.
- Koreksi stok opname sub-stok desa belum ada di layar Pustu (sementara lewat apoteker).
- **Akun contoh** `pustu1` (Bd. Pustu Contoh) ditugaskan di Puskesmas Mantangai, Desa Pulau Kaladan. Data contoh.

## Layanan siklus hidup (tahap 1 rencana pedoman, `catatan-pustu-pedoman.md`)

- Saat mendaftar di Pustu, nakes memilih **layanan**, bukan jenis kunjungan: Pengobatan terbatas, Balita sakit (MTBS),
  CKG, KIA dan KB, Bayi dan balita sehat, Usia sekolah dan remaja, PTM dewasa, Lansia, Layanan sehat lainnya
  (`loket.LayananPustu`). Layanan menentukan jenis kunjungan (Sakit, Sehat, CKG) untuk layar dan laporan.
- Umur pasien harus masuk kelompok layanan (MTBS 0–59 bulan, bayi-balita 0–71 bulan, remaja 6–18 tahun, PTM 18–59
  tahun, lansia ≥ 60 tahun, KIA-KB ≥ 10 tahun). Umur tidak diketahui tidak ditolak.
- Pasien boleh mendapat beberapa layanan berbeda di hari yang sama; layanan yang sama dua kali ditolak.
- Kode layanan disimpan di `encounters.layanan` (migrasi 00037). Kunjungan lama tanpa layanan tetap tampil dengan jenisnya.
- Layar pemeriksaan menampilkan panduan layanan (mis. pengingat K1 dirujuk ke dokter Puskesmas, bagan MTBS, butir
  gigi CKG dirujuk ke Poli Gigi).
- Rencana tindak lanjut kunjungan Sakit di Pustu: Pulang dengan obat, Kontrol kembali, **Rujuk ke Puskesmas**,
  **Pemantauan lanjutan di Posyandu/kunjungan rumah** (pengganti Rujuk ke FKRTL dan Rujuk ke rawat inap).
- Poli TB/paru dan poli gigi tidak ada di pilihan layanan Pustu.

## Obat pelimpahan wewenang

- Daftar contoh dari Zali (Desember 2026; SK pelimpahan tiap Puskesmas tidak memuat daftar khusus):
  `data/klinis/obat-pelimpahan-pustu.csv`, 24 butir dalam 7 kelompok (analgesik, saluran cerna, respirasi-alergi,
  antibiotik ketat, topikal, suplemen KIA, stabilisasi pra-rujukan). Tiap butir dicocokkan ke obat Fornas menurut awalan
  nama dan sediaan yang dikecualikan (mis. Paracetamol tablet/sirup ya, infus tidak; Amoxicillin ya, kombinasi
  klavulanat tidak; Epinefrin 1 mg/mL ya, kombinasi lidokain tidak).
- Di kunjungan Pustu, obat di luar daftar **ditolak**, kecuali dipilih sebagai **lanjutan resep dokter Puskesmas**
  (tercatat di resep dan jejak aktivitas). Dokter di gedung Puskesmas tidak dibatasi.
- Butir **ketat** (antibiotik, loperamide/attapulgite, salbutamol, epinefrin, Ringer Laktat) diberi tanda dan peringatan
  lunak saat menyelesaikan: indikasi jelas, durasi terukur, dievaluasi dokter penanggung jawab.

## Laboratorium PoCT

Pedoman Kerja Pustu 2024 hlm. 346: Pustu mengerjakan pemeriksaan Point of Care Testing (PoCT) dari darah kapiler, urin,
feses, atau swab dengan alat sederhana dan RDT. Daftar pemeriksaan ada di `data/klinis/lab-pemeriksaan.csv` (kolom
`poct`): Hb, glukosa sewaktu dan puasa, asam urat, kolesterol total, golongan darah ABO dan Rhesus, malaria, anti-Salmonella
typhi IgG/IgM, TPHA, HBsAg, anti-HCV, anti-HIV, anti-HIV dan sifilis, antibodi dengue IgG/IgM, antigen NS1, leptospira,
antigen SARS-CoV-2, rotavirus, dan tes kehamilan. Daftar ini sama dengan daftar tingkat 1 Labkesmas (KMK 1801/2024) dan
dipakai pula oleh laboratorium Puskesmas.

- Di bagian **Pemeriksaan penunjang** kunjungan Pustu, nakes memilih pemeriksaan PoCT, lalu mengisi **Hasil PoCT** langsung di
  layar. Hasil boleh diisi sebagian; setelah semua pesanan terisi, hasil **tervalidasi atas nama nakes** dan terkunci
  (`lab.Store.IsiPoCT`). Pemeriksaan di luar PoCT (mis. trigliserida) tidak dapat dipesan dari Pustu.
- Hasil kualitatif yang positif atau reaktif bertanda **Abnormal** (kolom `abnormal`); angka memakai rujukan berversi.
- **Hasil sensitif** (HIV, HIV-sifilis, TPHA, HBsAg, anti-HCV; kolom `sensitif`) tidak tampil pada verifikasi QR publik
  lapis kedua dan diberi catatan; tetap tampil di layar petugas.
- Kode LOINC hanya yang tertulis di Postman SATUSEHAT di repo referensi (Rhesus, TPHA, HBsAg, anti-HIV, SARS-CoV-2 Ag, dan
  yang sudah ada). Malaria, anti-Salmonella, anti-HCV, HIV-sifilis, dengue, NS1, leptospira, rotavirus, dan tes kehamilan
  **kosong** menunggu daftar LOINC resmi (tidak ditebak).
- Kunjungan Pustu tidak masuk daftar kerja Laboratorium Puskesmas (hanya kunjungan di gedung).
- **Belum**: retribusi PoCT di Pustu (tarif I.3.x Perda sudah terpetakan di katalog, tetapi retribusi Pustu baru memungut
  tarif pemeriksaan A.1), pemantauan stok reagen RDT, dan konseling pra/pasca tes HIV terstruktur.

## Neonatal dan MTBS

- **Neonatal (KN1–KN3)** di layar Kunjungan Sehat (layanan Bayi dan balita sehat): kunjungan KN1 (6–48 jam), KN2 (3–7
  hari), KN3 (8–28 hari) dengan saran otomatis menurut tanggal lahir, ikterus, tali pusat, pemberian minum, dan 13 butir
  layanan neonatal esensial dari Pedoman Kerja Pustu hlm. 115–123 (`data/kia/neonatal.csv`: kondisi umum, tanda bahaya,
  antropometri, IMD, menyusui, tali pusat, vitamin K1, salep mata, HB0, SHK, PPIA, PMK, bagan MTBS bayi muda). Layanan
  neonatal tidak dapat diselesaikan untuk bayi di atas 28 hari. Matriks butir per KN pada hlm. 117 tidak terbaca dari
  berkas (tanda centang), jadi butir tidak dibatasi per KN.
- **Bagan MTBS** di layanan **Balita sakit (MTBS)** (layar pemeriksaan Sakit): daftar bagian menurut umur dari Postman
  SATUSEHAT "12. Use Case - MTBS Prioritas": bayi muda 0 sampai kurang dari 2 bulan (infeksi bakteri, ikterus, diare, HIV,
  berat badan rendah dan masalah pemberian ASI atau minum) dan balita 2–59 bulan (tanda bahaya umum, batuk dan/atau sukar
  bernapas, diare, demam dan malaria, campak, dengue, telinga, status gizi, status pertumbuhan, anemia, HIV). Untuk tiap
  bagian nakes mencatat **diperiksa atau tidak**, **klasifikasi** (dipilih dari daftar Bagan MTBS 2022, ketikan lain
  diperingatkan), dan **warna** (Merah, Kuning, Hijau), ditambah penanda Buku KIA digunakan (`data/klinis/mtbs-domain.csv`, daftar klasifikasi di `data/klinis/mtbs-klasifikasi.csv`).
- **Poli Anak di Puskesmas** memakai bagian MTBS yang sama untuk pasien 0–59 bulan (pasien lain tetap SOAP biasa). Bedanya
  hanya peringatan merah: di Puskesmas rencana tindak lanjut yang diharapkan Rujuk ke FKRTL atau Rujuk ke rawat inap
  (di Pustu: Rujuk ke Puskesmas).
- **Aplikasi tidak menentukan klasifikasi dari gejala.** Daftar 66 klasifikasi (versi 2022.1, halaman cetak tercatat) diambil
  dari Bagan MTBS 2022 (referensi: `juknis/mtbs/bagan-mtbs-2022.pdf`, 88 hlm.). Warna dan kriteria gejala per klasifikasi
  tidak disalin karena warna tidak terbaca dari teks PDF dan kriteria perlu ditinjau dokter/bidan; nakes memilih warna
  menurut bagan. Sumber teks: `juknis/mtbs/teks/bagan-mtbs-2022.txt`. Bagian lain bagan (tindakan, dosis, konseling) belum
  dimasukkan. Warna Merah tanpa rencana tindak lanjut **Rujuk ke Puskesmas** memunculkan peringatan lunak saat menyelesaikan.
- Pemetaan ke SATUSEHAT (belum dikirim): Observation klasifikasi per bagian dan QuestionnaireResponse MTBS/MTBM;
  EpisodeOfCare neonatus untuk KN. Daftar klasifikasi sudah berversi; kriteria dan tindakan menunggu tinjauan klinis.
- **Belum**: tumbuh kembang otomatis balita di layar ini (status gizi dan KPSP ada di paket CKG balita), skrining
  perkembangan, indra, dan perilaku, serta PMBA.

## PTM dewasa dan lansia

- Layanan **PTM dewasa** (18–59 tahun) dan **Lansia** (60 tahun ke atas) memakai layar Kunjungan Sehat dengan bagian
  **Skrining PTM** (dan **Skrining geriatri** untuk lansia). Sub-layanan imunisasi, ANC, dan lainnya tetap tampil tetapi
  tidak wajib dipilih pada dua layanan ini.
- Di **Puskesmas**, bagian yang sama muncul pada Kunjungan Sehat bila sub-layanan **Skrining PTM (dewasa dan lansia)**
  dicentang dan disimpan. Pasien di bawah 18 tahun ditolak; pasien 60 tahun ke atas otomatis mendapat SKILAS dan AKS.
- **Dihitung dari pengukuran** dengan ambang CKG yang sama (`data/klinis/ambang-ckg.csv`): obesitas (IMT dan lingkar
  perut), hipertensi (tekanan darah; bila pengukuran pertama ≥140/90 diulang dan dirata-rata), dan diabetes (GDS, GDP;
  GDS pertama ≥140 diulang). Berat, tinggi, dan tekanan darah pertama diisi di bagian tanda vital.
- **Dicatat petugas** (`data/klinis/ptm-skrining.csv`, 13 butir dari daftar paket layanan dewasa hlm. 218 dan 223):
  kesehatan jiwa, indra penglihatan dan pendengaran, kanker payudara dan leher rahim, layak hamil, thalasemia, kekerasan
  terhadap perempuan, TB, malaria, risiko kanker paru, berhenti merokok, dan inklusi disabilitas. Hasil: Normal, Perlu
  tindak lanjut, Dirujuk ke Puskesmas, atau Tidak dilakukan. Aplikasi tidak menafsirkan kuesionernya.
- **Syarat selesai**: tinggi, berat, lingkar perut, dan tekanan darah (dengan ulang bila perlu). Gula darah wajib untuk
  umur di atas 40 tahun, atau 18–40 tahun dengan obesitas atau hipertensi (hlm. 231). Lansia wajib SKILAS dan AKS lengkap
  (sama dengan CKG lansia).
- **Belum**: kuesioner skrining jiwa/kekerasan/risiko kanker paru dengan skor, pemantauan kepatuhan obat kronis, pemeriksaan
  lanjutan di Puskesmas (profil lipid, EKG), kebugaran, dan katarak lansia (pedoman hlm. 217–232 hanya menampilkan
  diagram alur untuk butir-butir ini). Pengobatan lanjutan hipertensi/DM memakai layanan Pengobatan terbatas.

## Kunjungan rumah nakes Pustu dan rekap mingguan

- Layanan **Kunjungan rumah** (pilihan ke-9 di formulir pendaftaran Pustu, semua umur) untuk kunjungan rumah khusus oleh
  nakes Pustu bersama kader (Pedoman Kerja Pustu 2024 hlm. 375–380). Dicatat sebagai kunjungan jenis Sehat di titik
  layanan desa, tanpa retribusi, memakai layar Kunjungan Sehat dengan bagian **Kunjungan rumah**.
- Isian dari pedoman (`data/klinis/kunjungan-rumah.csv`): alasan (tindak lanjut kader, rujuk balik, disabilitas,
  pemantauan minum obat, pendampingan rujukan), kelompok sasaran (9 checklist hlm. 376–377 termasuk TBC dan malaria),
  kegiatan, hasil (4 hasil hlm. 379), dan tindak lanjut (selesai, kunjungan ulang, rujuk). Hasil tanda bahaya menampilkan
  catatan pedoman: rujuk segera. Syarat selesai: semua isian terpilih.
- Di **Puskesmas**, kunjungan rumah dicatat dengan sub-layanan **Kunjungan rumah** pada Kunjungan Sehat (isian sama). Rekap
  mingguan Puskesmas `/rme/laporan/kunjungan-rumah` (Kapus dan Admin) memuat kunjungan di titik layanan dan di gedung,
  per hasil dan per desa; pasien di luar daftar desa masuk "Desa lain". Rekap Pustu hanya memuat kunjungan di titik layanan.
- **Rekap mingguan** `/rme/pustu/mingguan` (hanya peran Pustu, desa penugasan): tiga angka menurut pedoman hlm. 380
  (keluarga berisiko dikunjungi Pustu, diberi pelayanan dan edukasi, dirujuk), rincian per hasil, dan daftar kunjungan.
  Dihitung dari kunjungan rumah yang sudah selesai, minggu Senin–Minggu WIB, 12 minggu terakhir.
- **Laporan mingguan kader** (`/rme/posyandu/rekap-mingguan`, kader): empat angka per minggu (tidak mengakses layanan,
  tidak patuh pengobatan, tanda bahaya, bergejala TBC atau malaria) sesuai pedoman hlm. 378–380. Hanya angka tanpa nama.
  Boleh diisi atau dikoreksi untuk empat minggu terakhir; kiriman terbaru yang dipakai, semua kiriman tersimpan (tabel
  `posyandu_rekap_mingguan`, migrasi 00038, tidak dapat diubah atau dihapus). Nakes Pustu melihat status tiap Posyandu
  di desanya dan jumlah desa di `/rme/pustu/rekap-kader`. Angka TBC atau malaria **hanya ditampilkan sebagai jumlah
  desa**, tidak per Posyandu (AGENTS 11.7).
- **Pemantauan lanjutan Pustu ke kader**: pemeriksaan Pustu yang selesai dengan rencana tindak lanjut "Pemantauan lanjutan di
  Posyandu/kunjungan rumah" masuk daftar kunjungan rumah kader Posyandu desa pasien selama 60 hari (perlu konfirmasi
  Dinkes) dengan kode generik **KR-PANTAU** ("Kunjungi dan ingatkan sesuai arahan petugas Pustu"). Kader hanya melihat
  nama, alamat, dan kode itu, tanpa alasan atau diagnosis. Bila beberapa Posyandu ada di satu desa, sasaran tampil di
  semuanya; begitu satu kader mencatat "ditemui", sasaran keluar dari semua daftar Puskesmas itu.
- **Belum**: umpan balik otomatis dari rekap kader ke tindak lanjut Pustu, dan pengiriman rekap kader dari mode tanpa
  sinyal (rekap mingguan harus dikirim saat ada sinyal).

## PWS desa (ringkasan sederhana)

- **Pustu**: `/rme/pustu/pws`, ringkasan desa penugasan. **Puskesmas**: `/rme/laporan/pws` (menu Laporan, Kapus dan Admin),
  satu baris per desa wilayah kerja. Keduanya memakai satu penghitung (`internal/modules/pws`).
- Sembilan indikator dari isian RME: ANC K1, ANC K4 atau lebih, nifas (KF), neonatal (KN), imunisasi, tekanan darah dan
  gula darah terukur (18 tahun ke atas), SKILAS lengkap (lansia), dan kunjungan rumah Pustu. Angka adalah **pasien unik
  dalam satu bulan** dari pemeriksaan yang sudah selesai, menurut desa tempat tinggal pasien. Pembanding: sasaran tahunan
  kelompok umur terdekat (KMK 920/2025, tersedia 2027–2030).
- **Bukan PWS resmi.** Belum ada: target indikator berversi, kuadran, tren, capaian kumulatif tahunan (data kunjungan di
  memori hanya 90 hari, jadi hanya tiga bulan terakhir yang dapat dipilih), sasaran per Posyandu, dan snapshot tutup buku
  (AGENTS bagian 11). Warga yang berobat ke Puskesmas lain tidak terhitung. Catatan: `catatan-pustu-pedoman.md` menyebut
  "mesin PWS sudah ada"; itu belum benar, mesinnya baru berupa ringkasan ini.

## Paritas dengan Puskesmas (gedung)

Fitur yang dibangun untuk Pustu harus tersedia juga di Puskesmas bila belum ada (permintaan Zali, Desember 2026).

| Fitur | Puskesmas | Status |
|---|---|---|
| ANC terpadu, nifas, KB, neonatal | Layar Kunjungan Sehat dipakai bersama | Sudah |
| Persalinan PONED | Rawat Inap Puskesmas | Sudah |
| Daftar tes PoCT | Lab Puskesmas memakai daftar yang sama | Sudah |
| Klaim JKN non-kapitasi (`/rme/klaim`) | Mencakup gedung dan Pustu | Sudah |
| PWS desa | `/rme/laporan/pws` per desa wilayah kerja | Sudah |
| Bagan MTBS (klasifikasi) | Poli Anak (pasien 0–59 bulan) memakai bagian MTBS yang sama; merah diperingatkan bila RTL bukan rujuk FKRTL atau rawat inap | Sudah |
| Skrining PTM dewasa dan lansia (SKILAS, AKS) | Sub-layanan "Skrining PTM (dewasa dan lansia)" pada Kunjungan Sehat Puskesmas, syarat sama dengan Pustu | Sudah |
| Kunjungan rumah nakes dan rekap mingguan | Sub-layanan "Kunjungan rumah" pada Kunjungan Sehat; rekap `/rme/laporan/kunjungan-rumah` per desa (Pustu dan gedung) | Sudah |
| Obat pelimpahan, retribusi PoCT | Khusus Pustu | Tidak perlu |

## Mode tanpa sinyal (tahap A dan B ringan)

Keputusan Zali (Desember 2026): nakes Pustu kebanyakan memakai HP, sebagian kecil laptop, PC, atau tablet. Semua wilayah
sudah ada sinyal tetapi kualitasnya berbeda dan di daerah jauh lambat; tidak ada wilayah yang tanpa sinyal sampai 7 hari
kecuali keadaan memaksa. Karena itu tahap A dibuat sederhana dan tahan sinyal lambat atau putus, bukan aplikasi luring penuh.

- **Halaman** `/rme/pustu/luring` (tombol "Catat tanpa sinyal" di beranda Pustu), PWA di HP: service worker
  `/rme/pustu/sw.js` dan IndexedDB (`static/js/pustu-luring.js`), meniru e-Posyandu. Buka sekali saat ada sinyal agar
  halaman tersimpan di HP.
- **Dibawa ke HP**: nama, jenis kelamin, dan umur warga desa penugasan, titik layanan, dan pilihan isian kunjungan rumah.
  Tanpa NIK, alamat, telepon, BPJS, atau riwayat. Berlaku 7 hari; setiap unduhan tercatat (`EXPORT_DATA daftar warga luring
  pustu`). Daftar dihapus dari HP saat keluar; antrean tetap sampai terkirim oleh akun pemiliknya.
- **Yang dicatat tanpa sinyal**:
  - **Kunjungan rumah** khusus: alasan, kelompok sasaran, kegiatan, hasil, tindak lanjut, catatan.
  - **Kunjungan baru** (tahap B ringan): pilih warga, layanan Pustu (sesuai kelompok umur), penjamin Umum atau BPJS, tanda
    vital (tekanan darah, suhu, nadi, napas, tinggi dan berat badan; boleh kosong), dan keluhan. Server mendaftarkan
    kunjungan dan mengisi pemeriksaan sesuai jenisnya (Sakit: tanda vital dan keluhan utama; Sehat dan CKG: tanda vital).
    Diagnosis, resep, tindakan, dan isian layanan lain dilengkapi nakes setelah ada sinyal.
- **Pengiriman** `POST /rme/pustu/sinkron` (hanya JSON, maksimal 100 catatan): server memeriksa ulang pasien di desa,
  titik layanan, pilihan isian, dan waktu (tidak lebih dari 10 menit ke depan, tidak lebih dari 31 hari ke belakang).
  `client_mutation_id` (UUID) membuat kiriman ulang tidak menggandakan. Hasil per catatan: tersimpan, sudah, ditolak, gagal.
  Catatan dari hari sebelumnya tercatat `BACKDATE_ENTRY`.
- **Catatan diterima sebagai draf**: server membuat kunjungan rumah berstatus diperiksa; nakes membukanya di Pustu,
  memeriksa isinya, dan **menandatangani dengan PIN setelah ada sinyal** (PIN hanya dapat diperiksa server). Tanggal
  kunjungan sistem adalah waktu kirim; waktu pencatatan asli ditampilkan pada kunjungan ("Dicatat tanpa sinyal pada...").
- **Tetap perlu sinyal**: pemeriksaan lengkap, pendaftaran pasien baru, resep, penyerahan obat, retribusi, dan tanda tangan.
- **Belum**: pemeriksaan lengkap sebagai draf di HP (diagnosis, resep, isian layanan), agen lokal laptop dengan SQLite (tahap C),
  manifest PWA agar dapat dipasang di layar utama, dan pengiriman laporan mingguan kader dari mode tanpa sinyal.

## Persalinan di titik layanan

Keputusan Zali (Desember 2026): persalinan dibuka di **semua Pustu/UPKDK** tanpa penentuan titik, dengan formulir PONED yang
sama (dari berkas unggahan Zali).

- Dari kunjungan layanan **KIA dan KB**, nakes Pustu menekan **Catat persalinan** (`POST /rme/pustu/persalinan/{vid}`).
  Aplikasi membuka catatan persalinan (`ranap.Store.MasukPustu`) di titik layanan kunjungan itu, lalu membuka formulir
  PONED: partograf WHO, catatan persalinan, kala IV, bayi baru lahir (APGAR), SHK, Keterangan Lahir (SKL, PIN), dan
  kunjungan nifas KF.
- **Bukan rawat inap**: tanpa tempat tidur, tanpa persetujuan dirawat, asesmen, CPPT, MAR, dan resume pulang. Tidak
  tampil di papan tempat tidur, daftar PONED gedung, dan rekap rawat inap Formulir 10 (hanya persalinan di gedung). Tetap
  terhitung di Formulir 19 (kelahiran) dan verifikasi QR Keterangan Lahir.
- **Izin**: izin baru `persalinan` (peran rawat inap dan nakes Pustu). Nakes Pustu hanya dapat membuka catatan persalinan
  di titik layanan pada **desa penugasannya** (`ranap.BolehAkses`); hub UGD/Rawat Inap, masuk rawat inap, dan paket klaim
  rawat inap tetap tertutup (403/404). Bidan Puskesmas dapat membuka catatan persalinan Pustu unitnya.
- Keterangan Lahir: tempat lahir tertulis titik layanan beserta Puskesmas induk ("Pustu X (wilayah Puskesmas Y)"); nomor
  SKL memakai kode Puskesmas induk.
- Data tersimpan di `rawat_inap` (kolom `isi` jsonb, bidang `titik_layanan`); tanpa migrasi baru.
- **Belum**: paket klaim persalinan JKN dari Pustu (kini hanya di resume pulang rawat inap), retribusi persalinan
  (tarif Perda kelompok E untuk persalinan belum dipetakan), dan rujukan ibu/bayi dari catatan persalinan Pustu.

## Belum dibuat

- Pemantauan lanjutan belum masuk otomatis ke daftar tindak lanjut kader Posyandu (tahap 4 rencana pedoman).
- Formulir khusus ANC K1–K6, nifas, neonatal/MTBS, PTM, lansia (tahap 2), lab PoCT (tahap 3).

- Tahap 3: mode tanpa sinyal (PWA IndexedDB atau agen Go dengan SQLite), sinkronisasi dengan `client_mutation_id`.
- Unduhan Excel rekap per titik layanan, dan penyaringan Formulir PMK 31 per titik layanan.
