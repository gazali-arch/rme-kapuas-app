# Pemetaan Playbook SATUSEHAT ke modul aplikasi

Sumber: halaman Playbook SATUSEHAT yang disimpan Zali sebagai PDF di repo referensi (`satusehat/interoperabilitas/playbook-*.pdf`, teks ekstraksi di `teks/`).
Teks diekstrak otomatis dan belum diverifikasi; potongan contoh JSON dan lampiran terminologi (Lampiran kode SNOMED, LOINC, dan KFA) banyak yang tidak
ikut tersimpan pada PDF. Dokumen ini hanya membandingkan **variabel** (apa yang dicatat), bukan kode terminologi.

Playbook yang sudah dibandingkan: Gigi, Tuberkulosis, Gizi, MTBS, Skrining PTM, ANC, Imunisasi. Sisanya (Neonatus, INC, PNC, PKPR, Tumbuh Kembang,
Farmasi, Rujukan, TTE, SHK, HIV, SMPK, Zoonosis/Rabies, UBM, IGD, Rawat Inap, klaim) belum dibaca.

| Playbook | Modul aplikasi | Cakupan sekarang | Belum |
|---|---|---|---|
| Resume Medis Rawat Jalan (29 langkah) | Layar pemeriksaan rawat jalan | Identitas, kunjungan, anamnesis, fisik ringkas, penunjang lab, diagnosis, tindakan, resep, rencana tindak lanjut | Fisik 28 bagian tubuh, radiologi, pengkajian resep (QuestionnaireResponse), pemberian obat, resume medis (Composition), dan seluruh kode terminologi |
| Gigi | Rekam medis gigi (Poli Gigi) | Golongan darah, rhesus, kehamilan, OHIS (DI, CI, total), odontogram, oklusi, torus, palatum, diastema, anomali, D/M/F | Kode SNOMED keadaan gigi dan restorasi (lampiran 5-9 tidak tersimpan), skor DI dan CI per gigi indeks |
| Tuberkulosis | Bagian TB | Gejala, kriteria dasar, TCM, BTA, HIV, klasifikasi, riwayat pengobatan, lokasi, DM, kehamilan, OAT dan hasil akhir (catatan) | Kriteria terduga TB dan RO (QuestionnaireResponse), LPA, biakan, uji kepekaan, register laboratorium, dosis harian |
| Gizi | Asuhan gizi, penapisan PMT | 78 variabel asuhan gizi (CSV), sasaran PMT | Enteral, rawat inap gizi buruk, MP-ASI, data keluarga |
| MTBS | Bagan MTBS (Pustu dan Poli Anak) | Diperiksa, klasifikasi, warna per bagian; bayi muda | "Hasil" pemeriksaan per bagian, data keluarga, beberapa bagian bayi muda (HIV, ibu HIV) perlu dicocokkan |
| Skrining PTM | Skrining PTM dewasa dan lansia | Antropometri, tekanan darah, gula darah, skrining dasar | Faktor risiko perilaku (rokok, gula, garam, minyak, buah dan sayur, aktivitas fisik, alkohol), visus Snellen, katarak, refraksi |
| ANC | Kunjungan Sehat, layanan ANC | Kunjungan, usia kehamilan, TFU, DJJ, presentasi, TTD, status T, LiLA, gravida, partus, abortus, HPHT, HPL (otomatis), BB dan IMT sebelum hamil, target kenaikan BB, golongan darah, rhesus, makanan tambahan, jumlah janin, TBJ, 4 terlalu, Hb, status skrining PPIA, GDS, protein urin, disabilitas, kelas ibu, USG, pemeriksaan fisik ibu | Hasil tes HIV, sifilis, dan hepatitis B (ditahan, sensitif), jarak kehamilan sebelumnya, riwayat penyakit menular, merokok dan alkohol, pemeriksaan penunjang lab ANC lengkap, kode terminologi |
| Imunisasi | Kunjungan Sehat, imunisasi | Jenis vaksin (13 jenis), dosis, batch | Kategori imunisasi, KIPI, sumber data, status sekolah, rute |

Catatan penting: playbook TB memakai identifier SITB (`http://sys-ids.kemkes.go.id/sitb/{org-id}`). Jalur bridging ke SITB kemungkinan lewat SATUSEHAT.
Pemetaan terperinci per variabel ditunda sampai akun sandbox SATUSEHAT tersedia (lihat `daftar-keputusan.md`).

## Padanan terminologi PTM (Lampiran Skrining PTM)

