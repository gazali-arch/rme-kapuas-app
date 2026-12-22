# Catatan Registrasi Mata dan Telinga

## Sumber

- Postman SATUSEHAT 31, Use Case Registrasi Mata, dan 32, Use Case Registrasi Telinga (repo referensi `satusehat/postman/`). Semua kode diambil dari sini.
- Permenkes 82/2020 tentang Penanggulangan Gangguan Penglihatan dan Gangguan Pendengaran (`regulasi/teks/permenkes-82-2020-gangguan-penglihatan-pendengaran.txt`). Dipakai hanya untuk daftar kasus yang direkap Puskesmas (Lampiran, pencatatan dan pelaporan). Permenkes tidak memuat kode SATUSEHAT.

## Letak di aplikasi

Bagian **Registrasi mata dan telinga** ada di layar pemeriksaan rawat jalan, sesudah bagian GHPR. Bagian ini tertutup bila kosong dan terbuka bila ada isian. Isian disimpan sebagai bagian `indera` dengan awalan `indera_`.

Data: `data/klinis/indera-isian.csv` (75 isian) dan `data/klinis/indera-kode.csv` (49 pilihan atau kode). Kode: `internal/modules/rajal/indera.go`. Aplikasi hanya mencatat; tidak ada tafsiran klinis.

## Pemetaan: yang sudah ada dan tidak diulang

Pemeriksaan mata dan telinga skrining PTM (`ptm_mata.go`, `ptm-mata-telinga.csv`, `ptm-visus.csv`, awalan `mt_`) tetap dipakai.

| Variabel Postman | Sudah ada di | Perlakuan |
| --- | --- | --- |
| Visus mata kanan dan kiri tanpa koreksi (LOINC 79882-7, 79883-5) | `mt_visus_ka`, `mt_visus_ki` | Tidak diulang |
| Pinhole | `mt_pinhole_*` | Tidak diulang |
| Pemeriksaan lanjutan bila buta (OC000003: hitung jari, lambaian tangan, persepsi cahaya, tanpa persepsi cahaya) | pilihan akhir `ptm-visus.csv` | Tidak diulang |
| OMSK dan sumbatan serumen | `mt_omsk_*`, `mt_serumen_*` | Tidak diulang, dan tidak masuk daftar kasus rekapitulasi |
| Keluhan utama, tanda vital, kesadaran, kepala, mata, telinga, hidung, tenggorokan, status psikologis | bagian S dan O pemeriksaan (`f_tht` dan lainnya) | Tidak diulang |
| Alergi, riwayat penyakit, obat dari luar | bagian anamnesis | Tidak diulang |
| Prognosis, rencana tindak lanjut, kondisi dan cara keluar | bagian akhir pemeriksaan dan rujukan terstruktur | Tidak diulang |
| Peresepan, pengkajian resep, pengeluaran dan pemberian obat | modul resep dan farmasi | Tidak diulang |
| Tindakan berbayar | tindakan terstruktur (`tindakan.csv`) | Tidak diulang; bagian ini hanya menambah sisi (kanan atau kiri) dan kode ICD-9-CM dari Postman |
| Diagnosis | daftar diagnosis pemeriksaan | Bagian ini hanya menambah sisi (kanan atau kiri); peringatan bila kodenya belum ada di daftar |

Daftar tajam penglihatan (`ptm-visus.csv`) dipakai ulang untuk visus paska koreksi.

## Isian baru

| Bagian | Isian | Acuan kode |
| --- | --- | --- |
| Riwayat dan faktor risiko | DM (ya/tidak, mendapat obat, terkontrol); hipertensi (ya/tidak, stadium, obat, terkontrol); gangguan ginjal; pengobatan paru; perawatan kanker; campak atau rubella; NICU; usia gestasi (minggu); berat lahir (gram) | SNOMED 73211009, 715047008, 31509003, 38341003, 268607006, 275552000, 161421005; TK000131, TK000132, TK000133; LOINC 76516-4, 8339-4 |
| Mata: koreksi dan tekanan intraokular | Lensa uji sferis, silinder, axis; visus jauh paska koreksi; visus dekat (Jaeger) dan tambahan sferis; tekanan intraokular (mmHg), kanan dan kiri | OC000136, OC000137, OC000002; LOINC 79880-1, 79881-9, 79892-6, 79893-4; SNOMED 386712004, 386711006, 251796008 |
| Mata: refleks fundus | Hasil, catatan, diskus optikus, retina, makula, pembuluh darah, kanan dan kiri | SNOMED 43408002, 247201009, 399858007, 247143009, 247115000 |
| Mata: diagnosis, tindakan, edukasi, kacamata | Kode ICD-10 kanan dan kiri; tindakan kanan dan kiri; waktu tindakan; edukasi; kacamata diresepkan; resep sferis, silinder, axis per mata | ICD-10; ICD-9-CM 13.6; SNOMED 385906007 |
| Telinga: pemeriksaan | Alat dan hasil pemeriksaan anatomi (+ catatan); alat dan hasil pemeriksaan fungsi; tipe gangguan dengar, ambang dengar (dB, satu desimal), dan tingkat gangguan (dipilih petugas), kanan dan kiri | SNOMED 385898003, 47078008, 89269003; TK000134, TK000135, TK000136, TK000140, TK000143; SNOMED 252623004, 102972004, 91573000, 21727005 |
| Telinga: diagnosis dan tatalaksana | Kode ICD-10 kanan dan kiri; tindakan (peresepan obat, alat bantu dengar, mastoidektomi); tatalaksana; edukasi; mitigasi risiko; akhir pengobatan | ICD-9-CM 00.1, 95.48, 20.42; SNOMED 385900001, 385899006, 709510001, 773983001 |
| Kasus untuk rekapitulasi (Permenkes 82/2020) | Penglihatan: katarak, kelainan refraksi, glaukoma, retinopati diabetik, kebutaan pada anak, low vision. Pendengaran: tuli kongenital, akibat bising, akibat obat ototoksik, presbikusis | Tanpa kode |

