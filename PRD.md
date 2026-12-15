# Product Requirements Document (PRD) — Edisi Master Lengkap
## Sistem Informasi Kesehatan & RME Terpadu Kabupaten Kapuas (SIKDA-RME Kapuas)
**Versi:** 3.5 (Master Konsolidasi Final — Stack Go, Master Wilayah KMK 920/2025, Pelaporan Berjenjang Auto-Lock, PWS KIA 1–4, SIP PMK 31/2019, Portal Pasien KIA/Lansia, SPM Auto-Masking, & e-Kinerja)  
**Pemilik Sistem:** Dinas Kesehatan Kabupaten Kapuas  
**Infrastruktur Hosting:** Server Lokal Linux Diskominfosantik Kab. Kapuas  
**Target Transisi Vendor:** 12 Bulan (Paralel dengan masa perpanjangan kontrak vendor lama)  

---

## 1. Tujuan Strategis & Kepatuhan Hukum
1. **Kemandirian & Efisiensi Anggaran:** Menggantikan RME pihak ketiga dan menyatukan ekosistem digital kesehatan Kab. Kapuas tanpa biaya langganan tahunan berulang, serta meniadakan kebutuhan pembelian mesin antrean fisik konvensional.
2. **Kepatuhan Regulasi Nasional:**
   - **UU No. 17 Tahun 2023 tentang Kesehatan** (Pasal 4 ayat (1) huruf i–j, Pasal 177, Pasal 276 huruf a & e, Pasal 296, Pasal 297 — kewajiban menjaga kerahasiaan rekam medis sekaligus hak pasien mengakses informasi kesehatan dirinya).
   - **PMK No. 24 Tahun 2022 tentang Rekam Medis** (RME, prinsip otentikasi & otorisasi Pasal 29–30, kerahasiaan audit Pasal 32, 35, 37, Audit Trail *immutable*, Addendum/tanpa hapus, retensi minimal 25 tahun & migrasi penuh data historis vendor lama).
   - **SE Menkes HK.02.01/MENKES/1030/2023** & **Pendaftaran Sistem RME SATUSEHAT** (Survei Keamanan & aktivasi per Puskesmas di portal **DFO `dfo.kemkes.go.id`**).
   - **UU No. 27 Tahun 2022 (UU PDP) jo. PP 33/2026** (Pasal 4 ayat (2) data kesehatan spesifik, Pasal 7 & 32 hak akses subjek data, Pasal 33 penahanan akses berisiko, Pasal 35 pengamanan teknis, pemisahan akses lintas bidang, penyamaran layar publik/kiosk, & *consent* lintas faskes).
   - **PMK No. 19 Tahun 2024** (Puskesmas berbasis **ILP 5 Klaster** + jejaring **Pustu/UPKDK** & **Posyandu**).
   - **PMK No. 31 Tahun 2019** (Sistem Informasi Puskesmas — 20 Formulir Standar Pelaporan dilayani secara otomatis dari basis data klinis 5 Klaster).
   - **PMK No. 21 Tahun 2021** (Penyelenggaraan Pelayanan Kesehatan Masa Sebelum Hamil, Persalinan, Masa Sesudah Melahirkan, Pelayanan Kontrasepsi, dan Pelayanan Kesehatan Seksual).
   - **PMK No. 6 Tahun 2024** (**12 Indikator SPM** Bidang Kesehatan Kab/Kota) & **Permendagri No. 59 Tahun 2021** (Verifikasi/validasi bukti dukung capaian e-SPM oleh tim SPM & Inspektorat Daerah).
   - **PMK No. 3 Tahun 2023 & Perdir BPJS No. 19 Tahun 2023** (Standar Tarif JKN, Klaim Non-Kapitasi Rawat Inap Tingkat Pertama/RITP, Persalinan/PONED beserta syarat wajib **SHK**, & Pra-Rujukan).
   - **UU No. 24 Tahun 2013, PP No. 40 Tahun 2019, & Permendagri No. 102 Tahun 2019 jo. Permendagri No. 17 Tahun 2023** (Pemanfaatan Data Kependudukan via *Web Service* PKS Resmi & mekanisme **Data Balikan** kelahiran/kematian — dilarang menyalin mentah database kependudukan).
   - **PSE Publik** (koordinasi Diskominfosantik Kab. Kapuas).

---

## 2. Arsitektur Ekosistem, Tech Stack Go, & Standardisasi Wilayah

1. **Tech Stack Berbasis Go (Golang):**
   - **Backend:** Go (min. v1.23) + `labstack/echo` (atau `gin-gonic/gin`) + `pgx/v5` PostgreSQL + **`sqlc`** (compile-time checked query generator; seluruh SQL ditulis di `db/queries/*.sql`). Dilarang string concatenation SQL. Menerapkan **Table Partitioning** sejak migrasi awal pada `audit_logs`, `encounters`, dan `outbox_jobs` (dengan `PRIMARY KEY` menyertakan kolom partisinya).
   - **Frontend:** SSR `html/template` Go (*cached* saat startup) + HTMX + AlpineJS (state UI lokal saja) + Tailwind CSS + DaisyUI. Dilarang menambah SPA berat (React/Vue/Angular).
   - **Dokumen & Cetak:** `Typst CLI` (via Go `os/exec` dengan *worker semaphore* maks 4–8 proses serentak) untuk PDF resmi & bundel klaim BPJS; `excelize` untuk ekspor/impor Excel `.xlsx`; `@media print` HTML untuk etiket obat/antrean thermal.
   - **Kiosk & Offline:** Chromium Kiosk Mode (dengan flag `--kiosk-printing`) / PWA untuk Kiosk Mandiri; PWA (`IndexedDB`) untuk browser HP kader `e-Posyandu`, serta opsi SQLite pure Go (`modernc.org/sqlite`) bagi PC/laptop yang menjalankan biner agen Go lokal (`e-Pustu` / *Mini Edge Server*).

2. **Satu Database Terpusat (*Modular Monolith*) + Satu Inti, Enam Ruang Kerja Adaptif:**
   - RME Puskesmas (termasuk Apotek/Farmasi Unit & Lab Unit), `e-Pustu/UPKDK`, `e-Posyandu`, `GFK/e-Farmasi Kabupaten`, `e-Labkesmas (Labkesda)`, dan `A-Dinkes` berada dalam **1 database terpusat** (*Single Source of Truth*) dengan 1 sesi autentikasi terpadu (*Workspace Switcher* untuk petugas multi-peran tanpa login ulang).
   - Website terpisah yang sudah ada (`e-PKP`, `e-BLUD`, `SIMUTU`, `SatuData`) tetap berdiri di aplikasinya masing-masing dan terhubung lewat **Internal REST API** serta **SSO (Portal Satu Pintu)** menggunakan kunci referensi seragam: **Kode Fasyankes Kemenkes**, **NIK**, **Kode Desa Kemendagri**, **ICD-10**, dan **KFA**.
   - Input klinis `web-kesehatan-lansia` dilebur ke RME Klaster 3 & `e-Posyandu`, sedangkan portal webnya bertransformasi menjadi **Portal Pasien Mandiri (Buku KIA & Buku Lansia Digital)** (akses baca *read-only* via API RME) serta Dashboard Pantauan Lansia bagi Dinkes.

3. **Master Wilayah & Populasi Sasaran Resmi (KMK No. HK.01.07/MENKES/920/2025):**
   - **Total Penduduk Sasaran Kab. Kapuas:** **443.277 Jiwa** (227.493 Laki-laki, 215.784 Perempuan).
   - **17 Kecamatan Resmi:** Kapuas Kuala, Tamban Catur, Kapuas Timur, Selat, Bataguh, Basarang, Kapuas Hilir, Pulau Petak, Kapuas Murung, Dadahup, Kapuas Barat, Mantangai, Timpah, Kapuas Tengah, Pasak Talawang, Kapuas Hulu, dan Mandau Talawang.
   - **26 Puskesmas:**
     - *13 Unit Rawat Inap:* Terusan Tengah, Pulau Kupang,  Anjir Serapat, Lupak, Tamban Catur, Dadahup, Mandomai, Mantangai, Danau Rawah, Lamunti, Timpah, Pujon, Sei Hanyo.
     - *13 Unit Non-Rawat Inap:* Selat, Melati, Basarang, Barimba, Palingkau, Tamban Baru, Pulau Telo, Panamas, Sei Tatas, Palangkau, Talekung Punei, Jangkang, Sei Pinang.
   - **231 Desa / Kelurahan Definitif Aktif:** 214 Desa Definitif + 17 Kelurahan. (Dua desa non-definitif dengan 0 penduduk di Kec. Dadahup, yaitu `Sri Mulya/F2` dan `Sumber Makmur/F5`, dinonaktifkan/dilewati dalam master operasional).
   - **Prinsip Versioning Snapshot Sasaran:** Angka sasaran disimpan dengan kunci versi (`sasaran_pusdatin_2025`), sehingga pemutakhiran sasaran tahunan tidak mengubah angka agregat laporan historis retroaktif.

4. **Pre-Load Master Data & Kepatuhan Data Kependudukan:**
   - **Diisi Sejak Hari Pertama:** Master 26 Puskesmas, 231 Desa/Kelurahan, Pustu/Poskesdes, Pegawai/Nakes (termasuk tarik otomatis **IHS Practitioner** via NIK & **Location ID** eksisting dari SATUSEHAT), Sekolah, Target Sasaran Pusdatin, serta Template Standar ILP Kabupaten.
   - **Verifikasi Kependudukan Legal (*Auto-Fill* Loket):** Dilarang menyalin atau menyimpan salinan penuh database penduduk Dukcapil di server Dinkes. Pendaftaran loket melakukan verifikasi *real-time* via **Web Service Dukcapil (berlandaskan PKS resmi)** dan/atau **IHS SATUSEHAT**; hanya penduduk yang terdaftar sebagai pasien/sasaran layanan aktif yang disimpan di database RME, dengan proteksi **anti-scraping/anti-ekspor bebas** (wajib cari by exact NIK/No.RM/BPJS atau Nama+Tgl Lahir+Desa).
   - **Pasien Darurat Tanpa NIK & *Soft-Merge*:** Mendukung registrasi sementara pasien gawat darurat (`Mr. X`/NIK tertunda verifikasi) dan penggabungan profil duplikat (*Soft-Merge*) oleh Admin tanpa menghapus riwayat klinis.

5. **Standardisasi Terminologi Nasional (Mapping Otomatis di Backend Go):**
   - **ICD-10** (Diagnosis + *Guardrail* 144 Diagnosa Tuntas FKTP), **ICD-9-CM** (Tindakan), **SNOMED-CT** (Keluhan/Alergi/Klinis), **LOINC** (Observasi TTV & Lab), **KFA** (Obat & Alkes), **SDKI/SLKI/SIKI PPNI** (Askep), serta skenario **Bayi Baru Lahir menggunakan NIK Ibu** di SATUSEHAT.

6. **Aturan Format Cetak & Ekspor:**
   - **PDF (`read-only` + QR Verifikasi via Typst CLI):** Resume Medis, Resep, Surat Keterangan, Hasil Labkesmas, Paket Klaim Non-Kapitasi BPJS, SBBK GFK, Bukti Validasi SPM, Rekap e-Kinerja, & ST/SPPD/Kuitansi final.
   - **Excel (`.xlsx` via `excelize`):** Laporan bulanan (LB1, 10 Penyakit, SPM, W2, PWS KIA Form 1–4, Form 1–20 SIP), LPLPO, Stok Opname, BNBA terkontrol, RAB, serta template impor kegiatan luar gedung.
   - **Thermal / `@media print`:** Nomor antrean loket/kiosk, tiket kode akses Portal KIA/Lansia, dan etiket obat apotek.
   - **Word (`.docx`):** Dilarang keras untuk rekam medis pasien; hanya digunakan untuk draf **TOR/KAK** dan tata usaha surat dinas.

---

## 3. Pembagian 6 Ruang Kerja (*Role-Adaptive Workspaces*), Multi-Role, & e-Kinerja

Sistem mengadopsi prinsip **"Satu Layar Satu Fokus, Maksimal 4–5 Menu Utama per Peran, Bridging Otomatis di Belakang Layar, Laporan Terisi Otomatis, Bukti Kinerja Otomatis, Zero Config Nakes"**:

1. **Workspace 1 — RME Puskesmas (26 Unit — Berbasis 5 Klaster ILP):**
   - *Klaster 1–5:* Klaster 1 (Manajemen), Klaster 2 (Ibu, Anak, & Remaja — ANC, INC/PNC, Bayi/Balita, SDIDTK/KPSP, Imunisasi, UKS/Sekolah), Klaster 3 (Usia Dewasa & Lansia — PTM, Prolanis, Geriatri/P3G), Klaster 4 (P2M & Kesling — TB, HIV, Malaria, Jiwa/NAPZA, Surveilans W2, & modul kegiatan luar gedung non-klinis seperti IKL/STBM/Promkes/PE DBD), Klaster 5 (Lintas Klaster — UGD, Rawat Inap/PONED, Gigi, Farmasi, Lab).
   - *Loket & Kasir:* Pencarian cepat pasien, status BPJS, antrean, pembayaran retribusi/QRIS Bank Kalteng, buka kunci kasir surat keterangan. **DILARANG melihat SOAP/diagnosis/hasil lab pasien.**
   - *Dokter, Dokter Gigi, Perawat, & Bidan:* Layar *Single-Page Encounter* dengan **Sticky Patient Header 1 Baris**, **Pita Warna Map Digital** berpasangan dengan ikon (*Putih/Slate = Dewasa, Kuning = Anak/Remaja, Hijau = KIA/Bumil, Pink = Gigi, Merah = IGD/PONED, Oranye = P2M, Ungu/Teal = Lansia* — hanya tampil di UI internal, dilarang di TV ruang tunggu), daftar antrean maks 6 kolom, serta **Collapsible Navigation Rail (`~64px`) + Live Notification Badge** (gaya YouTube di Google TV) agar layar kerja klinis mencapai ~95% lebar layar namun badge antrean poli/resep/lab tetap terlihat.
   - *Farmasi Puskesmas (Apotek Unit):* Antrean e-Resep *real-time*, telaah resep, etiket thermal 1-klik, stok unit & Pustu (FEFO), LPLPO otomatis, serta **Guardrail POR (Penggunaan Obat Rasional)** untuk membatasi peresepan antibiotik pada ISPA non-pneumonia & diare non-spesifik serta injeksi pada myalgia.
   - *Lab Puskesmas:* Worklist order lab, validasi LOINC cepat, rujuk sampel ke Labkesda.
   - *Kepala Puskesmas & Admin:* Dashboard KPI unit (**10 Besar Penyakit, Peringatan W2/SKDR, Obat Terbanyak, Capaian SPM, Serapan BOK/DAU/BLUD, Meteran Real-Time KBK BPJS [Angka Kontak, RRNS, RPPT], Antrean & Waktu Tunggu + Kelengkapan RME 24 Jam, *Action List* wilayah kerja [TB mangkir, Bumil Risti, Gizi buruk, PRB], Alarm SIP/STR nakes 3 bulan sebelum habis & kalibrasi alkes ASPAK, serta stok kritis/ED**), Matriks Kesiapan Laporan Desa & Tutup Buku Bulanan, delegasi Plh dokter, manajemen *Trusted Device*, serta **Konfigurasi Operasional (Jadwal Shift / Poli)** secara kontekstual di sub-menu Administrasi.
   - **Multi-Role & Active Role Session:** Satu pegawai (satu akun/NIK) boleh memiliki banyak role. Session membawa tepat satu `active_role` yang dipilih via **Role Switcher** di header. Izin dihitung dari `active_role` yang sedang aktif SAJA (bukan union).
   - **Fitur Bukti e-Kinerja Mandiri (Self-Service Performance Log):** Setiap nakes dapat mengunduh **Rekap Bukti Kinerja Pegawai (`.xlsx`/`.pdf`)** per periode yang ditarik otomatis dari `audit_logs` dan `encounters` untuk diunggah mandiri ke aplikasi e-Kinerja BKD/Jaspel.

2. **Workspace 2 — `e-Pustu` & `UPKDK` (Jejaring Desa — 231 Desa/Kelurahan Aktif):**
   - Tablet/HP-*first*, PWA *Offline-First* (`IndexedDB` + opsi SQLite lokal Go untuk perangkat PC) dengan indikator status koneksi permanen, sinkronisasi outbox ke server pusat saat sinyal ada. Satu akun menaungi 1 desa aktif yang mengampu seluruh titik layanan fisik di desa tersebut (**Pustu, Polindes, Poskesdes** sebagai `service_point_type`), dengan identitas Nakes pemeriksa (`practitioner_id`) tetap tercatat sah demi PMK 24/2022 & SATUSEHAT, lengkap dengan sub-stok obat desa dan riwayat pasien terpadu dengan Puskesmas induk.

3. **Workspace 3 — `e-Posyandu` (Kader Balita, Lansia, & Remaja):**
   - *Ultra-simple Mobile-First* (4 tombol aksi utama besar), penyimpanan offline PWA `IndexedDB` + tombol **"Unduh Cadangan Data Offline (.json/.xlsx)"**, impor BNBA ASIK/SSI & Template Excel resmi agar kader tidak kerja ganda. **DILARANG melihat riwayat pengobatan dokter maupun diagnosis sensitif.**
   *(Catatan teknis perangkat kader: PWA browser mendukung pembacaan timbangan Bluetooth standar pada Chrome Android/Desktop, sedangkan perangkat iOS/HarmonyOS menggunakan input manual super cepat atau Impor Excel/ASIK karena Safari iOS tidak mendukung Web Bluetooth).*

4. **Workspace 4 — `GFK / e-Farmasi Kabupaten`:**
   - Stok Pusat (Batch/ED/FEFO), LPLPO 26 Puskesmas, SBBK PDF otomatis yang langsung menambah stok Puskesmas & Pustu/UPKDK, Radar Obat Kritis/ED, & integrasi **SSL-SMILE**. **ZERO PATIENT DATA.**

5. **Workspace 5 — `e-Labkesmas` / Labkesda Kabupaten:**
   - Alur pelacakan spesimen barcode (*Diterima -> Diperiksa -> Validasi PJ -> Selesai*), parameter **LOINC**, terima rujukan sampel dari 26 Puskesmas, cetak PDF ber-QR via Typst, kirim hasil otomatis ke RME pengirim, serta siap dikembangkan ke **LIS (alat lab otomatis)**.
   - **Jenjang Labkesmas (KMK 1801/2024):** Lab Puskesmas = Labkesmas tingkat 1 (fungsi 1–5: spesimen klinik dasar, skrining sampel lingkungan/pangan/vektor dengan Sanitarian Kit, surveilans berbasis lab, data, komunikasi). Labkesda = tingkat 2 (fungsi 1–8: pemeriksaan lanjutan seperti elektrolit, bilirubin, NAPZA, uji lingkungan metode SNI/APHA, plus pelatihan SDM, logistik reagen, dan penjaminan mutu/PME bagi Puskesmas). Rincian: `docs/catatan-labkesmas.md`.

6. **Workspace 6 — `A-Dinkes` (Admin & Pimpinan Dinas Kesehatan — Lintas Bidang Yankes, P2P, Kesmas, SDK, Sekretariat):**
   - Akses VPN/IP Kantor + wajib TOTP Offline. **Dashboard Peringatan Dini & GIS Kab. Kapuas** (SKDR/KLB, 12 Indikator SPM, Stunting), Radar Kritis/ED GFK+26 Puskesmas, pemantauan Bumil Risti/TB, kesehatan operasional 26 Puskesmas, **Dashboard *Sync Monitoring* SATUSEHAT/P-Care + tombol Kirim Ulang**, status **Tutup Buku Bulanan 26 Puskesmas (`VERIFIED_ON_TIME` vs `AUTO_LOCKED_SYSTEM`)**, **Konfigurasi Bridging & API (BPJS/SATUSEHAT/Dukcapil)** yang terisolasi dari Puskesmas *(diperbarui Bagian 14: kredensial PCare/SATUSEHAT/SISRUTE diisi Admin Puskesmas masing-masing; `A-Dinkes` hanya memantau statusnya dan tetap mengelola kredensial tingkat kabupaten seperti Dukcapil)*, ringkasan BLUD, & **Panel Kesehatan Sistem**.
   - **Pemisahan Akses Bidang:** Agregat anonim untuk manajemen/Sekretariat/`SatuData`, sedangkan BNBA sensitif (HIV/TB/ODGJ) terkunci SK bidang terkait + tercatat di `audit_logs`.

*Catatan Fleksibilitas Unit:* Tersedia **Saklar Modul per Puskesmas (*Progressive Feature Toggle*)** agar Puskesmas non-Ranap atau yang bermigrasi bertahap tidak terbebani menu yang belum mereka jalankan.

---

## 4. Ruang Lingkup Fitur Klinis, Anjungan, Pelaporan, & Portal Publik/Pasien