`data/klinis/ptm-interpretasi-satusehat.csv` memuat kode interpretasi IMT, lingkar pinggang, GDS, GDP, GD 2 jam PP, HbA1c, kolesterol total, HDL, LDL,
trigliserida, tekanan intraokular, dan risiko PTM. Hal yang **perlu konfirmasi**:
- Rentang IMT SATUSEHAT (normal sampai 25, obese mulai 27,1) berbeda dari ambang CKG layar (normal 18,5–22,9, obesitas I mulai 25). Layar tetap memakai CKG; kode SATUSEHAT dipilih dari angka mentah saat bridging.
- Tekanan darah (Tabel 4) belum dimasukkan: cara memilih satu kategori dari sistolik dan diastolik belum jelas di lampiran.
- Tabel 13–20 (asam urat dan lainnya) tidak ikut tersimpan di PDF; perlu PDF disimpan ulang dengan bagian lipatan terbuka.
- Tabel 26 (kode ICD-10 Z12–Z13 untuk skrining normal) belum dipasang ke butir skrining.

## Padanan terminologi MTBS

`data/klinis/mtbs-padanan-satusehat.csv` memetakan 44 dari 66 klasifikasi MTBS ke kode lampiran. Perlu konfirmasi:
- Demam dan campak: kode bergantung keadaan (endemisitas malaria, lokasi komplikasi campak), jadi satu klasifikasi punya lebih dari satu baris. Aplikasi belum menanyakan keadaan itu.
- `HIV_S_3` belum dipetakan (lampiran tidak memuat padanan yang sama persis).
- Lampiran menyebut tanggal sunting "25 November 2026" (kemungkinan salah ketik di sumber).
- Rentang z-score Tabel 8 dan 9 tidak disalin; klasifikasi tumbuh tetap memakai standar antropometri aplikasi.

## Padanan terminologi Gizi

`data/klinis/gizi-interpretasi-satusehat.csv` (29 rentang) dan `gizi-kode-satusehat.csv` (134 kode). Perlu konfirmasi:
- Isian asuhan gizi di aplikasi sebagian besar berupa teks bebas (diagnosis gizi, jenis diet, bentuk makanan, riwayat penyakit). Kode baru bisa dipakai bila isian diubah menjadi pilihan; itu belum dikerjakan.
- `fg_edema` di aplikasi berupa Ya/Tidak, sedangkan lampiran meminta derajat 1+, 2+, 3+ atau tidak ada edema.
- Tabel 13 ("Penurunan berat badan 5%") kehilangan simbol pembanding di PDF; kemungkinan "≤5%".
- Tabel 9 sampai 12 (panjang atau tinggi badan menurut umur, berat menurut panjang atau tinggi, IMT menurut umur, dan sebagian lingkar kepala) tidak tersimpan di PDF; hanya Tabel 8 yang terbaca. Tabel 29 (jenis formula enteral) hanya berisi aturan SNOMED, bukan daftar kode.
- Daftar diagnosis gizi mungkin tidak lengkap karena lompatan halaman pada PDF.

## Padanan terminologi TB

`data/klinis/tb-kode-satusehat.csv` (169 kode). Perlu konfirmasi:
- Tabel 11 (hasil pemeriksaan laboratorium, termasuk hasil TCM) dan Tabel 12–16 tidak tersimpan di PDF (hanya enam baris pekerjaan yang terpotong, tidak dimasukkan). Hasil TCM di layar belum bisa dikodekan sampai tabel itu ada.
- BTA "Positif" di layar tidak membedakan 1+, 2+, 3+ seperti lampiran, jadi tidak dipetakan. Pilihan "Belum diperiksa" dan "Dirujuk untuk TCM" juga tanpa kode.
- Layar hanya punya satu pilihan "Pengobatan setelah gagal"; lampiran membedakan gagal umum, gagal kategori 1, kategori 2, dan lini 2. Layar dipetakan ke kode umum `failure`.
- Lampiran Tabel 4 menulis tampilan "Kasus Baru" untuk kode `relapse` (berbeda dari Tabel 3, "Kasus Kambuh"), dan kode `history-of-close-contact with-TB-DR` memuat spasi. Keduanya disalin apa adanya; kemungkinan salah ketik di sumber.
- CP000066 dan CP000067 bernama sama ("Paduan TPT 3HR KDT"), begitu juga CP000021 dan CP000022; disalin apa adanya.
- Isian paduan OAT di layar (`tb_oat_panduan`) belum berupa pilihan; kode paduan baru berguna setelah itu.

## Padanan terminologi Neonatus

`data/klinis/neonatus-interpretasi-satusehat.csv` (19 rentang) dan `status-gizi-anak-satusehat.csv` (14 kategori). Perlu konfirmasi:
- Lampiran Neonatus hanya memuat berat lahir dan indeks antropometri. Butir kunjungan neonatal di aplikasi (IMD, vitamin K1, salep mata, HB0, SHK, kanguru) tidak punya kode di lampiran ini; kodenya mungkin ada di playbook Imunisasi, SHK, atau PNC yang belum dibaca.
- Singkatan "BLASR" (berat lahir amat sangat rendah) disalin dari sumber; kemungkinan BBLASR.
- IMT/U tidak ada di lampiran ini.

## Padanan terminologi Imunisasi

