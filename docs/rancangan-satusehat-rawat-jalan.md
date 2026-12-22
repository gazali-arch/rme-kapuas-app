# Rancangan teknis: pengiriman SATUSEHAT Rawat Jalan (draf untuk ditinjau)

Status: rancangan, belum ada kode. Disusun Desember 2026. Hal yang tidak dapat dipastikan dari dokumen di repositori referensi
ditandai **Perlu konfirmasi**; tidak ada kode terminologi yang ditulis dari ingatan.

## Tujuan

Setiap kunjungan rawat jalan yang selesai di RME Puskesmas terkirim otomatis ke SATUSEHAT lewat antrean (outbox), tanpa nakes
mengisi apa pun tambahan (AGENTS 2 dan 7.1: Zero Config Nakes; 9: kegagalan ditangani bertingkat). Dasar yang sudah ada di aplikasi:
antrean `outbox` per Puskesmas dengan percobaan ulang dan DLQ, klien OAuth2 per Puskesmas (`satusehat.Klien`), tombol uji
koneksi, penyusun Bundle Rawat Inap (`encounter.go`) sebagai contoh pola.

## Sumber

- `satusehat/postman/01. Pelayanan - Rawat Jalan.postman_collection.json` (urutan resmi sumber daya dan satu contoh
  *Bundle Rawat Jalan* bertipe `transaction`).
- `satusehat/interoperabilitas/variabel-resource-rawat-jalan.xlsx` (29 bagian Resume Medis Rawat Jalan dengan resource dan path
  FHIR), `resume-medis.md`, `elemen-fhir-terminologi-pengisian.md`, `whats-new-versi-7.md`.
- `satusehat/terminologi/lampiran-standar-terminologi-satusehat-v12.0.md` dan lampiran LOINC, KFA, KPTL.

## Urutan resmi menurut koleksi Postman

0. Struktur organisasi dan lokasi: `Organization` (UKP, kefarmasian, laboratorium), `Organization` dan `Location` per poli,
   `Organization` dan `Location` farmasi.
1. Cari `Patient` dan `Practitioner` (dengan NIK atau nama, tanggal lahir, jenis kelamin) untuk mendapat ID SATUSEHAT (IHS).
2. `Encounter` kunjungan baru (kelas `AMB`), lalu diperbarui saat masuk ruang periksa.
3. Anamnesis: keluhan utama dan penyerta (`Condition`), riwayat penyakit (`Condition`, `FamilyMemberHistory`), alergi
   (`AllergyIntolerance`), riwayat pengobatan (`MedicationStatement`).
4. Pemeriksaan fisik (`Observation`): tanda vital, tingkat kesadaran, 28 wilayah tubuh, antropometri.
5. Status psikologis, riwayat perjalanan penyakit (`ClinicalImpression`), tujuan dan rencana rawat (`Goal`, `CarePlan`).
6. Penunjang: laboratorium (`ServiceRequest`, `Specimen`, `Observation`, `DiagnosticReport`), radiologi.
7. Rasional klinis, diagnosis (`Condition` kategori `encounter-diagnosis`, ICD-10), penilaian risiko.
8. Tindakan (`Procedure`), tatalaksana: obat (`Medication`, `MedicationRequest`, `MedicationDispense`), diet, edukasi, alkes.
9. Prognosis, rencana tindak lanjut (`ServiceRequest` kontrol atau rawat inap), kondisi saat pulang, `Encounter` diperbarui
   (pulang atau rujukan), dan `Composition` Resume Medis.

Contoh *Bundle Rawat Jalan* di koleksi mengirim sekaligus satu `Encounter` berstatus `finished` (dengan `statusHistory` arrived,
in-progress, finished; dua diagnosis; satu penyelenggara) beserta `Condition`, `Observation`, `Procedure`, `Medication*`,
`ClinicalImpression`, dan `ServiceRequest`. Karena itu pengiriman **satu Bundle saat kunjungan ditandatangani/selesai** sah dan
sama polanya dengan pengiriman Rawat Inap yang sudah ada.

## Pemetaan data RME ke sumber daya

| Bagian | Sumber daya FHIR | Data di RME | Status |
|---|---|---|---|
| Kunjungan | `Encounter` AMB, `statusHistory` | waktu daftar, mulai, selesai; poli; nakes | Data ada; ID poli (`Location`) belum |
| Keluhan utama dan penyerta | `Condition` | anamnesis SOAP (teks) | Perlu pemetaan kode keluhan; **Perlu konfirmasi** apakah teks bebas boleh |
| Tanda vital, antropometri | `Observation` (LOINC) | TTV dan antropometri terstruktur | Data ada; kode LOINC dari tabel berversi |
| Pemeriksaan fisik | `Observation` per wilayah | temuan 8 wilayah (normal atau abnormal) | Koleksi memuat 28 wilayah; pemetaan 8 ke 28 **Perlu konfirmasi** |
| Alergi | `AllergyIntolerance` | alergi pasien | Data ada; kode zat (KFA atau SNOMED) belum |
| Laboratorium | `ServiceRequest`, `Specimen`, `Observation`, `DiagnosticReport` | order dan hasil dengan LOINC | Data ada (katalog berLOINC); `Specimen` belum |
| Diagnosis | `Condition` `encounter-diagnosis` (ICD-10) | diagnosis ICD-10 utama dan sekunder | Siap |
| Tindakan | `Procedure` | tindakan terstruktur | Kode ICD-9-CM atau KPTL; pemetaan belum |
| Obat | `Medication`, `MedicationRequest`, `MedicationDispense` | resep dan pengeluaran Apotek | Hanya kode KFA tingkat POV atau POA boleh jadi `Medication.code` (AGENTS 10.4) |
| Edukasi | `Procedure` | edukasi tercatat | Perlu kode edukasi |
| Prognosis, RTL, cara keluar | `ClinicalImpression`, `ServiceRequest`, `Encounter` | prognosis, tindak lanjut, cara keluar | Data ada |
| Resume Medis | `Composition` | ringkasan SOAP dan tanda tangan PIN | Tahap akhir |