### A. Pelayanan Rawat Jalan (4 Mode Layar Otomatis)
1. **Mode `Kunjungan Sakit`:** Form lengkap Anamnesa, TTV (*auto-fill* Web Serial/BLE), Antropometri/Z-Score WHO & kurva KMS, Askep **SDKI/SLKI/SIKI (PPNI)** dengan *auto-suggest* (+ Asuhan Kebidanan), Fisik / **Odontogram Interaktif Poli Gigi** / ANC 10T/12T standar KIA terbaru, Diagnosis ICD-10 (+ Guardrail 144 Diagnosa Tuntas FKTP $\le 2\%$), **Template SOAP & Paket Resep/Racikan**, **Clinical Alert** (Alergi, Bumil Risti 4T/KEK, TB mangkir), e-Resep KFA, Order Lab, & Rujukan, Otomatis bridging ke **SATUSEHAT** & **BPJS P-Care (`Kunjungan Sakit`)**
2. **Mode `Kunjungan Sehat`:** Layar ringkas 1 halaman (tanpa form diagnosa sakit): Antropometri + TTV dasar, lalu sub-layanan: Imunisasi (**wajib Batch/Lot Number & ED Vaksin**), ANC/KB rutin, Konseling, serta **Surat Keterangan Otomatis** (Kirkes Berbadan Sehat, Catin [HB, GolDar, Triple Eliminasi, TT, KEK], Bebas Narkoba SKBN, Sakit, Buta Warna, Kematian, SKL, Istitha'ah dasar — lengkap dengan penomoran otomatis, kunci kasir BLUD/QRIS, & QR Verifikasi), Otomatis bridging ke **BPJS P-Care (`Kunjungan Sehat` — menaikkan Angka Kontak KBK)** & **SATUSEHAT**.
3. **Mode `Kunjungan CKG` (Cek Kesehatan Gratis — *Single Entry* ke SATUSEHAT):** Tiket SATUSEHAT / NIK, Checklist Paket 4 Meja sesuai siklus hidup (Bayi/Balita, Anak Sekolah, Dewasa, Lansia), pemeriksaan PoCT (gula darah, profil lipid, Hb, indera), **Mesin Kuesioner Dinamis (FHIR `Questionnaire`/`QuestionnaireResponse`) dengan *Auto-Scoring*** (PUMA, SRQ-29, SDQ, PHQ-4/9, GAD-7, EPDS, ASSIST/AUDIT, SKILAS/ICOPE, Barthel Index/AKS, GDS-15, AMT/Mini-Cog/AD8, MNA-SF, KPSP/M-CHAT-R, FINDRISC, Risiko Kardiovaskular WHO — memakai terjemahan baku Kemenkes/profesi), Tombol 1-Klik Alihkan ke Dokter jika PoCT/TTV abnormal, & Rapor CKG (PDF+QR).
4. **Mode `Kunjungan Lainnya`:** Ambil Obat Rutin PRB/TB, Kontrol Luka, Kunjungan Rumah (*Home Visit*), & Kegiatan Kelompok Prolanis, Otomatis mengirim ke **BPJS P-Care (`Kontak Tidak Langsung / Kegiatan Kelompok`)** & mengurangi stok obat rutin.

### B. Spesifikasi Layar Master Pasien & Detail Demografi Loket (Lintas Puskesmas)
1. **Layar Master Pasien & Kartu Keluarga (`/pasien`):**
   - **Pencarian Cepat & Filter Terindeks:** Berdasarkan Nama, NIK, No. RM, No. BPJS, atau Tanggal Lahir (didukung `pg_trgm`) — mendukung **Auto-Fill Lintas Puskesmas** (pasien terdaftar di PKM A otomatis dikenali saat berobat ke PKM B).
   - **Tabel Data Rapi:** No, No. e-RM Utama, No. RM Lama, Nama Pasien + Pita Risiko (Hipertensi/Stroke/Diabetes badge), NIK, No. Penjamin, Jenis Kelamin, Tempat/Tgl Lahir, Kelurahan, Alamat, Tombol Aksi (Label, Lihat Detail).
   - **Tombol Aksi Utama:** `Verifikasi Profil Pasien`, `Fitur Tunda`, dan `Buat Baru` (Registrasi Baru dengan validasi).
2. **Layar Detail Pasien & Riwayat (`/pasien/show/{id}`):**
   - Dibuka via **Slide-Over Drawer** di sisi kanan (HTMX), bukan modal bertumpuk.
   - **Demografi Lengkap:** Puskesmas, e-RM, Penjamin, No Penjamin, No KK, NIK, IHS Number, Nama, Jkel, Tempat/Tgl Lahir, Alamat, RT/RW, Pekerjaan, Agama, Pendidikan, Marital, WN, Nama Ayah/Ibu.
   - **Riwayat Kunjungan & Lintas Faskes:** 10 pendaftaran terakhir (Tgl, Instalasi, Poli, Puskesmas, Skrining/ICD-10), serta tab **Resume Medis Lintas Puskesmas** (terbuka hanya atas *consent* pasien saat kunjungan aktif & tercatat di `audit_logs`).
   - **Standar Pemeriksaan Siklus Hidup:** Mengacu standar nasional **Buku KIA**, **Buku Lansia (P3G)**, dan **Buku Rapor Kesehatanku (Sekolah/UKS)** (+ cetak ringkasan fisik).

### C. Pelayanan UGD, Rawat Inap, & PONED 24 Jam (6 Tab Terpadu)
*(Menghapus formulir RS tipe A/B yang tidak relevan di FKTP: Observasi Transfusi Darah, Checklist Kamar Bedah/OK/Tourniquet/ICU, Clinical Pathway NIC/NOC, serta parameter Lab RS seperti LCS/PSA/AFP).*
1. **Tab 1 — Masuk, Triase IGD & Persetujuan:** Triase IGD, *General/Informed Consent*, **Surat Perintah Rawat Inap (SPR)** (wajib indikasi medis), Catatan Serah Terima IGD->Ranap, **Persetujuan Rawat Inap Terpadu** (gabungan Persetujuan Dirawat + Orientasi 3P + Persetujuan Pengelolaan Obat), **Penolakan Dirawat / Pulang Paksa** tersendiri, serta *Bed Monitoring*.
2. **Tab 2 — Asesmen Awal Medis & Keperawatan:** Medis Dokter + Keperawatan ringkas (**B1 Pernapasan, B2 Sirkulasi, B3 Persarafan, B4 Eliminasi, B5 Pencernaan, B6 Kulit/Muskuloskeletal** — detail melebar bila abnormal), Skrining Nyeri (PQRST), Risiko Jatuh (**Morse Fall Scale terkoreksi** [`25`/`15`; rentang `0–24`, `25–44`, `≥45`] & **Humpty Dumpty** anak), Skrining Gizi.
3. **Tab 3 — Observasi, Grafik TTV & Skor EWS Otomatis:** Grafik TD/Nadi/Suhu/RR/SpO2/O2 & cairan per jam; **EWS Modified** otomatis (skor $\ge 3$ trigger alert). Form **VIP Phlebitis** (skor urut `0–5` & koreksi *Pireksia* — muncul bersyarat bila terpasang infus), **ISK Kateter** (bila pasang kateter), & **Dekubitus** (1 skala tunggal — bila tirah baring).
4. **Tab 4 — CPPT Lintas Shift & e-MAR (Pemberian Obat):** CPPT Dokter/Perawat/Bidan/Gizi + Askep SDKI/SLKI/SIKI; dukungan instruksi jarak jauh (`Phone/Verbal Order`) dengan **Remote Sign-Off** & Plh Dokter; tab **e-MAR** terintegrasi resep (gabungan Oral/Parenteral, kode `CHK/GIV/REJECT/FASTING/COND/ABSENT` + tombol cetak PDF **Pernyataan Menolak Minum Obat** saat status `REJECT`).
5. **Tab 5 — Khusus PONED & Persalinan** *(muncul bersyarat pada kasus kebidanan)*: Asesmen Kala I–IV & Nifas, **Partograf Digital WHO**, Catatan Bayi Baru Lahir (Apgar, IMD, Vit K1, Salep Mata, Hb0), **Bukti Pengambilan Sampel SHK** (syarat mutlak klaim persalinan PMK 3/2023), pencatatan Ambulans, & **SKL** terhubung Adminduk (SATUSEHAT–SIAK / 3-in-1 Disdukcapil).
6. **Tab 6 — Pulang, Resume Medis, Surat & Paket Klaim BPJS:** Resume Medis Pulang 90% otomatis, Pra-Rujukan, Surat Dirawat/Istirahat/Kontrol/Kematian (PDF+QR), **Panel Checklist Klaim Non-Kapitasi BPJS** (RITP/Persalinan) dengan tombol **Unduh Gabungan Paket Klaim PDF** (terhubung ke perhitungan Jasa Pelayanan / Jaspel BLUD).

### D. Kiosk, IoT, Pencarian, Impor Excel, Pelaporan Berjenjang, & Validasi SPM Ter-Masking
1. **Kiosk Antrean Pasien:** Rute `/kiosk-mandiri` (Chromium `--kiosk-printing`/PWA) di laptop/tablet Puskesmas sebagai pengganti mesin antrean konvensional:
   - Input via **Scan Barcode Kartu BPJS / QR IKD** atau ketik NIK, dengan penyamaran nama di layar konfirmasi (UU PDP).
   - **Pasien Lama** melewati **Filter Kegawatdaruratan (*Red Flag*)** -> prioritas merah IGD/PONED, lalu memilih keluhan lewat **Kartu Ikon Besar + Panduan Suara (TTS)** (ketik/suara opsional) dan **Matriks Triage Deterministik 5 Klaster**; **Pasien Baru / terkendala** otomatis diarahkan ke Loket khusus pendaftar baru.
   - Otomatis validasi BPJS P-Care *real-time* (jika non-aktif/faskes luar kota, beri opsi daftar **Umum** atau ke **Loket**), sinkron **Antrol FKTP**, & cetak struk thermal; terhubung ke TV Ruang Tunggu dengan pemanggil suara otomatis (*Text-to-Speech*, tanpa pita warna P2M).
2. **Integrasi Alat Kesehatan (IoT):** Pembacaan otomatis timbangan, tensimeter, termometer, & pulse oximeter via Web Bluetooth / Web Serial (`SIG GATT 0x1810/0x181D/0x1809/0x1822`) atau *local bridge*; pengadaan alat baru **wajib mensyaratkan protokol terbuka (Bluetooth SIG GATT / USB Serial terbuka)** agar tidak terkunci ke aplikasi *proprietary*; hasil hanya bersifat *auto-fill* (*Human-in-the-Loop*).
3. **Pencarian Terpadu (`Ctrl+K`) & Sub-Pencarian Klinis:**
   - **Global Command Palette (`Ctrl+K`):** Pencarian cepat menu (sesuai RBAC), tema, daftar Puskesmas/Desa, & bantuan `?` (DILARANG menampilkan pasien di search bar global).
   - **Sub-Pencarian Spesifik (`pg_trgm`):** Master Pasien terkontrol, ICD-10/ICD-9-CM (sinonim awam + Top 20 Puskesmas), SDKI/SLKI/SIKI, dan Obat KFA/Lab LOINC (lengkap stok unit & ED/FEFO).
4. **Impor Massal Excel (`excelize`):** Unggah rekapan hasil kegiatan luar gedung yang dikerjakan secara *offline* (Posyandu Lansia/Balita, Posbindu PTM, CKG Sekolah/Komunitas) menggunakan **Template Excel resmi** dari aplikasi. Wajib melewati layar **Pratinjau & Validasi (*Dry-Run*)** (baris Hijau = Valid, Kuning = Peringatan, Merah = Error), **anti-duplikasi `(patient_id, visited_at::date, facility_id, activity_type)`**, pencatatan sumber `excel_import` di `audit_logs`, lalu otomatis masuk pelayanan & antrean SATUSEHAT.
5. **Harmonisasi 20 Formulir Permenkes 31/2019 (SIP) ke Integrasi Layanan Primer (ILP):**
   - *Klaster 1 (Manajemen):* Form 1 (Data Dasar Tahunan: Sarpras USG, SDMK/SIP/STR, BLUD), Form 16 (LPLPO Gudang), Form 20 (Tahunan Program: Dana Desa UKBM & Kemitraan).
   - *Klaster 2 (Ibu & Anak):* Form 4 (KIA/Gizi/Buku KIA), Form 5 (Imunisasi Lengkap Bayi/Baduta/WUS), Form 19 (Data Kelahiran), Form UKS & SDIDTK.
   - *Klaster 3 (Dewasa & Lansia):* Form 7 (Pengendalian PTM, Posbindu, IVA-SADANIS), Form 8 (Perkesmas Home Care KM-I s.d. KM-IV), Form 9 (Kesjaor & Akupresur), Skrining Lansia Barthel Index ADL (Tingkat Kemandirian A/B/C).
   - *Klaster 4 (P2M & Sanitasi / Promkes & Kesling):* **Form 2 (Laporan Bulanan Promosi Kesehatan)**, **Form 3 (Laporan Bulanan Kesehatan Lingkungan: Air Minum, Jamban, TPM, TTU)**, Form 6 (P2P Bulanan: TB, Kusta, DBD ABJ, Malaria, HIV, Sifilis, ISPA, Rabies), Form 17 (W2 SKDR Mingguan 21 Penyakit Potensi Wabah), dan Form 18 (W1 KLB 24 Jam).
   - *Lintas Klaster (UGD/Ranap/Apotek/Lab):* Form 10 (Kunjungan, Rujukan, Ranap, Utilisasi Lab LOINC, POR Farmasi), Form 11 (LB1 Kesakitan Umum ICD-10 dengan **10 Interval Umur Baku**: *0–7 hr, 8–28 hr, 1–11 bln, 1–4 th, 5–9 th, 10–14 th, 15–19 th, 20–44 th, 45–59 th, >59 th*, terpilah Kasus Baru vs Lama dan L/P), Form 12 (Gejala), Form 13 (Gigi & Mulut), Form 14 (10 Besar Penyakit Terbanyak), Form 15 (Data Kematian).
   - **Aturan Zero Reporting:** Pada ekspor resmi Excel dan PDF Form 1 s.d. 20, baris tanpa kasus tetap wajib dicetak lengkap dengan angka `0` atau `-` demi validitas audit epidemiologi Kemenkes (kecuali Form 14 yang memotong baris kosong sesuai peringkat). Di layar antarmuka web (UI), disediakan saklar *"Sembunyikan Baris Nol"* (aktif *default*) agar nakes nyaman membaca.
6. **Standarisasi Modul PWS KIA (Formulir 1–4):**
   - *Rumus Sasaran Baku:* Sasaran Bumil mengacu proyeksi Pusdatin per desa (KMK 920/2025); **Sasaran Bumil Risti = $20\% \times \text{Sasaran Bumil}$**.
   - *Form 1 (Ante Natal Care):* K1 Murni vs K1 Akses, K1 & K5 Dokter + USG (TM1/TM3), K4, K6 Standar PMK 21/2021, ANC 8x, TTD Fe1 & Fe3, Faktor Risiko 4T (Muda, Tua, Dekat, Banyak), Skrining ANC 10T/12T standar terbaru KIA, dan status imunisasi Td (T1–T5, T2+).
   - *Form 2 (Persalinan, Nifas, & BBL):* Sasaran Bulin, Persalinan Faskes (PF), Persalinan Nakes (PN), Penanganan Komplikasi (PK), Nifas Lengkap KF1–KF4, Vit A Nifas, Kunjungan Neonatal KN1 & KN Lengkap, Profilaksis BBL (Salep Mata, Vit K1, Hb0), dan **Sampel Skrining Hipotiroid Kongenital (SHK)**.
   - *Form 3 (Kesehatan Bayi & Balita):* Sasaran Bayi/Balita, Kunjungan Bayi Lengkap, Imunisasi Dasar Lengkap (IDL) & Baduta, SDIDTK minimal 2x setahun, MTBS, Vit A balita (Februari & Agustus), SKDN, dan status gizi Z-Score WHO.
   - *Form 4 (Pelayanan Kontrasepsi / KB):* Pasangan Usia Subur (PUS), KB Aktif (CPR), MKJP vs Non-MKJP, **KB Pasca Persalinan (KBPP)**, efek samping, dan *unmet need*.
7. **Arsitektur Pelaporan Berjenjang & Tutup Buku Terkendali:**
   - *Single Polymorphic Template:* 1 engine laporan dinamis di mana kolom pertama beradaptasi (*Titik Layanan di e-Pustu* $\rightarrow$ *Desa di Puskesmas* $\rightarrow$ *Puskesmas di A-Dinkes*).
   - *Lapis 1 — Aliran Operasional Real-Time (`LIVE_DRAFT`):* Setiap input layanan langsung mengalir ke pantauan berjalan Dinkes tanpa tombol kirim harian.
   - *Lapis 2 — Verifikasi Berjenjang (Tgl 1–5):* Tgl 1–3 penanggung jawab desa meninjau rekap gabungan desa (*pre-check* data offline tertunda) lalu menekan `Konfirmasi Selesai Bulan Ini`; Tgl 1–5 Kapus memantau Matriks Kesiapan Desa dan menekan `Tutup Buku & Sahkan Laporan Puskesmas` (`VERIFIED_ON_TIME`) paling lambat tgl 5 pukul 23:59 WIB.
   - *Lapis 3 — Auto-Lock Safety Net & Blank Spot (> Tgl 5):* Tepat **tanggal 5 pukul 23:59 WIB**, background worker otomatis membekukan *snapshot* laporan faskes yang belum tutup buku dengan status **`AUTO_LOCKED_SYSTEM`**. Data tablet wilayah *blank spot* yang baru masuk pasca tanggal 5 tetap tersimpan di RME pasien dan dialokasikan sebagai **Addendum Pelaporan** tanpa mengubah arsip *snapshot* resmi (pembukaan kunci hanya oleh Admin `A-Dinkes` tercatat di `audit_logs`).
8. **Modul Ekspor Bukti Validasi SPM Per Indikator (Permendagri 59/2021, PMK 6/2024, & UU PDP):**
   - Petugas berwenang dapat menarik daftar layanan terfilter secara spesifik per **1 dari 12 Indikator SPM** lengkap dengan bukti tanggal kunjungan dan pemenuhan standar klinis (tanpa mencampur seluruh kunjungan umum dan tanpa membocorkan SOAP lengkap).
   - **Auto-Masking & Pseudonimisasi Kasus Sensitif:** Untuk indikator **HIV/AIDS, ODGJ Berat, dan TB**, ekspor bukti verifikasi SPM **WAJIB** menyamarkan otomatis **Nama (`B*** S***`)** dan **NIK (`620301********04`)** dengan tanda bintang (`*`), membatasi alamat **hanya sampai tingkat Desa/Kelurahan & Kecamatan** (tanpa RT/RW, detail rumah, atau No. HP), serta menyertakan **Kode Unik Pseudonim Deterministik** (misal `SPM-HIV-7F2A9C`) agar verifikator/Inspektorat tetap dapat memvalidasi ketiadaan data ganda tanpa mengetahui identitas asli pasien.
   - Untuk indikator non-sensitif, tersedia opsi tombol ekspor **Ter-Masking (`*`)** untuk verifikator eksternal/lintas OPD, sedangkan akses BNBA utuh di layar aplikasi hanya untuk PJ Program/Bidan wilayah terkait dan seluruh unduhan tercatat di `audit_logs` (`EXPORT_SPM_EVIDENCE`).

### E. Portal Publik, Peta Drill-Down Wilayah QGIS, & Gerbang Masuk Petugas (*Split-Screen Login*)
1. **Halaman Depan Publik (`rme-puskesmas.kapuaskab.go.id`) + Peta Interaktif 2 Tingkat:**
   - Dapat diakses masyarakat umum tanpa login untuk melihat **informasi publik non-sensitif**: persentase capaian SPM kabupaten, jadwal & info layanan 26 Puskesmas/Posyandu, tarif retribusi resmi, serta fitur **Cek Keaslian QR Code** surat keterangan/hasil lab. Dilarang keras menampilkan identitas pasien atau kasus penyakit individu.
   - **Peta Wilayah *Drill-Down* 2 Tingkat (Ringan & Fokus):**
     * *Tingkat 1 (Peta Induk Kabupaten):* Memakai peta SVG ekspor QGIS 17 Kecamatan berwarna lokal (`viewBox` presisi `740 310 730 1860`, tanpa kotak putih A4, `pointer-events: none` pada label teks, tooltip nama kecamatan).
     * *Tingkat 2 (Peta Terisolasi per Kecamatan via HTMX):* Mengklik salah satu kecamatan (`/public/kecamatan/{kode_kec}`) langsung mengganti kanvas menjadi **HANYA peta kecamatan terpilih** beserta pin lokasi Puskesmas & Pustu/UPKDK di dalamnya serta tombol `« Kembali ke Peta Kabupaten` (disertai fallback daftar interaktif jika peta kecamatan belum diunggah).
     * *Kartu Profil & 4 Tab Akuntabilitas Publik Puskesmas:* Mengklik pin Puskesmas (`/public/puskesmas/{id}`) menampilkan profil unit (Nama, Kode, Jenis Ranap/Non-Ranap/PONED, Alamat, Jam Pelayanan, Wilayah Kerja desa binaan, tautan **"Petunjuk Arah (Google Maps)"** gratis) serta **4 Tab Capaian Publik dari tabel *cache pre-computed***: 12 Indikator SPM, Kinerja PKP (`e-PKP`), Mutu (`SIMUTU`), dan Ringkasan Realisasi Anggaran Makro (`e-BLUD`/BOK — bebas rincian jaspel/gaji individu).
     * *Mode Peta Jalan (OpenStreetMap + Leaflet):* Dimuat secara *lazy-load* hanya saat tab peta jalan diklik.
2. **Menu Masuk Petugas (Pojok Kanan Atas Header + Taskbar Dock ala macOS):**
   - Tombol **`Masuk Petugas ▾`** dan *Taskbar Dock* cepat menyediakan pilihan portal: **RME Puskesmas**, **Pustu/UPKDK**, **e-Posyandu**, **GFK**, **Labkesda/Labkesmas**, dan **Admin Dinkes (`A-Dinkes`)** *(akses `A-Dinkes` dibatasi jaringan/VPN kantor + TOTP)*.
3. **Layar Login Terbagi 2 (*Split-Screen*) per Portal:**
   - **Sisi Kiri:** Sapaan unit kerja (*"Selamat Datang Kembali, Puskesmas A"* via *Trusted Device* / sub-URL), latar warna medis menenangkan, serta ilustrasi vektor SVG kesehatan (stetoskop, ambulans, rekam medis, lambang Puskesmas & Pemkab Kapuas; menyusut di layar HP).
   - **Sisi Kanan:** Kartu login berbingkai rapi dengan tombol ikon mata (*show/hide password*). Tombol login awal berwarna Teal/Amber lembut (dilarang merah awal); saat memproses, **bingkai berpendar CSS (`conic-gradient`)** mengelilingi kotak login; saat berhasil, **tombol berubah menjadi hijau dengan tanda centang (`✓`)** dan **pendaran berhenti menyala hijau stabil (`0.4–0.6s`)** sebelum masuk dashboard; jika gagal, berhenti merah.

### F. Portal Pasien Mandiri — Buku KIA & Buku Lansia Digital (Akses Publik Ibu Hamil & Lansia)
1. **Dasar & Tujuan:** Memenuhi hak akses pasien atas informasi rekam medis dirinya (UU 17/2023 Pasal 276 huruf e & Pasal 296; UU PDP Pasal 7 & Pasal 32) bagi ibu hamil dan lansia di Kab. Kapuas yang tidak menggunakan aplikasi *SATUSEHAT Mobile*.
2. **Arsitektur *Read-Only*:** Modul `patient_portal` di dalam repositori `rme-kapuas-app` (layout `patient_portal.html`; pengganti `web-kesehatan-lansia` / Portal KIA & Lansia) membaca secara *read-only* dari database inti RME (tanpa input ganda oleh nakes).
3. **Keamanan Login 3 Faktor & Kode Berganti Tiap Kunjungan:**
   - Ibu hamil/lansia (atau wali resmi) masuk memakai **`NIK` + `Tanggal Lahir` + `Kode Akses Acak 8–10 Karakter Alfanumerik`** yang di-hash Argon2id dan diberikan saat selesai pelayanan (tercetak di struk/tiket pulang atau via WA *opt-in*).
   - Setiap kali pasien berkunjung baru, **kode akses lama otomatis hangus** dan diterbitkan kode baru (TTL maksimal 6 bulan). Dilindungi *rate limiter*, blokir 5x gagal, pesan error netral (anti-enumerasi NIK), dan *idle timeout* 15 menit.
4. **Batasan Konten (UU PDP Pasal 33):** Menampilkan ringkasan **Buku KIA** (TTV, BB/Z-Score, HB, jadwal ANC/imunisasi, KIE) & **Buku Lansia** (tensi, gula darah, kolesterol, IMT, jadwal kontrol, obat rutin). Hasil lab sangat sensitif (seperti HIV reaktif atau psikiatri risiko tinggi) otomatis ditahan dan diarahkan untuk konsultasi tatap muka dengan dokter.

### G. Interoperabilitas Eksternal & Ekosistem Manajemen Dinkes
1. **Gerbang BPJS Kesehatan:** **P-Care BPJS**, **Antrol FKTP / Mobile JKN**, **i-Care JKN**, serta **Rekap Klaim Non-Kapitasi BPJS**.
2. **Gerbang Kemenkes (SATUSEHAT Single Gateway):** Master Data, Rawat Jalan, IGD, PONED, Farmasi, Lab, Imunisasi, Gigi, **CKG (*Single Entry* ASIK/SSI)**, serta integrasi program **SITB (TB)**, **SIHA (HIV)**, **SIMKESWA (Jiwa)**, **E-SISMAL (Malaria)**, **SIGIZI/ASIK**, **SSL-SMILE**, dan **SATUSEHAT Rujukan / SISRUTE** (+ cadangan Export Excel masa transisi).
3. **Integrasi Adminduk & RSUD:**
   - **SIAK Terpusat (KK, Akta Kelahiran, & KIA Otomatis):** Data kelahiran dari PONED/KIA dikirim lewat jalur resmi **SATUSEHAT–SIAK** dan/atau modul **SKL Digital (PKS Disdukcapil Kapuas / 3-in-1)**; setelah verifikasi & TTE Dukcapil, dokumen dikirim ke email orang tua atau siap cetak di Puskesmas.
   - **SIMRS Khanza RSUD:** Lewat **SATUSEHAT & SATUSEHAT Rujukan (PMK 16/2024)** + **REST API Middleware *read-only*** di server Khanza (dilarang *direct MySQL connection*) untuk rujuk balik (PRB), persalinan/PWS KIA, info bed & jadwal poli, dan setoran kasus SPM/TB/PTM warga Kapuas.
4. **Integrasi Internal Dinkes, Keuangan, & Layanan Tambahan:**
   - **`e-PKP`** & **`SIMUTU`** (tarik capaian UKP/UKM & INM waktu tunggu otomatis).
   - **`e-BLUD`:** Jurnal pendapatan retribusi/QRIS & pemakaian obat (2 arah), hitung Jaspel, serta **AI Asisten TOR/KAK (`.docx`) & RAB (`.xlsx`)** di mana **angka harga & perkalian wajib dihitung deterministik oleh Go dari Database Master SSH/SBU Kab. Kapuas & SIPD** (AI hanya menyusun narasi & rekomendasi pos item), lalu mengalir ke **ST/SPPD & Kuitansi (PDF)**.
   - **QRIS Bank Kalteng:** QRIS Statis (Fase 1) -> QRIS Dinamis via SNAP BI / *Host-to-Host* + Webhook `LUNAS` (Fase 2).
   - **`SatuData`:** Tarik agregat statistik non-identitas terjadwal.
   - **Layanan Tambahan (Fase Lanjutan):** Notifikasi WhatsApp, Persetujuan pasien (wa_opt_in) beserta nomor HP aktif mulai dikumpulkan di loket pendaftaran sejak Fase 1 agar saat Fase 2 diaktifkan, sistem pengingat dapat langsung berjalan (wajib `wa_opt_in`, *Quiet Hours* `08.00–17.00 WIB`, tanpa sebut penyakit sensitif, & otomatis dibatalkan jika pasien sudah kontrol lebih awal, resep batal, atau berstatus **meninggal dunia**), Portal Pelaporan Ringan Fasyankes Swasta, & Portal Publik lanjutan.

---

## 5. Modul Cetak Terpusat & Master Template Baku

1. **Prinsip Cetak Kontekstual & Terpusat:**
   - Tombol cetak **melekat pada aksi/layanan** di setiap modul, bukan menu global.
   - Template cetak dikelola terpusat di repositori (`templates/typst/` dan `templates/thermal/`) dengan nomor versi — BUKAN template bebas per Puskesmas; kop/logo dinamis per unit lewat context Typst.
2. **Katalog Template Baku:**
   - *Thermal:* Etiket Obat, Label Pasien/Barcode RM, Tiket Antrean, **Tiket Kode Akses Portal KIA/Lansia**.
   - *Struk/Kwitansi:* Struk Kasir Retribusi (Thermal) + Kwitansi Resmi Ber-QR (PDF).
   - *Full Page A4 (Typst PDF ber-QR):* Surat Keterangan Sakit/Sehat/Kirkes/Berobat/SKBN/Buta Warna/Kematian, Sertifikat Catin, Rujukan BPJS/Manual, Informed Consent/Refusal, Resume Medis, Hasil Lab, SKL, Partograf WHO, Rapor CKG, **Bundel Paket Klaim Non-Kapitasi BPJS**, **Rekap Bukti e-Kinerja Pegawai**, & **Laporan Bukti Validasi SPM Ter-Masking**.

---

## 6. Keamanan, Desain UI, Wilayah Sulit Akses, Migrasi, & Optimalisasi 25 Tahun

1. **Keamanan Berlapis (*Defense in Depth*):**
   - Server **Linux** Diskominfosantik (anti-BSOD); Go tanpa `panic()` + `recover()` pada router & worker; SSR + HTMX (*Zero API Exposed di DevTools*, Cookie `HttpOnly/Secure/SameSite=Strict`, CSRF, Anti-IDOR).
   - **Autentikasi Ramah Sinyal Lemah:** Argon2id; *Idle Timeout* 30 mnt (popup menit ke-28); *Trusted Device*; Captcha SVG lokal (3x gagal) + Lockout 5x gagal (15–30 mnt) + Honeypot + Rate Limiter; **TOTP Offline** wajib untuk `A-Dinkes`/Kapus/Admin/GFK atau perangkat baru; Passkey/WebAuthn; reset password tatap muka via Admin Puskesmas; pengingat ganti password 3–6 bulan; VPN/IP Whitelist Admin; Backup 3-2-1 + uji restore bulanan; VA/Pentest CSIRT/BSSN.
2. **No Hard Delete & Retensi 25 Tahun:** Dilarang `DELETE`; gunakan status `cancelled`/`void`, Addendum, & *Soft-Merge*.
3. **Standar Desain Visual, Tonal Elevation, & *Impeccable Polish*:**
   - **Tonal Elevation:** Canvas `#F8FAFC`, Surface Kartu `#FFFFFF`, Sub-Surface `#F1F5F9`, border tipis `1px solid rgba(15, 23, 42, 0.08)`, Mode **Light / Campuran / Dark (`#0B1120` & `#111827`)**, font lokal `Plus Jakarta Sans` + `Roboto` + `Roboto Mono` (`tabular-nums`).
   - **Anti-Pattern UI:** Dilarang gaya DaisyUI mentah tanpa kustomisasi border/padding, dilarang horizontal scrollbar di layar 1366px, maksimal 3 badge per baris tabel, Slide-Over Drawer kanan tanpa modal bertumpuk, *empty state* tenang & validasi form *inline*, serta sentuhan taktil CSS-only & Taskbar Dock macOS (tanpa `scale > 1` di baris tabel klinis).
   - **Collapsible Navigation Rail & Live Badge:** Sidebar kiri dapat diciutkan menjadi jalur ikon vertikal ramping (`~64px`) lengkap dengan *badge* jumlah antrean/resep/lab *real-time* dan *tooltip* hover (status ciut/terbuka tersimpan di `localStorage` per pengguna).
4. **Ketahanan Jaringan & *Change Management*:** SSR+HTMX hemat kuota; PWA *Offline-First* (`IndexedDB` di HP kader, opsi biner Go + `modernc.org/sqlite` di PC); Impor Excel `.xlsx`; Mode Input Susulan (*Backdate* terkontrol); opsi *Mini Edge Server* lokal + UPS; tombol `?` kontekstual (+ video YouTube `Unlisted` 2 menit), Changelog *"Apa yang Baru?"*, Mode Latihan (*Sandbox* pegawai), Tim Champion 26 Puskesmas, Helpdesk, UAT & *Load Testing*, serta **Paket Formulir Darurat Offline (*Downtime PDF Pack*)** yang tersimpan di cache browser masing-masing Puskesmas bersama **Halaman/Banner Status Layanan** apabila terjadi gangguan jaringan menuju server Diskominfosantik.
5. **Strategi Migrasi (12 Bulan):** *Database dump* dari vendor lama sebelum *cut-off*; Auto-Fetch IHS Nakes; Pipeline Staging & Cleansing; **Tab *Read-Only Legacy Viewer*** demi kepatuhan retensi 25 tahun PMK 24/2022.
6. **Optimalisasi & Pemeliharaan Berkala (Keberlanjutan 25 Tahun):**
   - **Pemeliharaan Database Non-Stop:** Partisi tabel sejak migrasi awal (`audit_logs`, `encounters`, `outbox_jobs`) dipadukan dengan `REINDEX CONCURRENTLY` pada jam dini hari sehingga performa pencarian tetap di bawah target tanpa mengganggu layanan IGD/PONED 24 jam.
   - ***Ephemeral Housekeeping* Terjadwal:** Pembersihan otomatis data sementara yang kadaluwarsa (sesi login, Captcha SVG, file *temp* impor Excel) serta pengarsipan *payload* antrean *outbox* yang telah sukses terkirim `> 90 hari` (**dilarang menghapus data rekam medis maupun `audit_logs`**).
   - **Tata Kelola Operasional Rutin & Panel Kesehatan Sistem:** Pembersihan *Dead-Letter Queue* bridging setiap minggu, rekonsiliasi profil pasien darurat (*Soft-Merge*), penonaktifan otomatis/berkala akun nakes mutasi (`inactive`) atau SIP kedaluwarsa, audit latensi & kuota per triwulan, pemindaian keamanan `govulncheck` & *patch* server Linux bulanan, uji *restore* backup 3-2-1 bulanan, serta pemantauan terpusat lewat **Panel Kesehatan Sistem** di ruang kerja `A-Dinkes`.

---

## 7. Tahap Realisasi & Syarat Lulus Uji (*Go-Live Gate*)

* **FASE 0 (Bulan 1–3 — Percontohan / *Vertical Slice*):** Repo Go, CI (`gofmt`/`golangci-lint`/`go test -race`), skema DB berpartisi (`goose` + `sqlc`) & Pre-load Master Data Resmi (17 Kecamatan, 26 Puskesmas, 231 Desa aktif, 443.277 jiwa KMK 920/2025), **Portal Publik + Peta Drill-Down SVG QGIS + Split-Screen Login**, alur *end-to-end* 1 Puskesmas percontohan.
* **FASE 1 (Bulan 4–12 — Skala Penuh 26 Puskesmas):**
  1. * **FASE 1A (Bulan 4–9 — *Mandatory Cut-Over* Menggantikan Vendor Lama):**
    Full 6 workspace + *Collapsible Icon Rail*, Rawat Jalan 4 Mode (Sakit, Sehat, CKG, Lainnya), IGD/Ranap/PONED (6 Tab + SHK + Klaim BPJS), Farmasi (POR Guardrail)/GFK/Lab/Labkesda, `e-Pustu`/`e-Posyandu` + Impor Excel *Dry-Run*, Pelaporan Wajib & PWS KIA 1–4 + Auto-Lock Tgl 5, SATUSEHAT + P-Care/Antrol, QRIS Statis Bank Kalteng, & Migrasi Data 25 Tahun (*Legacy Viewer*).
  * **FASE 1B (Bulan 10–12 — Penguatan Lintas Program & *Go-Live Gate*):**
    Kelengkapan penuh 20 Form SIP PMK 31/2019, Ekspor Validasi SPM *Auto-Masking*, Portal Pasien Mandiri KIA/Lansia, *e-Kinerja Mandiri*, Kiosk Chromium (`--kiosk-printing`), & IoT Bluetooth. *(Seluruh skema DB disiapkan di Fase 0/1A).*
    **Syarat Lulus Uji (*Go-Live Gate*):** 100% arsip 25 tahun teramankan, *Shadow Run* paralel 2 minggu (Puskesmas perkotaan/Ranap + terpencil/Pustu), tingkat sukses *bridging* SATUSEHAT & P-Care **`≥ 98%`**, *Load Test* 26 Puskesmas serentak (`< 300 ms`), UAT Tim Champion, & lolos VA/Pentest sebelum memutus kontrak vendor lama.
  2. **Pelaporan Wajib Otomatis & Berjenjang:** Mesin Agregasi **PWS KIA Form 1–4** (dengan rumus Bumil Risti $20\%$), **Harmonisasi 20 Form SIP PMK 31/2019** (termasuk LB-1 10 kelompok umur & aturan *Zero Reporting*), serta **Alur Verifikasi Berjenjang + Auto-Lock Tgl 5 pukul 23:59 WIB + Addendum *Blank Spot***.
  3. **Ekspor Validasi SPM Auto-Masking**, **Portal Pasien KIA/Lansia**, **e-Kinerja Mandiri**, SATUSEHAT + BPJS P-Care/Antrol, QRIS Statis Bank Kalteng, migrasi vendor (*Read-Only Legacy Viewer*), UAT & *Load Testing* 26 Puskesmas serentak (`< 300 ms`), *Shadow Run* 2 minggu, & *Rollout*.
* **FASE 2 (Pasca Go-Live Stabil):** Use case lanjutan SATUSEHAT (SITB/SIHA/Simkeswa/Sismal/Sigizi/SSL-SMILE/Rujukan), SATUSEHAT–SIAK / 3-in-1 Disdukcapil, SIMRS Khanza RSUD, SSO Portal Satu Pintu, `e-PKP`/`SIMUTU`/`SatuData`/`e-BLUD` (AI TOR/KAK + RAB deterministik SSH/SIPD), QRIS Dinamis Bank Kalteng, TTE BSrE, WA Notifikasi Quiet Hours (+ guardrail meninggal/batal), Portal Fasyankes Swasta, & Mini Edge Server.

---

## 8. Addendum Kesiapan Produksi, Operasional Klinis, & Tata Kelola (Tambahan v3.5+)

> Bagian ini ditambahkan tanpa mengubah atau mengurangi satu pun ketentuan pada Bagian 1–7 di atas.

1. **Siklus Hidup Rekam Medis & Penguncian (*Encounter Sign & Lock*):**
   - Setiap kunjungan memiliki status terkontrol (`IN_PROGRESS` $\rightarrow$ `SIGNED/LOCKED`). Pengisian RME ditargetkan selesai dan dikunci oleh DPJP/penanggung jawab maksimal 24 jam setelah pelayanan berakhir (mendukung KPI kelengkapan RME 24 jam).
   - Setelah status `SIGNED/LOCKED`, catatan klinis inti tidak dapat diubah langsung; seluruh perbaikan wajib dicatat melalui mekanisme **Addendum (`medical_record_amendments`)** lengkap dengan timestamp, alasan koreksi, dan identitas pengubah.
2. **Kelengkapan Operasional Farmasi, Alergi, & Tarif Temporal:**
   - **Alur Farmasi Lengkap:** Mendukung peresepan **Obat Racikan (Puyer/Salep)** dengan konversi unit terkecil, status **Obat Kosong / Tebus Luar** agar antrean apotek tidak macet, serta **Retur Obat Rawat Inap** saat pasien pulang/meninggal agar sisa stok kembali tercatat akurat.
   - **Peringatan Alergi Lintas Kelas:** e-Resep otomatis memeriksa riwayat alergi obat pada profil pasien dan memicu peringatan klinis sebelum resep disimpan.
   - **Tarif Retribusi Temporal:** Master tarif retribusi daerah (Perda) dan paket layanan wajib mendukung masa berlaku tanggal (`effective_from`–`effective_to`) serta menyimpan *snapshot* nominal pada setiap tagihan agar laporan keuangan BLUD historis tetap akurat saat terjadi perubahan Perda tarif.
3. **Konsul / Rujukan Internal Antar-Klaster & Manajemen Kematian Lintas Modul:**
   - **Konsul Internal 1 Hari:** Pasien yang dirujuk antar-klaster atau antar-poli di dalam Puskesmas pada hari yang sama dicatat sebagai rujukan internal terhubung dalam satu episode layanan tanpa menggandakan penghitungan kontak BPJS secara tidak sah.
   - **Otomatisasi Status Kematian:** Pencatatan kematian pasien secara otomatis menonaktifkan status layanan aktif pasien, membatalkan seluruh jadwal kontrol & antrean notifikasi WA keluar, serta mengalirkan data ke Formulir 15 SIP dan antrean Data Balikan Adminduk (SATUSEHAT–SIAK / Disdukcapil).
4. **Privasi Ekspor e-Kinerja Mandiri & Manajemen Lampiran Medis:**
   - **Batasan Privasi e-Kinerja (UU PDP):** File rekap **Bukti e-Kinerja Mandiri** (`.xlsx`/`.pdf`) yang diunduh pegawai untuk portal e-Kinerja BKD **DILARANG mencantumkan NIK, Nama Lengkap Pasien, Alamat, maupun Diagnosis sensitif**. File cukup memuat identitas nakes, tanggal/jam, jenis layanan/tindakan, inisial/register ter-masking, serta volume kinerja, dan hanya dapat diunduh untuk akun pegawai bersangkutan (atau oleh Kapus/Admin untuk verifikasi internal).
   - **Lampiran Dokumen/Foto Klinis:** Unggahan dokumen penunjang eksternal (hasil USG/EKG/foto luka/surat rujukan) wajib melewati validasi file aman, pembersihan metadata lokasi/EXIF, dan hanya diakses melalui jalur terotorisasi yang tercatat di `audit_logs`.
5. **Target Pemulihan Bencana (*DRP*), DFO Kemenkes, & Rujukan Prototipe UI:**
   - Server produksi menerapkan target **RPO $\le 15$ menit** dan **RTO $\le 2$ jam**, dilengkapi prosedur aktivasi **Downtime PDF Pack** lokal Puskesmas bila jaringan terputus.
   - Seluruh pengendalian teknis didokumentasikan untuk pemenuhan Survei Keamanan RME pada portal **DFO (`dfo.kemkes.go.id`)** Kemenkes dan pendaftaran PSE Publik.
   - Desain antarmuka merujuk pada prototipe lokal **`SIKDA-RME-Preview.html`**.

---

## 9. Addendum Modul Manajemen Puskesmas (P1–P2–P3), SMD Otomatis, Kalkulator Sasaran Desa, & Sinergi `e-PKP`

> Bagian ini ditambahkan tanpa mengubah atau mengurangi ketentuan pada bagian sebelumnya.

1. **Batas Peran dengan `e-PKP` (*Single Source of Truth*):**
   - **SIKDA-RME (Klaster 1 — Manajemen)** berfungsi sebagai mesin data dan operasional harian/bulanan untuk siklus **P1 (Perencanaan)**, **P2 (Penggerakan & Pelaksanaan)**, dan **P3 (Pengawasan & Pengendalian Berjalan)** berbasis PMK No. 44 Tahun 2016 dan PMK No. 19 Tahun 2024 (ILP).
   - **`e-PKP`** tetap berperan sebagai portal resmi **Penilaian Kinerja Puskesmas (PKP)** dan verifikasi skor akhir oleh Dinkes. SIKDA-RME menyuplai otomatis angka *numerator/denominator* capaian program serta status keterlaksanaan P1–P2 ke `e-PKP` melalui **Internal REST API** guna mencegah entri data ganda.
2. **Modul P1 (Perencanaan Terjadwal, Analisis Masalah, SMD Otomatis, & MMD):**
   - **Pengingat Siklus P1 Otomatis:** Pada periode perencanaan tahunan (dapat dikonfigurasi oleh `A-Dinkes`, default **Juli–Agustus** dengan pengingat awal mulai Juni), dashboard **Kepala Puskesmas, PJ Klaster 1, dan Admin Puskesmas** menampilkan *Checklist* Siklus P1.
   - **Deteksi Celah Masalah Otomatis (*Gap Analyzer*) per Desa:** Menarik otomatis data SPM, capaian PWS KIA 1–4, 10 Penyakit Terbanyak, cakupan PTM/P2M, dan kondisi kesling per desa untuk menandai indikator tertinggal (*zona merah*) sebagai dasar identifikasi masalah.
   - **Survei Mawas Diri (SMD) Otomatis (*Gap-Driven*):** Berdasarkan celah masalah tiap desa, sistem menyusun **Draf Instrumen Kuesioner SMD Tertarget per Desa** yang mengambil pertanyaan relevan dari **Bank Pertanyaan Standar Kabupaten** (dikelola Bidang Kesmas/Promkes di `A-Dinkes`). Mendukung pengisian digital ringan maupun ekspor PDF cetak (Typst), serta otomatis merekap hasil persepsi dan kebutuhan warga sebagai bahan paparan **Musyawarah Masyarakat Desa (MMD)** dan draf usulan RUK/RPK.
3. **Kalkulator Target Sasaran Per Desa (3 Lapis Berbasis KMK 920/2025 & Proyeksi Kemenkes):**
   - Tabel koefisien dan konstanta dasar disimpan secara terpusat dan berversi (*versioned*) di `A-Dinkes`:
     - **Lapis 1 (Acuan Utama KMK No. HK.01.07/MENKES/920/2025):** Mendistribusikan sasaran resmi Kabupaten (443.277 jiwa, 60 kategori sasaran) ke **231 desa definitif aktif** secara proporsional berdasarkan rasio jumlah penduduk desa.
     - **Lapis 2 (Rumus Proyeksi Mikro Berbasis Jumlah Penduduk Desa $P$ & CBR Kabupaten):**
       - $\text{Sasaran Bayi (0–11 bln)} = \text{CBR} \times P$
       - $\text{Sasaran Ibu Hamil (Bumil)} = 1{,}1 \times \text{CBR} \times P$, dengan $\text{Bumil Risti} = 20\% \times \text{Sasaran Bumil}$
       - $\text{Sasaran Ibu Bersalin/Nifas} = 1{,}05 \times \text{CBR} \times P$
       - $\text{Sasaran Neonatus Risti} = 15\%\text{–}20\% \times \text{Sasaran Bayi}$ (sesuai parameter ketetapan Dinkes)
       - Kelompok umur lainnya (Balita, Anak Prasekolah, Anak Sekolah, PUS, WUS, Usia Produktif, & Lansia) menggunakan rasio persentase struktur demografi resmi Kab. Kapuas.
     - **Lapis 3 (Rekonsiliasi Data Riil Desa):** Membandingkan *Target Proyeksi Resmi* dengan *Data Riil Pendataan Desa* (`e-Posyandu`/PIS-PK) disertai penanda peringatan apabila selisih melebihi batas kewajaran $\pm 15\%$ untuk diverifikasi Dinkes.
4. **Modul P2 (Penggerakan & Pelaksanaan) & P3 (Pengawasan & Pengendalian):**
   - **Asisten Lokmin (P2):** Menghasilkan ringkasan eksekutif otomatis menjelang **Lokmin Bulanan** dan **Lokmin Tribulanan Lintas Sektor**, mencatat notulensi & matriks **Rencana Tindak Lanjut (RTL/PDCA)** beserta pemantauan status ketuntasan bulan sebelumnya, serta menghubungkan jadwal kegiatan luar gedung RPK Bulanan ke kalender operasional `e-Pustu`/`e-Posyandu`.
   - **Pengawasan & Umpan Balik Pembinaan (P3):** Panel **Audit Internal Puskesmas**, pencatatan rekomendasi pembinaan **TPCB Dinas Kesehatan**, serta jembatan data capaian otomatis menuju **`e-PKP`**. Seluruh paket bukti P1–P2–P3 (SMD, MMD, Lokmin, RTL) dapat dicetak PDF ber-QR untuk kesiapan Akreditasi Puskesmas.

---

## 10. Addendum Penandaan Indikator Interoperabilitas, *Pre-Flight Check*, & Notifikasi Gagal Bridging

> Bagian ini ditambahkan tanpa mengubah atau mengurangi ketentuan pada bagian sebelumnya.

1. **Penandaan Visual Halus Kolom Interoperabilitas (*Subtle Micro-Badge*):**
   - Kolom klinis yang menjadi syarat pemetaan pengiriman ke SATUSEHAT atau BPJS P-Care (antara lain Keluhan SNOMED, TTV/Lab LOINC, Diagnosis ICD-10, Obat KFA, Batch/Lot Vaksin, serta Status Pulang BPJS) diberi **lencana mikro halus** (`SS` untuk SATUSEHAT dan `JKN` untuk BPJS) di samping label kolom beserta *tooltip* informasi.
   - Penandaan ini **dilarang memakai blok warna mencolok atau ikon bahaya merah** agar tidak menimbulkan kelelahan visual dan tetap membedakan indikator integrasi dari peringatan bahaya klinis (*Red Flag*/Alergi).
2. **Peringatan Kesiapan Sebelum Selesai (*Local Pre-Flight Check* — Non-Blokir):**
   - Sebelum petugas mengklik tombol finalisasi/kunci pemeriksaan (`Selesai`), sistem menjalankan pengecekan kesiapan data **secara lokal dan instan tanpa memanggil API eksternal** (misalnya memeriksa apakah pasien telah memiliki NIK/IHS terverifikasi, nakes memiliki IHS Practitioner, obat telah terpetakan ke KFA, lab memiliki LOINC, atau nomor batch imunisasi sudah terisi).
   - Apabila ditemukan risiko gagal kirim akibat kekurangan pemetaan/data lokal, sistem menampilkan **peringatan lunak (*Soft Warning*)** yang menjelaskan penyebab risiko dan menyediakan opsi **`[Lengkapi Sekarang]`** atau **`[Tetap Selesaikan Pemeriksaan]`**. Layanan klinis **tidak pernah diblokir** oleh status kesiapan bridging.
3. **Alur Notifikasi Kegagalan Bridging Bertingkat ke Admin:**
   - **Kegagalan Jaringan / Server Pusat (`5xx` / Timeout):** Tidak ditampilkan kepada nakes ruang periksa; antrean *Outbox* otomatis melakukan pengiriman ulang bertahap (*exponential backoff*).
   - **Kegagalan Data / Dead-Letter Queue (`4xx` / Gagal Berulang):** Memicu **Notifikasi Real-Time dan Badge Antrean Gagal** pada:
     1. **Admin Puskesmas** (panel *Monitoring Bridging Unit* di RME): untuk menindaklanjuti kegagalan tingkat fasilitas (seperti pemetaan poli/nakes, verifikasi NIK pasien darurat pasca-penanganan, atau kode lokal yang belum dipetakan) lengkap dengan tombol **`Perbaiki & Kirim Ulang`**.
     2. **Admin `A-Dinkes`**: untuk kegagalan masif lintas Puskesmas, pemetaan master KFA/LOINC tingkat kabupaten, serta pemantauan kesehatan kredensial bridging pusat.

     ---

## 8B. Addendum Konsolidasi Operasional Lapangan & Interoperabilitas (v3.5 Final)

> Bagian ini adalah pelengkap operasional (*append-only*) terhadap Bagian 1–7 tanpa mengubah rancangan awal.

### A. Siklus Manajemen Puskesmas P1, P2, P3 & Sinergi `e-PKP` (Klaster 1 ILP)
1. **Pemisahan Peran Tegas:**
   - **SIKDA-RME (Klaster 1 — Manajemen)** mengelola data operasional harian/bulanan untuk memfasilitasi **P1 (Perencanaan)**, **P2 (Penggerakan & Pelaksanaan)**, dan **P3 (Pengawasan & Pengendalian Berjalan)** sesuai PMK 44/2016 jo. PMK 19/2024.
   - **`e-PKP`** tetap berdiri sebagai aplikasi penilaian kinerja resmi. RME menyuplai otomatis data *numerator/denominator* capaian program dan status pelaksanaan dokumen P1–P2 ke `e-PKP` melalui **Internal REST API** (mencegah kerja ganda nakes).
2. **Modul P1 Terjadwal & Survei Mawas Diri (SMD) Otomatis (*Gap-Driven*):**
   - **Pengingat Siklus P1:** Dashboard Kapus, PJ Klaster 1, dan Admin Puskesmas menampilkan pengingat aktif pada bulan **Juli–Agustus** (dimulai Juni).
   - **Gap Analyzer per Desa:** Sistem membaca kesenjangan capaian berjalan (SPM, PWS KIA, 10 Penyakit, Kesling) untuk memetakan indikator merah per desa.
   - **SMD Otomatis:** Sistem merakit instrumen kuesioner tertarget per desa dari **Bank Pertanyaan Standar Kabupaten** (dikelola Bidang Kesmas Dinkes), mendukung entri digital ringan kader/nakes desa maupun ekspor PDF Typst untuk survei fisik, dan mengagregasi grafik kebutuhan warga untuk bahan paparan **Musyawarah Masyarakat Desa (MMD)** serta draf usulan RUK.
3. **Kalkulator Target Sasaran Desa 3 Lapis:**
   - *Lapis 1 (KMK HK.01.07/MENKES/920/2025):* Distribusi proporsional sasaran resmi kabupaten (443.277 jiwa) ke 231 desa definitif aktif berbasis rasio penduduk desa.
   - *Lapis 2 (Proyeksi Mikro Desa $P$ & CBR):* Rumus baku Kemenkes ($\text{Bayi} = \text{CBR} \times P$; $\text{Bumil} = 1{,}1 \times \text{CBR} \times P$; $\text{Bumil Risti} = 20\% \times \text{Bumil}$; $\text{Bulin} = 1{,}05 \times \text{CBR} \times P$; $\text{Neonatus Risti} = 15\%\text{–}20\% \times \text{Bayi}$; kelompok usia lain berdasarkan persentase struktur demografi resmi).
   - *Lapis 3 (Rekonsiliasi Riil Lapangan):* Menampilkan perbandingan target proyeksi resmi vs data riil pendataan desa (`e-Posyandu`) dengan penanda jika deviasi melebihi $\pm 15\%$.
4. **Modul P2 (Asisten Lokmin) & P3 (Pengawasan Berjalan):**
   - Menghasilkan ringkasan eksekutif bahan tayang Lokmin Bulanan dan Tribulanan Lintas Sektor secara otomatis.
   - Pencatatan notulen, matriks **Rencana Tindak Lanjut (RTL/PDCA)** dengan tagihan status tindak lanjut bulan lalu, menghubungkan RPK Bulanan ke jadwal `e-Pustu`/`e-Posyandu`, serta pencatatan audit internal & pembinaan TPCB Dinkes (semua paket dokumen dapat dicetak PDF ber-QR untuk bukti akreditasi).

### B. Brankas Arsip Terpadu (*Unified Document Vault* — Pengganti Google Drive)
1. **Pemusatan Arsip di Server Dinas:**
   - Menghentikan pengumpulan laporan melalui Google Drive pribadi / WhatsApp demi kepatuhan UU PDP dan PMK 24/2022.
   - Brankas menampung arsip resmi bulanan/tahunan 26 Puskesmas: **Laporan SIP/PWS/SPM Terkunci**, **Rekap Absen Bulanan Pegawai (PDF tervalidasi Kapus)**, **KAK/TOR/RAB BOK**, dan Berita Acara Stok Opname.
   - Khusus dokumen yang dihasilkan `e-BLUD`, sistem menautkan file via Internal API tanpa entri ulang.
2. **Tata Kelola Hak Akses Berwenang (*Document Scope*):**
   - **DILARANG memakai akun bersama (*shared account*) atau meminjamkan akun Admin.**
   - Peran `dinkes_bidang` dibagi ruang lingkup bacanya (*Read-Only*):
     * *Pengelola BOK / Perencana Dinkes:* Hanya mengakses kategori Dokumen BOK/Perencanaan dan data agregat non-identitas (terkunci dari absen dan rekam medis pasien).
     * *Kepegawaian / Sekretariat Dinkes:* Hanya mengakses kategori Rekap Absen Bulanan dan data STR/SIP nakes.
     * *Tim Pemeriksa (Inspektorat/BPK):* Diberikan akun peninjau (*viewer*) sementara dengan masa aktif terbatas (misal 7–14 hari) pada kategori terkait.

### C. Otomasi Berkas Klaim Non-Kapitasi BPJS di Luar Rawat Inap
1. **Layanan Non-Kapitasi yang Didukung Otomatis:**
   - **ANC:** Catatan pemeriksaan kehamilan standar KIA 10T/12T + lembar hasil USG + bukti pelayanan pasien.
   - **PNC & BBL:** Catatan KF1–KF4 & KN1–KN3 + Surat Keterangan Lahir (SKL) + bukti pelayanan.
   - **Pelayanan KB:** Lembar Informed Consent tindakan IUD/Implan + kartu pelayanan KB.
   - **Pra-Rujukan Kebidanan/Neonatal:** Resume tindakan stabilisasi pra-rujukan + surat rujukan.
   - **Prolanis & Skrining Sekunder:** Draf laporan pelaksanaan kelompok Prolanis (senam/edukasi) + daftar hadir peserta + slot foto kegiatan; lembar hasil lab penunjang (GDP, HbA1c, kimia darah) dan skrining IVA/Krioterapi + Informed Consent.
   - **Pelayanan Ambulans Rujukan:** Surat rujukan + bukti pelayanan evakuasi ambulans (mencatat rute darat/sungai-air, tarif Perda, dan tanda tangan petugas/sopir serta keluarga).
2. **Mekanisme Bundel Klaim:**
   - Setiap transaksi non-kapitasi otomatis masuk antrean klaim bulan berjalan di kasir/admin. Petugas tinggal mengunduh **Paket Bundel PDF** siap verifikasi, lengkap dengan Kuitansi Kolektif (tanda wajib meterai Rp10.000 jika nilai $> \text{Rp } 5\text{ juta}$) dan SPTJM Kepala Puskesmas untuk disandingkan dengan FPK P-Care.

### D. Standarisasi Tanda Tangan & Verifikasi QR 2-Lapis
1. **Tanda Tangan Nakes & Kapus:**
   - Menggunakan otentikasi sistem berbasis akun + verifikasi **PIN Transaksi 6 digit** (pada aksi klinis selesai/kunci, surat keterangan, dan klaim) yang menghasilkan **QR Code Verifikasi Unik** per dokumen (dilarang gores mouse per pasien).
   - Opsi spesimen tanda tangan diunggah sekali di profil terenkripsi dan hanya dicetak jika pemilik akun mengesahkannya dengan PIN. Siap beralih ke TTE BSrE pada Fase 2.
2. **Tanda Tangan Pasien/Wali:**
   - Wajib diambil per tindakan (*per-encounter*, dilarang menempelkan tanda tangan lama secara otomatis) menggunakan layar sentuh/tablet meja periksa atau pen-pad USB, dengan opsi cetak fisik basah sebagai cadangan.
3. **Cek Keaslian QR di Portal Publik (`pub.html`):**
   - *Lapis 1 (Publik):* Pemindaian bebas hanya menampilkan status keabsahan dokumen, jenis & nomor surat, faskes, penandatangan, dan nama pasien ter-masking (`B*** S***`) — **DILARANG** menampilkan NIK penuh atau diagnosis medis.
   - *Lapis 2 (Terotorisasi BPJS/Instansi):* Memerlukan input 4–6 digit kode verifikasi yang tertera di bawah QR atau tanggal lahir pasien untuk membuka detail isi ringkasan.

### E. Mode Jaga Malam & Puskesmas Ranap Terpencil
1. **Registrasi Cepat IGD/PONED:** Nakes jaga malam (perawat/bidan/dokter) dapat langsung meregistrasikan pasien darurat baru (`Mr. X` / NIK / BPJS) langsung dari modul UGD/PONED tanpa harus membuka menu loket kasir siang.
2. **Penyelesaian Retribusi Malam:**
   - Pasien BPJS atau opname diset status **`MENUNGGU_KASIR_PAGI` (*Open Billing*)**.
   - Pasien umum rawat jalan malam didorong menggunakan scan **QRIS Bank Kalteng**.
   - Jika terpaksa menerima uang tunai malam di unit terpencil, Kapus dapat mengaktifkan **Mode Jaga Malam** sehingga nakes piket memegang peran kasir darurat yang tercatat di `audit_logs` (`NIGHT_SHIFT_COLLECTION`) dan wajib menyetorkan fisik kas ke kasir pagi melalui rekap setoran otomatis.
3. **Sub-Stok Emergensi (*Floor Stock*):** Lemari emergensi UGD/PONED disediakan untuk pemberian obat darurat malam hari tanpa kehadiran apoteker, langsung memotong sub-stok ruangan dan direkonsiliasi apoteker di pagi hari.

### F. Integritas Epidemiologi, Kuota Dokter, & Alur Loket
1. **Filter Kode `Z` dari 10 Penyakit Terbanyak:** Mesin pelaporan resmi LB-1 (Form 11) dan 10 Besar Penyakit (Form 14) **WAJIB mengecualikan seluruh kode kontak sehat/administratif blok `Z00–Z99`** (seperti `Z00.0` CKG, `Z30` KB, `Z34` bumil normal) agar peringkat penyakit menular/PTM riil tidak tergeser oleh kunjungan massal orang sehat. Kode sakit baru dihitung bila pasien CKG ditemukan sakit dan dialihkan ke dokter.
2. **Proteksi Kuota Dokter BPJS:** Pelayanan CKG dan Kunjungan Sehat standar dilayani di meja/poli terpisah oleh Perawat/Bidan/ATLM sebagai `Kunjungan Sehat` P-Care (meningkatkan Angka Kontak KBK tanpa menguras jatah beban dokter ~25 pasien). Sistem menyediakan kuota terpisah antara kunjungan sakit dokter dan kunjungan sehat.
3. **Pendaftaran & Fleksibilitas Poli:** Loket/kiosk memilih poli dan memetakan jadwal dokter, namun nakes di ruang poli dibekali tombol **"Ambil dari Antrean Poli Bersama"** untuk saling mem-backup antrean, dengan `practitioner_id` akhir otomatis tercatat sesuai nakes yang memeriksa riil.

### G. Penyelarasan Standar Data & UI (Evaluasi Screenshot & SATUSEHAT v7.24–v7.25)
1. **GIS Sebaran Penyakit:** Ditempatkan khusus di workspace internal (`dinkes.html` & `rme.html`), **DILARANG tampil di portal publik**. Menggunakan peta vektor **Choropleth SVG QGIS** (pewarnaan wilayah gradasi hijau-merah) tanpa balon popup bertumpuk dan tanpa API Google Maps berbayar.
2. **Form Master Pasien Ringkas (Anti-Bloat):** Form pendaftaran hanya menampilkan **Data Inti (~8–10 kolom terverifikasi Dukcapil/IHS)**, sedangkan data tambahan kependudukan disembunyikan dalam lipatan opsional. Menghapus kewajiban foto wajah pasien (cukup avatar inisial) dan menghapus menu kamar operasi RS.
3. **Penyelarasan SATUSEHAT Terkini:**
   - Modul MCU Kemenkes (`TK000660–TK000665`) mewadahi CKG (KMK 84/2026), Catin, Kirkes ASN, dan Calon Haji, mengacu standar IMT Asia-Pasifik dan hipertensi Kemenkes.
   - Pemanfaatan resource `Provenance` (`signature`) untuk TTE 9 jenis dokumen resmi Puskesmas.
   - Data Kelahiran wajib nama asli bayi (tanpa "By. Ny.") untuk penerbitan `Task` Akta Lahir (`444561001`) dan penomoran `TRX-...`.
   - Modul Imunisasi menyertakan variabel `Status Sekolah` (`Observation`) untuk kegiatan BIAS/UKS serta pemetaan 3 lapis kode (`vaccineCode`: KFA, CVX Group `VGxx`, dan CVX Code).
   - Penyesuaian ambang skor risiko jatuh anak Humpty Dumpty menjadi $\ge 12$, status keluar IGD (DOA, Luka-luka, False Emergency), serta penegasan bahwa modul khusus RS (DICOM/PACS, Bank Darah UPD, ICD-IM iDRG, Account) tidak diterapkan di FKTP Puskesmas.

   ---

## 11. Addendum Struktur Repositori, Terminologi Berversi, KFA/Farmasi, ANC, Imunisasi, & Standar Loading (Tambahan v3.6)

> Bagian ini ditambahkan tanpa mengubah konteks Bagian 1–10.

1. **Struktur Repositori & Portal Pasien:**
   - **`rme-kapuas-app`** adalah satu-satunya repositori kode (*modular monolith*) beserta `PRD.md` dan `AGENTS.md`.
   - **`rme-kapuas-referensi`** (privat) berisi regulasi, juknis, terminologi SATUSEHAT, snapshot master data (KFA/ICD/LOINC) berversi, dan format laporan contoh. Dilarang memuat data pasien, data pegawai, atau kredensial. Aplikasi tidak bergantung pada repositori ini saat berjalan.
   - `e-PKP`, `e-BLUD`, `SIMUTU`, dan `SatuData` tetap berada di repositori masing-masing dan terhubung via Internal API/SSO.
   - Portal lansia (`web-kesehatan-lansia`) dilebur menjadi modul `patient_portal` di `rme-kapuas-app` sehingga Puskesmas tidak mengisi data dua kali. Situs lama dijalankan *read-only* selama transisi, lalu repositorinya diarsipkan (bukan dihapus). Data lama dimigrasikan melalui *staging*, pembersihan, dan pemeriksaan duplikat berbasis NIK.
   - Repositori sementara berada di akun pribadi dan dipindahkan ke organisasi Dinas Kesehatan melalui fitur *Transfer repository* GitHub.

2. **Terminologi Berversi:**
   - Seluruh pemetaan kode (SNOMED, ICD-10, LOINC, KFA, CVX, kode lokal `clinical-term`) disimpan di tabel berversi yang dikelola di `A-Dinkes`, bukan ditulis tetap di kode.
   - Pemutakhiran dilakukan lewat impor tabel resmi dengan pratinjau *dry-run*. Pengiriman mencatat versi terminologi yang dipakai, sehingga kegagalan `4xx` dapat dipetakan ulang dan dikirim ulang.
   - Pemetaan yang sudah diketahui: ANC v1.0 ke v1.1 (IMT sebelum hamil, kepala terhadap PAP, presentasi, jumlah dan letak janin ke SNOMED) dan Resume Rawat Jalan v1.2 ke v2.0 (prognosis, kondisi pulang, tingkat kesadaran, RTL, edukasi).
   - Ambang IMT dibaca per modul dari tabel berversi: modul ANC mengikuti acuan SATUSEHAT (18,5 / 24,9 / 25 / 30) dan modul MCU mengikuti acuan Asia-Pasifik.

3. **Hierarki KFA & Aturan Resep/Dispense:**
   - Hierarki: BZA (91xxxxxx) → POV (92xxxxxx) → POA (93xxxxxx) → POAK (produk dalam kemasan; format kode dikonfirmasi dari dokumentasi resmi).
   - `Medication.code` hanya memakai POV atau POA. Kode BZA tidak valid sebagai kode obat tunggal. Kode POA pada dispense sebaiknya turunan dari POV pada resep.
   - Untuk racikan, setiap bahan ditulis sebagai `Medication.ingredient` dengan kekuatan dan penyebut yang tepat. Narkotika tidak dibulatkan. Non-narkotika dibulatkan ke atas pada kolom *numerator* dispense, sedangkan pemotongan stok memakai nilai asli (mis. 7,5 tab).
   - Untuk obat dengan sisa (sirup/suntik), dokter wajib memberi catatan "dihabiskan atau tidak".
   - Seluruh konversi dan pembulatan dihitung deterministik oleh Go. Apoteker tidak perlu memahami aturan pemetaan.

4. **ANC & Bumil Risti:**
   - Daftar ICD-10 komplikasi kehamilan SATUSEHAT (kelompok O, dengan keterangan trimester) menjadi dasar penandaan **Bumil Risti** otomatis dan *Clinical Alert*.
   - IMT sebelum hamil menggunakan `Observation.interpretation` (SNOMED).

5. **Imunisasi (Relasi 1-ke-N):** Satu KFA vaksin dapat memetakan ke lebih dari satu CVX Group (`VGxx`) dan satu atau lebih CVX Code (mis. DTP-HB-Hib memetakan ke HepB, HIB, dan DTAP). Skema dan pengiriman wajib mendukung beberapa kode per vaksin. Pemetaan diimpor dari tabel resmi Kemenkes, bukan ditulis tangan.

6. **Standar Tampilan Memuat (*Loading*) untuk Sinyal Lemah:**
   - Spinner/donut dilarang untuk memuat daftar, tabel, kartu, atau *drawer*; gunakan **skeleton** berdimensi tetap (CLS = 0).
   - Skeleton baru tampil setelah jeda 150–200 ms agar tidak berkedip pada respons cepat.
   - Setelah batas waktu (default 8 detik, dapat diatur `A-Dinkes`), skeleton berubah menjadi pesan "Koneksi lambat, masih mencoba…" dengan tombol `Coba Lagi`.
   - Aksi simpan memakai status teks: "Menyimpan…" lalu "Tersimpan", atau "Tersimpan di perangkat, menunggu sinyal" pada `e-Pustu`/`e-Posyandu`. Skeleton tidak dipakai untuk aksi simpan.
   - Kerangka halaman di-*cache* PWA. Indikator koneksi permanen berlaku di semua ruang kerja. Animasi mengikuti `prefers-reduced-motion`.

7. **DICOM/MWL:** Alur DICOM untuk Puskesmas tidak diterapkan pada Fase 1 dan dicatat sebagai pertimbangan Fase 2.

8. **Acuan Kolaborasi:** Koleksi Postman SATUSEHAT dipakai sebagai acuan baca untuk contoh payload dan urutan alur. Kredensial wajib dibersihkan sebelum berkas dibagikan atau disimpan.

---

## 12. Addendum Pemantauan Wilayah Setempat (PWS) Mandiri Sampai Level Posyandu, Tindak Lanjut Tertutup, & Penutupan P1 (Tambahan v3.7)

> Bagian ini ditambahkan tanpa mengubah konteks Bagian 1–11.

1. **PWS Mandiri SIKDA-RME:**
   - ASDK ILP (Aplikasi Satu Data Kesehatan, Kemenkes) belum berjalan di Kab. Kapuas. SIKDA-RME membangun **model PWS sendiri** di atas mesin pelaporan yang sama (`Scope::Desa`, diperluas ke `Scope::Posyandu`) tanpa logika hitung ganda.
   - Cakupan: Klaster 2 (Ibu dan Anak), Klaster 3 (Dewasa dan Lansia), dan Klaster 4 (P2M, Kesling, termasuk SKDR mingguan). Klaster 1 mengonsolidasikan hasilnya pada Lokmin Bulanan dan Triwulanan.
   - Level pantauan: **Puskesmas → Desa/Kelurahan → Posyandu**.
   - Pelaporan ke ASDK dicadangkan setelah ASDK aktif di Kab. Kapuas, dengan pemetaan indikator di tabel berversi.
   - Dokumen acuan ASDK/PWS disimpan di `rme-kapuas-referensi` dan ditandai "belum diverifikasi juknis resmi".

2. **Indikator PWS (Usulan Awal — Perlu Konfirmasi Pemegang Program):**
   - Jangkar utama: **12 Indikator SPM (PMK 6/2024)**, ditambah indikator program dan indikator PKP. Daftar akhir disepakati bersama pemegang program (KIA, Gizi, P2PTM, P2M, Kesling) dan dikelola sebagai tabel berversi di `A-Dinkes`.
   - *Klaster 2:* K1, K4, K6, persalinan di faskes (PF), penanganan komplikasi (PK), nifas (KF), neonatal (KN), imunisasi dasar lengkap (IDL), penimbangan balita (SKDN), SDIDTK, serta skrining anemia/UKS remaja.
   - *Klaster 3:* skrining hipertensi, diabetes melitus, kanker payudara dan leher rahim (CBE/IVA), PPOK/merokok, serta skrining geriatri (SKILAS dan Barthel Index).
   - *Klaster 4:* penemuan dan pengobatan TB, diare/ISPA, angka bebas jentik (ABJ) DBD, malaria, serta indikator Kesling (akses air minum aman, jamban sehat/STBM, pengawasan tempat pengolahan pangan).
   - **Sumber data:** indikator klinis berasal dari transaksi RME, `e-Pustu`, `e-Posyandu`, dan impor Excel kegiatan luar gedung. Indikator Kesling dan ABJ berasal dari modul kegiatan lapangan Klaster 4 (IKL/STBM/PE DBD).
   - **Tahapan:** Klaster 2 pada Fase 1A, Klaster 3 dan 4 pada Fase 1B.

3. **Master Posyandu & Penetapan Wilayah:**
   - Master Posyandu (kode, nama, desa, wilayah binaan RT/RW atau dusun, status aktif, daftar kader) masuk pre-load data.
   - Setiap sasaran dikaitkan ke desa **domisili** (kode Kemendagri) dan ke Posyandu melalui wilayah binaan. Sasaran yang belum terpetakan ditampilkan sebagai "Belum terpetakan" dan tidak dibuang dari hitungan desa.
   - Sasaran Posyandu dialokasikan dari sasaran resmi desa berdasarkan data riil pendataan `e-Posyandu`, berversi, dengan penanda bila selisih melebihi ±15% dari proyeksi.

4. **Klasifikasi 4 Kuadran PWS:**
   - Target bulanan = target tahunan / 12 (bawaan linear). Target kumulatif bulan ke-n = n × target bulanan. Indikator musiman (mis. Vitamin A Februari dan Agustus) memakai profil target per indikator di tabel berversi.
   - Status memakai **capaian kumulatif** terhadap target kumulatif. **Tren** memakai **capaian bulan berjalan** dibanding bulan lalu.
   - **Baik** (Hijau): ≥ target dan tren meningkat/tetap. **Kurang** (Kuning): ≥ target tetapi tren menurun. **Cukup** (Biru): < target tetapi tren meningkat. **Jelek/Waspada** (Merah): < target dan tren menurun/stagnan.
   - Bulan pertama tanpa pembanding ditandai "tren belum tersedia". Unit dengan sasaran di bawah batas minimal (diatur `A-Dinkes`) ditandai "data terbatas" dan tidak otomatis berstatus merah.
   - Warna selalu berpasangan dengan ikon dan teks. Nama dan kriteria status berlaku sementara sampai dikonfirmasi dengan juknis resmi.
   - Grafik batang per desa/Posyandu ditampilkan bersama **garis target kumulatif bulanan**.
   - Kuadran **resmi** dihitung dari *snapshot* tutup buku (tgl 5). Pantauan harian memakai `LIVE_DRAFT` dan diberi label jelas.

5. **Action List Tindak Lanjut (BNBA *Drop-Out*):**
   - Dari desa/indikator berstatus Merah/Kuning, sistem menampilkan daftar sasaran yang belum terlayani. Definisi *drop-out* **tidak ditulis tetap**, melainkan mengikuti tabel berversi:
     * ANC: jadwal K4/K6 dihitung dari usia kehamilan (HPHT/trimester), bukan interval tetap.
     * Imunisasi: interval dosis lanjutan mengikuti jadwal imunisasi resmi.
     * PTM: batas hari tidak kontrol/tidak mengambil obat (bawaan 30 hari, dapat diatur).
     * TB: definisi mangkir mengikuti definisi resmi program TB.
   - Alur: Lokmin Bulanan → Pustu → kader per Posyandu → layanan di Pustu/Puskesmas. Status sasaran berubah "terlayani" otomatis saat layanan tercatat, lalu memperbarui kuadran periode berikutnya. Hasil masuk ke matriks RTL/PDCA modul P2.

6. **Batas Pandang Kader & Privasi:**
   - Daftar untuk kader hanya memuat nama, alamat, dan **tindakan generik** ("perlu dikunjungi" atau "ajak ke Pustu"), tanpa diagnosis atau kondisi sensitif.
   - Kasus TB, HIV, dan jiwa ditangani nakes Pustu. Indikator sensitif (TB, HIV, ODGJ berat) hanya tampil pada tingkat Puskesmas dan desa dan tidak terpilah sampai level Posyandu.
   - Daftar pada perangkat offline dibatasi kolomnya, diberi masa kedaluwarsa, dan setiap akses atau unduhan tercatat di `audit_logs`.

7. **PWS dan Siklus P1:** Hasil PWS (semester 1) dibaca oleh *Gap Analyzer* untuk menentukan desa prioritas **SMD otomatis**.

8. **Penutupan Siklus P1 (SMD & MMD):**
   - Hasil SMD disimpan **agregat per desa tanpa identitas** (jumlah responden sebagai angka). Dokumen MMD (masalah prioritas, kesepakatan, daftar hadir) disimpan sebagai PDF ber-QR di **Brankas Arsip Terpadu** sebagai bukti akreditasi, dengan *Document Scope*.
   - `e-PKP` hanya menerima **status** keterlaksanaan (SMD selesai, MMD selesai, RUK tersusun).
   - Koreksi dicatat sebagai revisi bertanggal beralasan (append-only), tanpa menimpa versi sebelumnya.


---

## 13. Addendum Data Puskesmas & Wilayah Kerja, Integrasi `e-PKP`/`e-BLUD`, & Peleburan Web Kesehatan Lansia (Tambahan v3.8)

> Bagian ini ditambahkan tanpa mengubah konteks Bagian 1–12. Jika ada selisih dengan butir lama, butir pada Bagian 13 yang berlaku.

1. **Sumber Data Puskesmas & Wilayah Kerja:**
   - **KMK HK.01.07/MENKES/1206/2026** (Puskesmas teregistrasi Semester I 2026; Kab. Kapuas pada halaman 290–291, nomor 7165–7190) menjadi acuan **kode Puskesmas (10 digit), nama, alamat, kemampuan pelayanan (Rawat Inap/Non Rawat Inap), dan karakteristik wilayah kerja** (Perkotaan, Perdesaan, Terpencil, Sangat Terpencil). Data ini tampil pada profil Puskesmas di portal publik.
   - Menurut KMK tersebut Kab. Kapuas memiliki **14 Puskesmas Rawat Inap dan 12 Non Rawat Inap**. Daftar pada Bagian 2 butir 3 diselaraskan: Danau Rawah berstatus Non Rawat Inap, sedangkan Palingkau dan Palangkau berstatus Rawat Inap. Perubahan status berikutnya mengikuti KMK semester berikutnya dan dikelola di `A-Dinkes`.
   - **Master Wilayah Kerja Puskesmas** (desa/kelurahan → Puskesmas; saat ini 231 desa/kelurahan ke 26 Puskesmas) berasal dari tabel sasaran Pusdatin (KMK 920/2025), berversi dengan tanggal berlaku, dan hanya dapat diubah oleh `A-Dinkes`. Master ini menjadi dasar agregasi per wilayah kerja, pewarnaan peta kecamatan, dan PWS.
   - Koordinat Puskesmas diambil dari database Puskesmas dan diverifikasi terhadap batas wilayah. Telepon dan email baru ditampilkan di portal publik setelah dikonfirmasi sebagai kontak resmi lembaga, bukan nomor pribadi pegawai.

2. **Katalog Indikator `e-PKP` sebagai Sumber Kode Indikator:**
   - Katalog indikator PKP pada `e-PKP` (Klaster 1: 111 indikator dalam 10 sub-klaster dengan skala 0/4/7/10 dan bobot; Klaster 2–5: target persen, definisi operasional, cara hitung, satuan, dan sumber data) menjadi acuan **kode indikator** (mis. `2.1.1` K1 Murni).
   - Indikator PWS (Bagian 12 butir 2) dan Internal API ke `e-PKP` memakai kode ini. SIKDA-RME menyuplai numerator dan denominator per kode indikator, Puskesmas/desa, dan periode. Penilaian dan skor akhir PKP tetap milik `e-PKP`.
   - Katalog dimuat ke tabel berversi di `A-Dinkes` lewat impor dengan pratinjau *dry-run*, bukan ditulis tetap di kode.

3. **Peleburan Web Kesehatan Lansia ke RME:**
   - Formulir dan aturan skor Buku Kesehatan Lanjut Usia Kemenkes 2025 dari web lansia menjadi modul Lansia pada Klaster 3 dan `e-Posyandu`: pemeriksaan Posyandu, SKILAS 6 domain, AKS Barthel, asesmen lanjutan, paket skrining Klaster 3, dan catatan SOAP.
   - Instrumen yang ditambahkan ke PRD: **IADL Lawton, SARC-CalF, RAPUH, dan SPPB**. GDS-4 dan GDS-15 serta SRQ-20 dan SRQ-29 disediakan sebagai kuesioner terpisah pada Mesin Kuesioner Dinamis dan dipilih menurut konteks layanan.
   - Cut-off tiap instrumen dibaca dari tabel berversi. IMT lansia memakai acuan Asia-Pasifik (<18,5; 18,5–22,9; 23–24,9; ≥25) dan dipisahkan dari tabel IMT modul ANC.
   - Target SPM lansia (Pusdatin 2027: 53.490 jiwa) per Puskesmas dan desa masuk ke Kalkulator Sasaran dengan 231 desa/kelurahan.
   - Portal Pasien Mandiri untuk lansia memakai huruf isi minimal 18 px, target sentuh 48 px, kontras tinggi, dukungan suara, serta materi edukasi dan 8 tanda bahaya Buku Lansia.
   - Web lansia lama dijalankan *read-only* selama transisi. Bila ada data produksi, migrasi melalui *staging*, pembersihan, dan deduplikasi NIK. Berkas basis data uji tidak boleh tercatat di Git.

4. **Batas Integrasi `e-BLUD`:**
   - SIKDA-RME hanya menyuplai **jumlah uang masuk** (retribusi, kasir, QRIS, kuitansi) per Puskesmas, hari, dan shift kepada `e-BLUD`, tanpa data pasien. **Pemakaian obat dan persediaan tidak mengalir dari RME ke `e-BLUD`** (menggantikan butir "pemakaian obat (2 arah)" pada Bagian 4.G butir 4).
   - Jasa pelayanan dihitung di `e-BLUD` menurut Perbup Kapuas 6/2022 sebagai pengaturan. Master tarif retribusi bertanggal berlaku bersumber dari Perbup tarif layanan BLUD. Rekening BLUD mulai 2027 di Bank Kalteng.
   - Laporan kasir RME harus dapat ditelusuri per hari untuk rekonsiliasi pendapatan bulanan dengan Dinas.

5. **Penempatan Layanan Terkait:** Tempat `e-PKP` dan `e-BLUD` berjalan (layanan gratis sementara atau server kantor) diputuskan terpisah. Batasan layanan gratis (mis. Vercel Hobby untuk pemakaian non-komersial, proyek Supabase gratis yang dijeda bila tidak aktif) dicatat sebagai risiko, dan Internal API mengasumsikan layanan tersebut terjangkau dari server Diskominfosantik.

---

## 14. Addendum Kredensial Bridging per Puskesmas (Tambahan v3.10)

1. Akun bridging **PCare/Antrol/VCLAIM, SATUSEHAT, dan SISRUTE** dimiliki dan diisi oleh **Admin Puskesmas** masing-masing di halaman Admin Puskesmas (wajib TOTP), karena terkait akun admin Puskesmas di aplikasi tersebut. Rincian keamanan: AGENTS Bagian 14.
2. `A-Dinkes` memantau status kredensial 26 Puskesmas (terisi, uji koneksi, kedaluwarsa) tanpa membaca isinya, dan tetap mengelola kredensial tingkat kabupaten (PKS Dukcapil).
3. Daftar FKRTL tujuan rujukan, nomor rujukan PCare, dan status peserta (Utama/Tanggungan) diambil dari bridging Puskesmas tersebut.