## Perilaku

- **Galat di bawah kolom:** pilihan di luar daftar; angka bukan bilangan bulat atau melebihi batas isian; dioptri lebih dari dua angka desimal; ambang dengar lebih dari satu angka desimal; axis di luar 0 sampai 180; kode ICD-10 tidak dikenal; waktu tidak valid; teks melebihi batas (200 karakter, Jaeger 20); rincian DM atau hipertensi tanpa jawaban Ya.
- **Peringatan lunak saat Selesaikan pemeriksaan** (hanya bila bagian ini diisi; tidak memblokir): diagnosis kanan atau kiri belum dicatat; kode diagnosis belum ada di daftar diagnosis pemeriksaan; kacamata diresepkan tanpa ukuran lensa; hasil paska koreksi diisi tetapi visus tanpa koreksi (PTM) belum dicatat.
- **Tanpa float.** Angka disimpan sebagai teks dan dibandingkan sebagai bilangan bulat: persepuluhan untuk dB (pola `antropometri.Persepuluhan`) dan perseratus untuk dioptri (-4,50 menjadi -450).
- **Batas isian, bukan ambang klinis:** axis 0 sampai 180 adalah skala sumbu lensa; angka lain dibatasi 4 digit (9999) agar masukan tidak liar. Tidak ada ambang normal atau abnormal.
- Aplikasi tidak menafsirkan tekanan intraokular, ambang dengar, atau tajam penglihatan. Rentang rujukan dan interpretasi contoh di Postman (misalnya TIO 10 sampai 21 mmHg, "Glaukoma", kategori gangguan penglihatan) tidak dipakai.

## Perlu konfirmasi

Pilihan berikut dibiarkan tanpa kode dan ditandai "perlu konfirmasi" pada kolom sumber di `indera-kode.csv`:
- hipertensi stadium 1 (Postman hanya memuat stadium 2, 827068008);
- hasil refleks fundus selain "Mature" (34071009);
- tipe gangguan dengar sensorineural (Postman hanya konduktif dan campuran);
- tingkat gangguan dengar selain sedang dan berat;
- tindakan mata dan telinga selain yang ada di Postman;
- hasil pemeriksaan anatomi telinga selain "Belum dapat dinilai" dan "Otitis media serosa";
- akhir pengobatan "putus berobat": hanya disebut di deskripsi CarePlan, tanpa kode.

Hal lain:
- Postman 31 memberi contoh visus paska koreksi 6/30, yang tidak ada di deret Snellen `ptm-visus.csv` (6/6 sampai 3/60). Deret itu dipakai ulang tanpa diubah; bila Puskesmas perlu baris lain, tambahkan di `ptm-visus.csv`.
- Nilai Ya/Tidak dikirim sebagai `valueBoolean`, tanpa kode.
- Edukasi dan kacamata: Postman memakai keberadaan resource (Procedure, VisionPrescription), sehingga aplikasi mencatat Ya/Tidak.
- Kategori rekapitulasi Permenkes 82/2020 tanpa kode. Laporan rekapitulasi ke SI-PTM belum dibuat.

## Belum dibuat

- Pembuatan resource dan pengiriman ke SATUSEHAT (EpisodeOfCare EMC dan ADM dengan nomor surveilans dan registri, Observation, Procedure, VisionPrescription, CarePlan, RiskAssessment, Composition).
- Pemeriksaan penunjang USG mata dan CT mastoid (ServiceRequest, ImagingStudy, DiagnosticReport), gula darah sewaktu, tujuan perawatan (Goal), dan rencana rawat (CarePlan).
- Probabilitas pada RiskAssessment (`probabilityDecimal`).
- Struktur organisasi dan lokasi layanan mata dan THT.
- Tampilan khusus pasien buta atau tuli.