## Prasyarat yang belum ada (urut dari yang menghambat)

1. **ID SATUSEHAT pasien (IHS Patient)**: pencarian lewat NIK, disimpan sebagai cache `ihs_pasien` (patient_id, ihs_id, waktu).
   Pencarian berjalan di latar (worker), bukan di handler klinis. Pasien tanpa NIK (anak kecil, darurat) memakai jalur ibu atau
   ditunda; **Perlu konfirmasi** aturan SATUSEHAT untuk pasien tanpa NIK.
2. **ID SATUSEHAT nakes (IHS Practitioner)**: pencarian lewat NIK nakes; saat ini master pegawai hanya berisi nilai contoh.
3. **Organization dan Location per poli** untuk tiap Puskesmas: dibuat sekali lewat API (koleksi bagian 00), ID disimpan di tabel
   `satusehat_lokasi` per Puskesmas dan dikelola di A-Dinkes. Organization ID Puskesmas sudah ada di kredensial.
4. **Tabel terminologi berversi** (AGENTS 10.3) di A-Dinkes: pemetaan ke LOINC, KFA, SNOMED, ICD-9-CM atau KPTL; tiap pekerjaan
   outbox menyimpan `terminology_version`. Dilarang menulis kode terminologi di handler atau templat.
5. **Akun sandbox SATUSEHAT** untuk satu Puskesmas percontohan, agar uji bisa dilakukan terhadap server resmi sebelum produksi.
   Lingkungan uji kita menolak kredensial Produksi.

## Tahapan kerja (tiap tahap satu PR kecil, lulus CI sebelum berikutnya)

| Tahap | Isi | Syarat |
|---|---|---|
| A | Cache IHS pasien dan nakes (pencarian di latar, tabel `ihs_pasien`), layar status di Admin Puskesmas dan Sync Monitoring | Akun sandbox |
| B | Tabel `satusehat_lokasi` dan pembuatan Organization dan Location per poli | Tahap A |
| C | Bundle minimum: `Encounter` selesai, diagnosis ICD-10, tanda vital, antropometri | Tahap A dan B |
| D | Keluhan, riwayat, alergi, pemeriksaan fisik | Pemetaan terminologi disetujui dokter |
| E | Laboratorium (`ServiceRequest`, `Specimen`, `Observation`, `DiagnosticReport`) | Tahap C |
| F | Obat (KFA POV atau POA) dan tindakan | Tabel KFA dan tindakan terpetakan |
| G | `Composition` Resume Medis, rujukan, prognosis, RTL | Tahap C sampai F |

Setiap tahap menambah satu `jenis` pekerjaan atau menambah isi Bundle yang sudah ada, dengan versi terminologi baru.

## Aturan teknis yang dipatuhi

- Penyusunan Bundle deterministik di Go (UUID turunan, urutan tetap), tanpa panggilan jaringan; pengiriman hanya oleh worker.
- Kunci idempotensi `rajal:<id kunjungan>:selesai`. Perubahan setelah terkirim (addendum) menjadi pekerjaan baru bernomor
  revisi, bukan menimpa.
- **Pre-flight lokal non-blokir** sebelum kunjungan ditandatangani: cek IHS pasien dan nakes, kode terminologi, lokasi poli. Bila
  kurang, dokter melihat peringatan lunak dengan pilihan `Lengkapi Sekarang` atau `Tetap Selesaikan` (AGENTS 9 dan 8B.D).
- Kegagalan sementara (5xx, batas waktu) dicoba ulang otomatis; penolakan 4xx menjadi `DEAD_LETTER` dan muncul sebagai lencana
  untuk Admin Puskesmas dan A-Dinkes dengan tombol Kirim Ulang.
- Payload tidak dicatat di log. Rahasia klien hanya dibaca dari kredensial terenkripsi.

## Pengujian (direncanakan)

- Uji golden: Bundle yang disusun dibandingkan dengan fixture dari contoh koleksi Postman (struktur, kelas, status, kategori).
- Uji server tiruan: token, kegagalan sementara, penolakan 4xx, idempotensi.
- Uji pre-flight: kunjungan tetap tersimpan walau IHS atau terminologi belum lengkap.
- Uji isolasi antar-Puskesmas (kredensial dan antrean per `facility_id`).