`data/klinis/imunisasi-jenis-satusehat.csv` (24 jenis, 12 terhubung ke vaksin aplikasi) dan `kipi-gejala-satusehat.csv` (58 gejala). Perlu konfirmasi:
- Vaksin heksavalen (DPT-HB-Hib-IPV) tidak ada di lampiran, jadi belum punya kode CVX.
- Nama CVX hanya diberikan lampiran untuk DPT-HB-Hib, OPV, IPV, Campak Rubella, dan MMR (Tabel 3). Jenis lain hanya punya kelompok CVX. Tabel 1 memuat nama CVX per produk (contoh), tetapi belum dipakai.
- Lampiran 3 (Tabel 4, kode alasan imunisasi: IM-Dasar dan kode per dosis) hanya terbaca sebagian di PDF dan tidak disalin.
- Di Tabel 5, kode OV000161 terbaca "Demam 39°C"; tanda "≥" tampaknya hilang di PDF (OV000160 "Demam <39°C"). Disalin apa adanya. Huruf "é" pada "Guillain-Barré" juga hilang di PDF dan diperbaiki.
- Lampiran menulis tanggal sunting "25 November 2026" (kemungkinan salah ketik). Kolom `versi` memakai 2026.11 mengikuti teks itu.
- Layar imunisasi belum mencatat KIPI; gejala ini baru berguna setelah ada isiannya.

## Padanan terminologi ANC

`data/klinis/anc-komplikasi-icd10.csv` (59 kode komplikasi kehamilan). IMT sebelum hamil (Tabel 1) memakai `gizi-interpretasi-satusehat.csv`. Perlu konfirmasi:
- Tabel 3 lampiran ("Pemetaan Perubahan Kode Modul Antenatal Care") tidak tersimpan di PDF.
- Lampiran ANC tidak memuat kode untuk golongan darah, rhesus, hasil tes PPIA, dan pemeriksaan fisik ibu; kodenya (bila ada) ada di playbook atau lampiran lain.
- Nama singkat lampiran disalin apa adanya (campur Indonesia dan Inggris, beberapa salah ketik).

## Kode rujukan dan pemetaan kode ANC Tabel 3

`rujukan-kode-satusehat.csv` (42 kode) dan `anc-pemetaan-kode-v11.csv` (11 baris), disalin dari berkas `.md` terminologi di repo referensi. Perlu konfirmasi:
- Aplikasi belum punya isian jenis rujukan, rencana rawat, atau kelompok layanan rujukan; "Tujuan rujukan" masih teks bebas. Kode baru berguna setelah isian itu dibuat (lihat daftar kesenjangan di `docs/hasil-baca-playbook-dan-referensi.md`).
- Transportasi: "Ambulans Puskesmas" dan "Ambulans desa" dipetakan ke Ambulans (49122002), "Perahu/klotok" ke Lain-lain (74964007). "Kendaraan keluarga" tidak dipetakan karena bisa mobil atau motor; "Tidak dirujuk" bukan transportasi.
- Presentasi janin: Kepala, Bokong, Lintang dipetakan; "Belum teraba" tidak ada di lampiran.
- Aplikasi belum mencatat kepala terhadap PAP dan letak janin (USG), jadi kodenya belum terpakai.
- Kode versi 1.0 untuk "Masuk panggul" tertulis `0V000001` (angka nol, bukan huruf O) di lampiran; disalin apa adanya, kemungkinan salah ketik di sumber.
- Lampiran Rujukan tidak memuat tanggal sunting; kolom `versi` memakai 2026.1 sebagai penanda salinan.

## Isian terstruktur nifas dan neonatus

`data/klinis/nifas-neonatus-isian.csv` menambah isian hasil pemeriksaan pada Kunjungan Sehat (di samping daftar tilik layanan). Perlu konfirmasi:
- Nifas: pilihan "Produksi ASI" memakai Ada, Ada tapi sedikit, Tidak ada. Playbook PNC memuat tiga pilihan (OV000016, OV000017, dan satu lagi yang teksnya terpotong di PDF); kata untuk pilihan ketiga belum terbaca.
- Nifas: pilihan "Kondisi payudara" memakai Normal, Bengkak, Kemerahan, Keluar cairan dari puting, sesuai kode SNOMED yang terbaca di playbook (breast normal, swelling, red breast, discharge from nipple). Kode per pilihan belum disalin karena urutannya tidak terbaca jelas.
- Nifas: tanggal dan jam persalinan di playbook bertipe dateTime; layar baru mencatat tanggal.
- Neonatus: APGAR, tanda vital bayi, dan berat badan saat kunjungan tidak diulang. APGAR ada di catatan persalinan (PONED); tanda vital dan berat badan memakai bagian tanda vital Kunjungan Sehat.
- Neonatus: hasil TSH SHK belum dicatat (playbook SHK dan rujukan spesimen ke laboratorium rujukan).
- Tidak ada ambang klinis baru. Peringatan hanya menandai isian yang dipilih petugas (misalnya tanda infeksi) dan kelengkapan data untuk SATUSEHAT.