## Perlu konfirmasi (untuk Dinkes dan Puskesmas)

1. Akun sandbox SATUSEHAT dan Puskesmas percontohan.
2. Aturan pasien tanpa NIK (anak kecil, pasien darurat).
3. Pengiriman diagnosis sensitif (HIV, TB, jiwa berat) ke SATUSEHAT: dasar hukum dan persetujuan pasien; keputusan Dinkes.
   Catatan awal (belum diverifikasi) di `catatan-consent-satusehat.md`: pengiriman RME adalah kewajiban tanpa consent pasien; tetap perlu konfirmasi Dinkes untuk aturan khusus diagnosis sensitif.
4. Pemetaan 8 wilayah temuan fisik ke 28 wilayah koleksi, dan apakah teks bebas anamnesis boleh dikirim.
5. Siapa dokter Dinkes yang menyetujui tabel pemetaan terminologi (tahap D sampai F).

## Tambahan: Variabel dan Resource FHIR resmi (Desember 2026)

Zali mengunggah tiga lembar resmi "Variabel Resource" (Rawat Jalan, IGD, Rawat Inap) di repo referensi
`satusehat/interoperabilitas/variabel-resource/` (CSV: bagian, variabel, resource, path FHIR). Rawat Jalan memuat 29 bagian
(identitas, kunjungan, anamnesis, fisik, penunjang laboratorium dan radiologi, diagnosis, tindakan, peresepan,
pengeluaran dan pemberian obat, rencana tindak lanjut, resume medis). Hal yang baru dibandingkan rancangan di atas:
- **Pengkajian resep** (administrasi, farmasetik, klinis) dipetakan ke `QuestionnaireResponse`.
- **Radiologi** memakai `ServiceRequest`, `ImagingStudy`, dan `Observation`; Puskesmas tanpa radiologi tidak mengirimnya.
- **Pemberian obat** (`MedicationAdministration`) disebut terpisah dari pengeluaran obat (`MedicationDispense`).
- **Pemeriksaan fisik head to toe** dipecah 28 bagian tubuh, masing-masing `Observation`; aplikasi saat ini mencatat
  8 temuan ringkas (lihat pesan "Versi ringkas: 8 dari 26 bagian" di layar Fisik).
- Bagian 6 sampai 9, 11, 13, 18 sampai 25 pada lembar hanya berupa judul tanpa resource; pemetaannya perlu dikonfirmasi
  ke playbook resmi. Playbook (https://satusehat.kemkes.go.id/platform/docs/id/playbook/) tidak dapat dibuka dari
  lingkungan agen; perlu salinan.
Pemetaan terperinci per variabel ditunda sampai akun sandbox ada (lihat `daftar-keputusan.md`).

## Tambahan: temuan dari berkas Master Data SATUSEHAT (Desember 2026)

Sumber: `rme-kapuas-referensi/satusehat/masterdata/` (MPI, KFA, MSI, Master Wilayah; teks ekstraksi otomatis, belum diverifikasi).

- **Alamat layanan.** Sandbox `https://api-satusehat-stg.dto.kemkes.go.id` dan produksi `https://api-satusehat.kemkes.go.id`. Otentikasi `oauth2/v1` (client_credentials). MPI memakai `fhir-r4/v1`; KFA memakai `kfa`, `kfa-v2`, dan `kfa-v3`; MSI memakai `masterdata`; Master Wilayah memakai `masterdata/v1` dan `masterdata/v2`.
- **Satu kredensial, satu organisasi.** Dokumen MPI menyatakan Client ID dan Client Secret hanya dapat dipakai oleh satu Organization ID; pengiriman dengan Organization ID lain ditolak ("resource cannot be accessed due to business rule"). Ini mendukung AGENTS 14: kredensial dimiliki dan diisi tiap Puskesmas. Syarat memperoleh kredensial: sistem RME terverifikasi di SATUSEHAT Platform dan fasyankes sudah memutakhirkan data di DFO/REGFASYANKES (pekerjaan Dinkes).
- **Pasien tanpa NIK.** Dapat dicari lewat nama (minimal tiga karakter, pencarian mirip), tanggal lahir (persis; format YYYY, YYYY-MM, atau YYYY-MM-DD), dan jenis kelamin; hasilnya nomor IHS dengan alamat tersamar. Data wajib unik. Jadi aturan teknis ada; keputusan kebijakan tentang pasien tanpa NIK (daftar-keputusan nomor 6) tetap pada Dinkes.
- **Bayi baru lahir.** Identitas yang diterima hanya NIK atau NIK ibu; nama boleh nama generik fasyankes; ada nomor kartu keluarga Dukcapil, urutan kelahiran kembar, dan alamat orang tua. Aplikasi sudah menyimpan NIK ibu, nama ibu, dan nama wali (migrasi 00029).
- **KFA, MSI, wilayah.** Dipakai sebagai acuan kode obat, fasilitas, dan wilayah; pemetaan wilayah fisik Kapuas ke kode SATUSEHAT tetap menunggu keputusan nomor 6.
