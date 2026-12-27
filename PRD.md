# Product Requirements Document (PRD) — Edisi Master Konsolidasi (v4.0)
## Sistem Informasi Kesehatan & RME Terpadu Kabupaten Kapuas (SIKDA-RME Kapuas)

**Versi:** 4.0 (Master Konsolidasi Bersih — Selaras Audit Codebase `a53e2cd`, Stack Go 1.26 + `net/http`, Fokus Inti RME, P1–P3 Dipindah ke `e-PKP`, Pemisahan Tegas Fase 1 vs Fase 2)  
**Pemilik Sistem:** Dinas Kesehatan Kabupaten Kapuas  
**Infrastruktur Hosting:** Server Lokal Linux Diskominfosantik Kab. Kapuas  
**Target Transisi Vendor:** 12 Bulan (Paralel dengan masa perpanjangan kontrak vendor lama)  

> **Ringkasan Perubahan v3.10 -> v4.0 (Hanya Membuang yang Disepakati & Menghapus Duplikasi/Kontradiksi):**
> 1. **Dihapus (Dipindah ke `e-PKP`):** Siklus Manajemen Puskesmas **P1–P2–P3** (SMD Otomatis, Bank Soal SMD, MMD, Lokmin Bulanan/Triwulanan, USG/3H1P, RUK/RPK, RTL/PDCA, Audit Internal, Pembinaan TPCB). SIKDA-RME tetap mempertahankan **Kalkulator Sasaran Desa**, **Katalog Indikator `e-PKP`**, dan **Internal REST API agregat** ke `e-PKP`.
> 2. **Diselaraskan dengan Codebase Aktual & Keputusan Audit:** Go 1.26 + stdlib `net/http` (tanpa Echo/Gin); aturan **PostgreSQL-First di produksi** (menggantikan *in-memory write-through* tak terbatas di RAM); 14 Puskesmas Ranap / 12 Non-Ranap (KMK 1206/2026); kredensial PCare/Antrol (terpisah)/SATUSEHAT/SISRUTE milik `admin_puskesmas` (tanpa VClaim di FKTP); `e-BLUD` hanya agregat uang masuk (tanpa pemakaian obat); tanpa brankas foto/daftar hadir lokmin per Puskesmas; kunci `SPM_PSEUDONYM_KEY` terpisah (48 bit); pola LB-1 `F20-29#` berversi.
> 3. **Pemisahan Fase Tanpa Menghilangkan Spesifikasi:** Fitur non-kritis yang ditunda ke Fase 2 (Kiosk, IoT Bluetooth, Portal Pasien, Peta Leaflet, WA, PWS level Posyandu/GPS, e-Kinerja Mandiri, integrasi lanjutan) **tetap dipertahankan spesifikasinya secara utuh** di Bagian 5 agar tidak hilang saat masuk Fase 2. Adapun **Peta SVG QGIS 2 Tingkat** dan **12 Indikator SPM (Dashboard + BNBA Puskesmas & `A-Dinkes` + Bukti Validasi Ter-Masking)** menjadi **bagian aktif Fase 1**.

---

## 1. Tujuan Strategis & Kepatuhan Hukum
1. **Kemandirian & Efisiensi Anggaran:** Menggantikan RME pihak ketiga dan menyatukan ekosistem digital kesehatan Kab. Kapuas tanpa biaya langganan tahunan berulang, dengan ruang lingkup terfokus pada **pelayanan pasien dan pelaporan wajib fasyankes** agar stabil selama minimal 25 tahun.
2. **Kepatuhan Regulasi Nasional:**
   - **UU No. 17 Tahun 2023 tentang Kesehatan** (Pasal 4 ayat (1) huruf i–j, Pasal 177, Pasal 276 huruf a & e, Pasal 296, Pasal 297 — kerahasiaan rekam medis, hak akses pasien atas informasi kesehatannya, serta pelimpahan wewenang nakes).
   - **PMK No. 24 Tahun 2022 tentang Rekam Medis** (RME, otentikasi & otorisasi Pasal 29–30, kerahasiaan audit Pasal 32, 35, 37, Audit Trail *immutable*, Addendum/tanpa *hard delete*, retensi minimal 25 tahun & migrasi penuh data historis vendor lama).
   - **SE Menkes HK.02.01/MENKES/1030/2023** & **Pendaftaran Sistem RME SATUSEHAT** (Survei Keamanan & aktivasi per Puskesmas di portal **DFO `dfo.kemkes.go.id`**).
   - **UU No. 27 Tahun 2022 (UU PDP) jo. PP 33/2026** (Pasal 4 ayat (2) data kesehatan spesifik, Pasal 7 & 32 hak akses subjek data, Pasal 33 penahanan akses berisiko, Pasal 35 pengamanan teknis, pemisahan akses lintas bidang, penyamaran layar publik/kiosk, & *consent* lintas faskes).
   - **PMK No. 19 Tahun 2024** (Puskesmas berbasis **ILP 5 Klaster** + jejaring **Pustu/UPKDK** & **Posyandu**).
   - **PMK No. 31 Tahun 2019** (Sistem Informasi Puskesmas — 20 Formulir Standar Pelaporan dilayani secara otomatis dari basis data klinis 5 Klaster).
   - **PMK No. 21 Tahun 2021** (Pelayanan Kesehatan Masa Sebelum Hamil, Persalinan, Masa Sesudah Melahirkan, Pelayanan Kontrasepsi, dan Pelayanan Kesehatan Seksual).
   - **PMK No. 6 Tahun 2024** (**12 Indikator SPM** Bidang Kesehatan Kab/Kota) & **Permendagri No. 59 Tahun 2021** (Verifikasi/validasi bukti dukung capaian e-SPM oleh tim SPM & Inspektorat Daerah).
   - **PMK No. 3 Tahun 2023 & Perdir BPJS No. 19 Tahun 2023** (Standar Tarif JKN, Klaim Non-Kapitasi FKTP: RITP, Persalinan/PONED + syarat wajib **SHK**, ANC, PNC/BBL, KB, Pra-Rujukan, Prolanis, & Ambulans).
   - **KMK HK.01.07/MENKES/920/2025** (Master Populasi Sasaran & 231 Desa/Kelurahan Definitif Aktif Kab. Kapuas).
   - **KMK HK.01.07/MENKES/1206/2026** (Master 26 Puskesmas Teregistrasi Semester I 2026 Kab. Kapuas).
   - **KMK HK.01.07/MENKES/1801/2024** (Standar Labkesmas Tingkat 1 Puskesmas & Tingkat 2 Labkesda).
   - **UU No. 24 Tahun 2013, PP No. 40 Tahun 2019, & Permendagri No. 102 Tahun 2019 jo. Permendagri No. 17 Tahun 2023** (Pemanfaatan Data Kependudukan via *Web Service* PKS Resmi & mekanisme **Data Balikan** kelahiran/kematian — dilarang menyalin mentah database kependudukan).
   - **PSE Publik** (koordinasi Diskominfosantik Kab. Kapuas).

---

## 2. Arsitektur Ekosistem, Tech Stack Aktual, Repositori, & Master Wilayah

### 2.1 Tech Stack Aktual Berbasis Go (Selaras Codebase `rme-kapuas-app`)
- **Backend:** **Go 1.26+** menggunakan **stdlib `net/http` (`http.ServeMux`)** tanpa framework router eksternal (tanpa Echo/Gin/Chi), mendukung *graceful shutdown* untuk proteksi IGD/PONED 24 jam.
- **Database & Penyimpanan Produksi (PostgreSQL-First):** PostgreSQL + `pgx/v5` + **`sqlc`** (seluruh SQL di `db/queries/*.sql`, dilarang string concatenation SQL) + **`goose/v3`** (`db/migrations/`).
  - **Ketentuan Kritis Produksi:** Pola *in-memory store with write-through* hanya digunakan untuk uji unit / fallback pengembangan lokal tanpa `DATABASE_URL`. Di server produksi, seluruh data transaksional (pasien, kunjungan, resep, audit, sesi, hitungan gagal login/TOTP, & registri verifikasi QR) **wajib langsung membaca/menulis ke PostgreSQL** untuk mencegah *Out-Of-Memory (OOM)* selama 25 tahun dan mencegah hilangnya *state* saat restart. **Dilarang menambah store in-memory baru** pada modul baru maupun perubahan modul lama, dan CI wajib menjalankan uji terhadap **PostgreSQL sungguhan**.
  - **Table Partitioning 25 Tahun:** `encounters`, `audit_logs`, dan `outbox_jobs` berpartisi (PK menyertakan kolom partisi; otomatisasi partisi minimal 3 bulan ke depan). Target DRP produksi: **RPO <= 15 menit** (PostgreSQL Continuous WAL Archiving + Standby Replica) dan **RTO <= 2 jam**.
- **Frontend:** SSR `html/template` Go (*cached* saat startup) + HTMX + JavaScript ringan (state UI lokal saja) + CSS/Tailwind lokal (*self-hosted*, tanpa SPA berat React/Vue/Angular dan tanpa CDN).
- **Dokumen & Cetak:** `Typst CLI` (via Go `os/exec` dengan *worker semaphore* maks 4–8 proses serentak) untuk PDF resmi ber-QR & bundel klaim BPJS; `excelize/v2` untuk ekspor/impor `.xlsx` (wajib sanitasi formula injection terpusat); `boombuler/barcode`; dan `@media print` HTML untuk etiket obat/antrean thermal.
- **Offline Lapangan:** PWA + Service Worker + `IndexedDB` untuk `e-Pustu` & `e-Posyandu`. (Opsi agen PC lokal `modernc.org/sqlite` ditunda ke Fase 2).

### 2.2 Struktur Repositori & Batas Ekosistem (*Single Source of Truth*)
1. **`rme-kapuas-app` (Modular Monolith — 1 Database Terpusat, 6 Workspace):** Memuat seluruh kode RME Puskesmas (termasuk Apotek Unit & Lab Tingkat 1), `e-Pustu/UPKDK`, `e-Posyandu`, `GFK/e-Farmasi Kabupaten`, `e-Labkesmas/Labkesda` (Tingkat 2), dan `A-Dinkes` beserta `PRD.md` dan `AGENTS.md`.
2. **`rme-kapuas-referensi` (Privat):** Berisi regulasi, juknis, terminologi SATUSEHAT, koleksi Postman (tanpa kredensial), snapshot master data (KFA/ICD/LOINC) berversi, dan format laporan contoh. Dilarang memuat data pasien, data pegawai, kredensial, atau berkas DB. Aplikasi tidak bergantung pada repo ini saat berjalan.
3. **Aplikasi Terpisah di Luar SIKDA-RME (Terhubung via Internal REST API Agregat Non-Identitas):**
   - **`e-PKP`:** Memegang **seluruh Siklus Manajemen Puskesmas P1–P2–P3** (SMD, MMD, USG/3H1P, RUK/RPK, Lokmin Bulanan/Triwulanan, RTL/PDCA, Audit Internal, TPCB, & Penilaian Kinerja PKP). SIKDA-RME menyuplai *numerator* & *denominator* per kode indikator `e-PKP` melalui Internal API (*upsert* idempoten, tanpa data identitas) serta menyediakan tautan keluar di menu Klaster 1.
   - **`e-BLUD`:** SIKDA-RME hanya menyuplai **agregat uang masuk** (retribusi, kasir, QRIS, kuitansi) per Puskesmas, hari, dan shift **tanpa data pasien dan tanpa pemakaian obat/persediaan**. Perhitungan Jaspel (Perbup Kapuas 6/2022), perencanaan anggaran, TOR/RAB, & akuntansi dikerjakan di `e-BLUD`. Rekening BLUD mulai 2027 di Bank Kalteng.
   - **`SIMUTU` & `SatuData`:** Menerima agregat mutu/waktu tunggu dan statistik non-identitas terjadwal.
   - **`SIMRS Khanza` (RSUD):** Tetap mandiri di RSUD; terhubung di Fase 2 lewat SATUSEHAT/SISRUTE + REST API Middleware *read-only* (dilarang *direct MySQL*).
   - **`web-kesehatan-lansia`:** Form klinis dan aturan skor Buku Kesehatan Lanjut Usia Kemenkes 2025 dilebur ke RME Klaster 3 & `e-Posyandu`. Situs lama dijalankan *read-only* selama transisi, lalu diarsipkan (data produksi lama dimigrasikan lewat *staging* & deduplikasi NIK).
   - **Penempatan Layanan Terkait:** Batasan layanan gratis sementara (mis. Vercel Hobby non-komersial / Supabase auto-pause) dicatat sebagai risiko; Internal API mengasumsikan layanan terjangkau dari server Diskominfosantik. Repositori yang sementara di akun pribadi dipindahkan ke organisasi Dinkes lewat *Transfer repository* GitHub.

### 2.3 Master Wilayah, Populasi Sasaran, & 26 Puskesmas Resmi (Berversi)
- **Populasi Sasaran (KMK No. HK.01.07/MENKES/920/2025):** **443.277 Jiwa** (227.493 Laki-laki, 215.784 Perempuan) di **17 Kecamatan** (Kapuas Kuala, Tamban Catur, Kapuas Timur, Selat, Bataguh, Basarang, Kapuas Hilir, Pulau Petak, Kapuas Murung, Dadahup, Kapuas Barat, Mantangai, Timpah, Kapuas Tengah, Pasak Talawang, Kapuas Hulu, Mandau Talawang) dan **231 Desa/Kelurahan Definitif Aktif** (214 Desa + 17 Kelurahan; 2 desa non-definitif berpenduduk 0 di Kec. Dadahup — `Sri Mulya/F2` & `Sumber Makmur/F5` — dilewati). Target SPM Lansia (Pusdatin 2027): **53.490 jiwa**.
- **26 Puskesmas Teregistrasi (KMK HK.01.07/MENKES/1206/2026 Semester I 2026, hal. 290–291 no. 7165–7190 — 14 Rawat Inap, 12 Non-Rawat Inap):**
  - *14 Unit Rawat Inap:* Terusan Tengah, Pulau Kupang, Anjir Serapat, Lupak, Tamban Catur, Dadahup, Mandomai, Mantangai, Lamunti, Timpah, Pujon, Sei Hanyo, **Palingkau**, **Palangkau**.
  - *12 Unit Non-Rawat Inap:* Selat, Melati, Basarang, Barimba, Tamban Baru, Pulau Telo, Panamas, Sei Tatas, Talekung Punei, Jangkang, Sei Pinang, **Danau Rawah**.
- **Versioning & Integritas Wilayah:** Master Puskesmas (kode 10 digit KMK, kemampuan pelayanan, karakteristik wilayah kerja: Perkotaan/Perdesaan/Terpencil/Sangat Terpencil, alamat, koordinat terverifikasi) dan pemetaan 231 desa -> 26 Puskesmas (tepat 1 Puskesmas per desa pada tanggal tertentu) disimpan pada tabel berversi (`effective_from`/`effective_to`), dikelola hanya lewat `A-Dinkes` dengan ID internal stabil. Telepon/email baru tampil di portal publik setelah dikonfirmasi sebagai kontak resmi lembaga.

### 2.4 Pre-Load Master Data, Kepatuhan Dukcapil, Terminologi Berversi, & Format Cetak
- **Pre-Load Hari Pertama:** Master 26 Puskesmas, 231 Desa/Kelurahan, Pustu/Poskesdes, Pegawai/Nakes (tarik otomatis IHS Practitioner via NIK & Location ID SATUSEHAT), Sekolah, Target Sasaran Pusdatin, Katalog Indikator `e-PKP`, & Katalog Pemeriksaan Labkesmas KMK 1801/2024.
- **Kepatuhan Data Kependudukan (Dukcapil) & Pasien Tanpa NIK:** Dilarang menyalin/menyimpan salinan penuh database penduduk Dukcapil. Verifikasi *real-time* via **Web Service Dukcapil (PKS)** dan/atau **IHS SATUSEHAT**; proteksi anti-scraping (wajib cari exact NIK/No.RM/BPJS atau Nama+Tgl Lahir+Desa). Mendukung registrasi darurat tanpa NIK (**`Mr. X` / Bayi Baru Lahir / Warga Pedalaman**) memakai nomor RM sementara yang jelas penandanya; penggabungan (**Soft-Merge**) dengan profil definitif wajib melalui **persetujuan 2 pihak (petugas + Admin Puskesmas/PJ)** + `audit_logs`, memindahkan utuh seluruh riwayat kunjungan, lab, resep, dan antrean *outbox* tanpa memutus referensi atau salah gabung.
- **Terminologi Berversi (Dikelola di `A-Dinkes`, Impor *Dry-Run*, Dilarang *Hardcode*):**
  - **ICD-10** (+ Guardrail 144 Diagnosa Tuntas FKTP), **ICD-9-CM**, **SNOMED-CT**, **LOINC**, **KFA**, **CVX / VGxx**, **SDKI/SLKI/SIKI PPNI** *(memperhatikan izin/MoU PPNI)*, serta skenario **Bayi Baru Lahir menggunakan NIK Ibu**.
  - Pemetaan terdokumentasi: ANC v1.0 -> v1.1 (IMT sebelum hamil, kepala terhadap PAP, presentasi, jumlah & letak janin ke SNOMED) dan Resume Rawat Jalan v1.2 -> v2.0 (prognosis, kondisi pulang, tingkat kesadaran, RTL, edukasi).
  - **Ambang IMT Terpisah per Modul (Berversi):** Modul ANC memakai acuan SATUSEHAT (`18,5 / 24,9 / 25 / 30`); modul MCU & Lansia memakai acuan Asia-Pasifik (`<18,5; 18,5–22,9; 23–24,9; >=25`).
- **Aturan Format Cetak & Ekspor:**
  - **PDF (`read-only` + QR Verifikasi via Typst CLI):** Resume Medis, Resep, Surat Keterangan, Hasil Labkesmas, Paket Klaim Non-Kapitasi BPJS, SBBK GFK, Bukti Validasi SPM, Rekap e-Kinerja, & Kwitansi resmi.
  - **Excel (`.xlsx` via `excelize/v2`):** Laporan bulanan (Form 1–20 SIP, LB-1, 10 Penyakit, SPM, W2, PWS KIA 1–4), LPLPO, Stok Opname, BNBA terkontrol, & template impor kegiatan luar gedung.
  - **Thermal (`@media print`):** Nomor antrean loket, tiket kode akses Portal KIA/Lansia (Fase 2), label RM/barcode, & etiket obat apotek.
  - **Word (`.docx`):** Dilarang keras untuk rekam medis pasien.

---

## 3. Enam Ruang Kerja Adaptif, RBAC Dua Lapis, & Kredensial Bridging

Prinsip: **"Satu Layar Satu Fokus, Maksimal 4–5 Menu Utama per Peran, Bridging Otomatis di Belakang Layar, Laporan Terisi Otomatis, Zero Config Nakes"**. Tersedia **Saklar Modul per Puskesmas (*Progressive Feature Toggle*)** agar 12 Puskesmas non-Ranap tidak terbebani menu Ranap/PONED.

1. **Workspace 1 — RME Puskesmas (26 Unit — 5 Klaster ILP):**
   - *Klaster 1 (Manajemen Operasional Unit):* Dashboard KPI unit (**10 Besar Penyakit, Peringatan W2/SKDR, Obat Terbanyak, Capaian SPM, Meteran Real-Time KBK BPJS [Angka Kontak, RRNS, RPPT], Antrean & Waktu Tunggu + Kelengkapan RME 24 Jam, *Action List* wilayah kerja [TB mangkir, Bumil Risti, Gizi buruk, PRB], Alarm SIP/STR nakes 3 bulan sebelum habis & kalibrasi alkes ASPAK, serta stok kritis/ED**), Matriks Kesiapan Laporan Desa & Tutup Buku Bulanan, delegasi Plh dokter, manajemen *Trusted Device*, jadwal shift/poli, pengaturan kredensial bridging Puskesmas (`admin_puskesmas`), serta **tautan keluar menuju `e-PKP`** (untuk P1–P3).
   - *Klaster 2 (Ibu, Anak, & Remaja):* ANC 10T/12T, INC/PNC, Bayi/Balita, SDIDTK/KPSP, Imunisasi, UKS/BIAS.
   - *Klaster 3 (Usia Dewasa & Lansia):* PTM, Prolanis, Geriatri/P3G — melebur penuh form & mesin skor deterministik **Buku Kesehatan Lanjut Usia Kemenkes 2025** (pemeriksaan Posyandu, SKILAS 6 domain, AKS Barthel, IADL Lawton, SARC-CalF, RAPUH, Mini-Cog, AD8, GDS-4/GDS-15, MNA-SF, SPPB, paket skrining Klaster 3, & SOAP).
   - *Klaster 4 (P2M & Kesling):* TB, HIV, Malaria, Jiwa/NAPZA, Surveilans W2/SKDR, serta kegiatan luar gedung non-klinis (IKL, STBM, Promkes, PE DBD, pengujian Sanitarian Kit air/udara/pangan/vektor tanpa data pasien).
   - *Klaster 5 (Lintas Klaster):* UGD, Rawat Inap/PONED, Poli Gigi & Odontogram, Farmasi/Apotek Unit (e-Resep *real-time*, telaah resep, etiket thermal 1-klik, FEFO, LPLPO otomatis, **Guardrail POR** membatasi antibiotik ISPA non-pneumonia/diare non-spesifik & injeksi myalgia), Lab Puskesmas (Labkesmas Tingkat 1).
   - *Loket & Kasir:* Pencarian cepat, status BPJS, antrean, retribusi/QRIS Bank Kalteng, kunci kasir surat keterangan. **DILARANG melihat SOAP/diagnosis/hasil lab pasien.**
   - *Dokter, Dokter Gigi, Perawat, & Bidan:* Layar *Single-Page Encounter* dengan **Sticky Patient Header 1 Baris**, **Pita Warna Map Digital** berpasangan ikon & label teks (*Putih/Slate=Dewasa, Kuning=Anak/Remaja, Hijau=KIA/Bumil, Pink=Gigi, Merah=IGD/PONED, Oranye=P2M, Ungu/Teal=Lansia* — hanya di UI internal, dilarang di TV ruang tunggu), daftar antrean maks 6 kolom, & **Collapsible Navigation Rail (`~64px`) + Live Badge** (gaya YouTube di Google TV).
2. **Workspace 2 — `e-Pustu` & `UPKDK` (231 Desa/Kelurahan):** PWA *Offline-First* (`IndexedDB`) dengan indikator koneksi permanen, sinkronisasi outbox idempoten (`client_mutation_id`). Satu desa mengampu seluruh titik layanan fisik (**Pustu, Polindes, Poskesdes** sebagai `service_point_type`) dengan `practitioner_id` tetap tercatat sah, lengkap dengan sub-stok obat desa berbasis mutasi dan riwayat pasien terpadu Puskesmas induk.
3. **Workspace 3 — `e-Posyandu` (Kader Balita, Lansia, & Remaja):** *Ultra-simple Mobile-First* (4 tombol aksi utama), penyimpanan offline `IndexedDB` (kedaluwarsa lokal terkontrol + tombol unduh cadangan lokal `.json/.xlsx`), impor BNBA ASIK/SSI & Template Excel resmi. **DILARANG melihat riwayat obat dokter maupun diagnosis sensitif.**
4. **Workspace 4 — `GFK / e-Farmasi Kabupaten`:** Stok Pusat (Batch/ED/FEFO), LPLPO 26 Puskesmas, SBBK PDF otomatis menambah stok Puskesmas & Pustu/UPKDK, Radar Obat Kritis/ED. **ZERO PATIENT DATA.**
5. **Workspace 5 — `e-Labkesmas` / Labkesda (KMK 1801/2024):**
   - **Jenjang Labkesmas:** Lab Puskesmas = **Tingkat 1** (fungsi 1–5: spesimen klinik dasar, skrining lingkungan/pangan/vektor via Sanitarian Kit, surveilans berbasis lab, data, komunikasi). Labkesda = **Tingkat 2** (fungsi 1–8: pemeriksaan lanjutan seperti elektrolit, bilirubin, NAPZA, uji lingkungan SNI/APHA, plus pelatihan SDM, logistik reagen, & penjaminan mutu/PME).
   - **Katalog Berjenjang:** Mengikuti KMK 1801/2024 apa adanya (pemeriksaan yang alatnya belum ada tetap tercantum untuk pemenuhan bertahap). Pemeriksaan Tingkat 2 di RME Puskesmas hanya bisa **dirujuk** ke Labkesda, tidak diisi hasilnya. Alur barcode (*Diterima -> Diperiksa -> Validasi PJ dengan PIN -> Selesai*), LOINC, cetak PDF ber-QR (sudah di `main`), kirim hasil otomatis ke RME pengirim.
   - **Hasil Sensitif:** Anti-HIV, HIV-sifilis, TPHA, VDRL/RPR, HBsAg, anti-HCV, & NAPZA wajib ditahan dari QR publik, Portal Pasien (Pasal 33 UU PDP), dan pemilahan Posyandu.
6. **Workspace 6 — `A-Dinkes`:** Akses dibatasi IP/VPN kantor + wajib TOTP Offline. Dashboard Peringatan Dini/SKDR & GIS Choropleth internal (dilarang di portal publik), 12 Indikator SPM, Radar Kritis/ED GFK+26 Puskesmas, status **Tutup Buku Bulanan 26 Puskesmas**, **Panel Sync Monitoring** status bridging/kredensial 26 Puskesmas, pengelolaan `konfigurasi_berversi`, arsip laporan terkunci di `brankas_dokumen`, & **Panel Kesehatan Sistem**.
   - **Pemisahan Akses Bidang:** Default tampilan Dinkes adalah **agregat murni**; akses BNBA sensitif (HIV/TB/ODGJ/AMP-SR) hanya untuk bidang pemegang SK resmi Kadinkes + TOTP + audit log. Akun tanpa bidang ditolak pada laporan Puskesmas.

### 3.1 Model RBAC Dua Lapis, Multi-Role, & Kredensial Bridging
- **Lapis 1 (Katalog Role Terkunci di Migration):** `loket_kasir`, `dokter`, `dokter_gigi`, `perawat`, `bidan`, `apoteker_unit`, `lab_analyst`, `pj_klaster` (1–4), `koordinator_program`, `kapus`, `admin_puskesmas`, `nakes_pustu`, `kader_posyandu`, `gfk`, `dinkes_bidang`, `superadmin_it`.
- **Lapis 2 (Penugasan di Puskesmas):** Admin Puskesmas menugaskan akun dari katalog (tanpa *self-assignment*, larang *shared account*, *segregation of duties* `apoteker_unit` != `loket_kasir`, mutasi pegawai -> `inactive`).
- **Active Role Session:** Satu akun boleh multi-role, namun session membawa tepat **1 `active_role`** via *Role Switcher*. Izin dihitung dari `active_role` SAJA (bukan union).
- **Kredensial Bridging per Puskesmas:** Akun **BPJS PCare**, **BPJS Antrol FKTP** *(slot terpisah dari PCare)*, **i-Care JKN**, **SATUSEHAT** (Org ID, Client ID/Secret), dan **SISRUTE** dimiliki dan diisi oleh **`admin_puskesmas`** (wajib TOTP, hanya `facility_id` sendiri). *(VClaim adalah modul RS/FKRTL dan tidak dipakai di FKTP).* Daftar FKRTL tujuan rujukan, nomor rujukan PCare, dan status peserta (**Utama/Tanggungan**) diambil dari bridging Puskesmas tersebut. Kredensial tingkat kabupaten (PKS Dukcapil) tetap di `A-Dinkes`. Rahasia dienkripsi `AES-256-GCM`, tidak pernah ditampilkan ulang, dan `A-Dinkes` hanya memantau statusnya (`superadmin_it` boleh menonaktifkan darurat kredensial bocor + TOTP + alasan + audit).

---

## 4. Ruang Lingkup Fitur Inti (Fase 1 — Pengganti Vendor Lama)

### A. Pelayanan Rawat Jalan (4 Mode Layar Otomatis)
1. **Mode `Kunjungan Sakit`:** Anamnesa, TTV, Antropometri/Z-Score WHO & kurva KMS, Askep SDKI/SLKI/SIKI (+ Asuhan Kebidanan), Fisik / **Odontogram Interaktif Poli Gigi** / ANC 10T–12T, Diagnosis ICD-10 (+ Guardrail 144 Diagnosa Tuntas FKTP <= 2% & penandaan otomatis **Bumil Risti** dari daftar komplikasi kehamilan kelompok O SATUSEHAT), Template SOAP & Paket Resep/Racikan, Clinical Alert (Alergi, Bumil Risti 4T/KEK, TB mangkir), e-Resep KFA, Order Lab, & Rujukan. Bridging otomatis ke **SATUSEHAT** & **BPJS PCare (`Kunjungan Sakit`)**.
2. **Mode `Kunjungan Sehat`:** Layar ringkas 1 halaman: Antropometri + TTV dasar, Imunisasi (**wajib Batch/Lot Number & ED Vaksin**, pemetaan **1-ke-N KFA -> multiple CVX Group `VGxx` & CVX Code**, serta `Observation` **Status Sekolah** untuk BIAS/UKS), ANC/KB rutin, Konseling, & **Surat Keterangan Otomatis** (Kirkes Berbadan Sehat, Catin [HB, GolDar, Triple Eliminasi, TT, KEK], Bebas Narkoba SKBN, Sakit, Buta Warna, Kematian, SKL, Istitha'ah dasar — penomoran otomatis, kunci kasir BLUD/QRIS, & QR Verifikasi). Bridging otomatis ke **BPJS PCare (`Kunjungan Sehat` — menaikkan Angka Kontak KBK tanpa menguras kuota beban dokter ~25 pasien; kuota kunjungan sakit dokter dipisah dari kunjungan sehat)** & **SATUSEHAT**.
3. **Mode `Kunjungan CKG / MCU` (*Single Entry* SATUSEHAT):** Modul MCU Kemenkes (`TK000660–TK000665`) mewadahi CKG (KMK 84/2026), Catin, Kirkes ASN, & Calon Haji. Tiket SATUSEHAT / NIK, Checklist 4 Meja siklus hidup, PoCT (gula darah, profil lipid, Hb, indera), **Mesin Kuesioner Dinamis (FHIR `Questionnaire`/`QuestionnaireResponse`) dengan *Auto-Scoring* Deterministik di Go** (PUMA, SRQ-20 & SRQ-29 terpisah, SDQ, PHQ-4/9, GAD-7, EPDS, ASSIST/AUDIT, SKILAS/ICOPE 6 domain, Barthel Index/AKS, IADL Lawton, SARC-CalF, RAPUH, SPPB, GDS-4 & GDS-15 terpisah, AMT/Mini-Cog/AD8, MNA-SF, KPSP/M-CHAT-R, FINDRISC, Risiko Kardiovaskular WHO — ambang batas dibaca dari tabel berversi), 1-klik Alihkan ke Dokter bila abnormal, & Rapor CKG (PDF+QR).
4. **Mode `Kunjungan Lainnya`:** Ambil Obat Rutin PRB/TB, Kontrol Luka, Kunjungan Rumah (*Home Visit*), & Kegiatan Kelompok Prolanis. Bridging ke **BPJS PCare (`Kontak Tidak Langsung / Kegiatan Kelompok`)**.
5. **Alur Klinis Lintas Poli & Penguncian RME:**
   - **Konsul Internal 1 Hari:** Rujukan antar-klaster/poli di hari sama tercatat dalam 1 episode layanan tanpa menggandakan kontak BPJS.
   - **Fleksibilitas Antrean Poli:** Tombol *"Ambil dari Antrean Poli Bersama"* agar nakes bisa saling mem-backup, dengan `practitioner_id` akhir tercatat sesuai pemeriksa riil.
   - **Encounter Sign & Lock:** Siklus `IN_PROGRESS` -> `SIGNED/LOCKED` (target <= 24 jam) via PIN Transaksi 6 digit (Argon2id) + `Provenance.signature` (`urn:iso-astm:E1762-95:2013`). Perubahan pasca kunci wajib lewat Addendum (`medical_record_amendments`).
   - **Otomatisasi Status Kematian:** Menonaktifkan status layanan aktif, membatalkan seluruh jadwal kontrol & antrean keluar, masuk Form 15 SIP & antrean Data Balikan Adminduk.

### B. Layar Master Pasien & Detail Demografi Loket (Lintas Puskesmas)
1. **Form Ringkas Anti-Bloat:** Hanya menampilkan **8–10 kolom inti** terverifikasi Dukcapil/IHS; data kependudukan tambahan dalam lipatan opsional. Tanpa kewajiban foto wajah (cukup avatar inisial).
2. **Layar Master Pasien (`/pasien`):** Pencarian terindeks (`pg_trgm`) berdasarkan Nama, NIK, No. RM, No. BPJS, atau Tgl Lahir (**Auto-Fill Lintas Puskesmas**). Tabel rapi (No, e-RM Utama, RM Lama, Nama + Pita Risiko, NIK, No. Penjamin, JK, TTL, Kelurahan, Alamat, Aksi) + tombol `Verifikasi Profil`, `Fitur Tunda`, & `Buat Baru`.
3. **Detail Pasien (`/pasien/show/{id}`):** Dibuka via **Slide-Over Drawer** kanan (bukan modal bertumpuk) berisi demografi lengkap, 10 pendaftaran terakhir, tab **Resume Medis Lintas Puskesmas** (terbuka atas *consent* pasien saat kunjungan aktif + `audit_logs`), serta ringkasan standar **Buku KIA**, **Buku Lansia 2025**, & **Buku Rapor Kesehatanku**.

### C. Pelayanan UGD, Rawat Inap, PONED 24 Jam (6 Tab), Klaim Non-Kapitasi, & Mode Jaga Malam
*(Bebas formulir RS tipe A/B: tanpa OK/Bedah, Transfusi Darah UPD, ICU, Clinical Pathway NIC/NOC, DICOM/PACS, atau ICD-IM iDRG).*
1. **Tab 1 — Masuk, Triase IGD & Persetujuan:** Triase IGD, status keluar IGD (DOA, Luka-luka, False Emergency), *General/Informed Consent*, **Surat Perintah Rawat Inap (SPR)**, Serah Terima IGD->Ranap, **Persetujuan Rawat Inap Terpadu**, **Penolakan Dirawat / Pulang Paksa**, & *Bed Monitoring*.
2. **Tab 2 — Asesmen Awal Medis & Keperawatan:** Medis Dokter + Keperawatan ringkas (**B1–B6** melebar bila abnormal), Nyeri (PQRST), Risiko Jatuh (**Morse Fall Scale terkoreksi** [`25`/`15`; `0–24`, `25–44`, `>=45`] & **Humpty Dumpty** ambang `>= 12`), Skrining Gizi.
3. **Tab 3 — Observasi, Grafik TTV & Skor EWS:** Grafik TD/Nadi/Suhu/RR/SpO2/O2 & cairan per jam; **EWS Modified** otomatis (alert `>= 3`), **VIP Phlebitis** (skor `0–5` + koreksi *Pireksia*, bersyarat infus), **ISK Kateter** (bersyarat kateter), & **Dekubitus** (1 skala tunggal, bersyarat tirah baring).
4. **Tab 4 — CPPT Lintas Shift & e-MAR:** CPPT lintas profesi/shift + Askep; dukungan `Phone/Verbal Order` + **Remote Sign-Off** & Plh Dokter; tab **e-MAR** terintegrasi resep (Oral/Parenteral, kode `CHK/GIV/REJECT/FASTING/COND/ABSENT` + cetak PDF **Pernyataan Menolak Minum Obat** saat `REJECT`).
5. **Tab 5 — Khusus PONED & Persalinan (bersyarat):** Kala I–IV & Nifas, **Partograf Digital WHO**, Catatan BBL (Apgar, IMD, Vit K1, Salep Mata, Hb0), **Bukti Pengambilan Sampel SHK** (syarat mutlak klaim persalinan PMK 3/2023), Ambulans, & **SKL** (wajib nama asli bayi — tolak draf `By. Ny.` untuk pengiriman `Task` Akta Lahir `444561001` & penomoran `TRX-...`).
6. **Tab 6 — Pulang, Resume, & Otomasi Bundel Klaim Non-Kapitasi BPJS:**
   - Resume Medis Pulang otomatis, Pra-Rujukan, Surat Dirawat/Istirahat/Kontrol/Kematian (PDF+QR).
   - **Bundel Klaim Non-Kapitasi Lengkap (RITP + Non-Ranap):** RITP, Persalinan/PONED, **ANC** (10T/12T + USG + bukti layanan), **PNC & BBL** (KF1–KF4, KN1–KN3, SKL), **KB** (IUD/Implan + Informed Consent), **Pra-Rujukan Kebidanan/Neonatal**, **Prolanis & Skrining Sekunder** (daftar hadir, foto kegiatan, lab GDP/HbA1c/kimia darah, IVA/Krioterapi), dan **Ambulans Rujukan** (rute darat/sungai, tarif Perda, TTD petugas & keluarga) — lengkap dengan Kuitansi Kolektif (tanda wajib meterai Rp10.000 jika `> Rp 5 juta`) & SPTJM Kepala Puskesmas untuk disandingkan dengan **FPK P-Care**.
7. **Mode Jaga Malam Puskesmas Ranap Terpencil & Sub-Stok UGD:**
   - Registrasi cepat IGD/PONED oleh perawat/bidan/dokter jaga malam tanpa membuka loket siang.
   - Retribusi malam: BPJS/opname -> `MENUNGGU_KASIR_PAGI` (*Open Billing*); umum didorong **QRIS Statis Bank Kalteng**; jika terpaksa tunai di unit terpencil, Kapus mengaktifkan Mode Jaga Malam -> tercatat di `audit_logs` (`NIGHT_SHIFT_COLLECTION`) untuk rekonsiliasi kasir pagi.
   - **Sub-Stok Lemari Emergensi (*Floor Stock*):** Obat darurat malam memotong `sub_inventory` UGD/PONED via transaksi terkunci dan direkonsiliasi apoteker pagi hari.

### D. Farmasi, Hierarki KFA, Presisi Dosis, & Tarif Retribusi Temporal
- **Hierarki KFA:** `BZA` (91xxxxxx) -> `POV` (92xxxxxx) -> `POA` (93xxxxxx) -> `POAK`. `Medication.code` hanya boleh **POV atau POA** (kode BZA ditolak). POA pada dispense turunan POV pada resep.
- **Obat Racikan & Pembulatan Deterministik (Anti-Float):** Tiap bahan ditulis sebagai `Medication.ingredient`. Narkotika **tidak dibulatkan**. Non-narkotika dibulatkan ke atas hanya pada kolom *numerator* dispense, sedangkan **pemotongan stok memakai nilai asli** (mis. 7,5 tab). Obat bersisa (sirup/suntik) wajib catatan dokter *"dihabiskan atau tidak"*.
- **Operasional Lengkap & Keselamatan Dosis Anak:** FEFO + row-level lock, peringatan alergi lintas kelas, **Peringatan Dosis Anak Otomatis Berbasis Berat Badan (*Non-Blokir*, `mg/kgBB`)** yang menarik berat badan dari antropometri kunjungan hari itu untuk memberi peringatan halus bila dosis melebihi rentang aman tanpa mengunci dokter, status **Obat Kosong / Tebus Luar**, **Retur Obat Ranap**, & **Tarif Retribusi Temporal** (`effective_from`–`effective_to` + *snapshot* nominal di tiap tagihan).

### E. Interoperabilitas Non-Blokir, Pencarian, & Impor Excel
1. **Transactional Outbox + Pre-Flight Check Non-Blokir:**
   - Lencana mikro halus (`SS`/`JKN`) ber-tooltip di samping kolom pemetaan (dilarang warna bahaya merah).
   - **Local Pre-Flight Check (< 10 ms)** sebelum `SIGNED` menampilkan *Soft Warning* HTMX (`[Lengkapi Sekarang]` / `[Tetap Selesaikan]`) tanpa memblokir dokter.
   - Error `5xx`/timeout di-retry senyap (*exponential backoff*); error `4xx` berulang masuk `DEAD_LETTER` -> notifikasi Admin Puskesmas (+ tombol `Perbaiki & Kirim Ulang`) & Panel Sync Monitoring `A-Dinkes`.
   - **Proteksi Teks Bebas Sensitif:** Kosongkan atau ganti dengan teks generik baku kolom `dischargeDisposition.text` (`Pulang.Kondisi`/`Pulang.Kontrol`) untuk kunjungan yang diagnosisnya ditahan agar tidak bocor ke SATUSEHAT.
2. **Pencarian Terpadu (`Ctrl+K`) & Sub-Pencarian Klinis:** `Ctrl+K` hanya mengindeks menu RBAC, tema, fasilitas/wilayah, & bantuan `?` (dilarang menampilkan pasien). Sub-pencarian `pg_trgm` untuk Pasien, ICD-10/ICD-9-CM (sinonim + Top 20 Puskesmas), SDKI/SLKI/SIKI, & Obat KFA/Lab LOINC.
3. **Impor Massal Excel (`excelize/v2`):** Template resmi `<= 5 MB`, cek *magic bytes* OOXML/ZIP, pratinjau *dry-run* (Hijau/Kuning/Merah), anti-duplikasi `(patient_id, visited_at::date, facility_id, activity_type)`, hapus file temp, & catat `excel_import` di `audit_logs`.

### F. Pelaporan Wajib (20 Form SIP, PWS KIA 1–4, Kalkulator Sasaran, Tutup Buku Auto-Lock Tgl 5, & Internal API)
1. **Harmonisasi 20 Formulir Permenkes 31/2019 (SIP) ke ILP:**
   - *Klaster 1:* Form 1 (Data Dasar Tahunan), Form 16 (LPLPO), Form 20 (Tahunan Program).
   - *Klaster 2:* Form 4 (KIA/Gizi/Buku KIA), Form 5 (Imunisasi Lengkap), Form 19 (Data Kelahiran), UKS & SDIDTK.
   - *Klaster 3:* Form 7 (PTM/Posbindu/IVA-SADANIS), Form 8 (Perkesmas KM-I s.d. KM-IV), Form 9 (Kesjaor & Akupresur), Skrining Lansia Barthel Index.
   - *Klaster 4:* Form 2 (Promkes), Form 3 (Kesling: Air Minum, Jamban, TPM, TTU), Form 6 (P2P Bulanan: TB, Kusta, DBD ABJ, Malaria, HIV, Sifilis, ISPA, Rabies), Form 17 (W2 SKDR Mingguan 21 Penyakit), Form 18 (W1 KLB 24 Jam).
   - *Lintas Klaster:* Form 10 (Kunjungan, Rujukan, Ranap, Lab LOINC, POR Farmasi), **Form 11 (LB-1 Kesakitan Umum: 10 interval umur baku *0–7 hr, 8–28 hr, 1–11 bln, 1–4 th, 5–9 th, 10–14 th, 15–19 th, 20–44 th, 45–59 th, >59 th*, Baru vs Lama, L/P, pola psikotik `F20-29#` berversi)**, Form 12 (Gejala), Form 13 (Gigi & Mulut), Form 14 (10 Besar Penyakit), Form 15 (Data Kematian).
   - **Filter Blok `Z00–Z99`:** Dikecualikan mutlak dari Form 11 (LB-1) & Form 14, namun **tidak** mempengaruhi capaian layanan/PWS (ANC `Z34`, KB, Imunisasi, CKG tetap terhitung).
   - **Zero Reporting & Sel Kecil:** Angka `0` tetap utuh pada ekspor resmi Form 1–20 (kecuali Form 14); layar UI boleh memiliki saklar *"Sembunyikan Baris Nol"*. Laporan resmi internal PMK 31/2019 menampilkan **angka asli** (proteksi lewat RBAC + audit); penyamaran angka kecil (`< 5`) hanya untuk publik/eksternal.
2. **Standarisasi PWS KIA (Formulir 1–4):**
   - *Form 1 (ANC):* K1 Murni vs Akses, K1 & K5 Dokter + USG (TM1/TM3), K4, K6 PMK 21/2021, ANC 8x, Fe1 & Fe3, 4T, ANC 10T/12T, Td (T1–T5, T2+).
   - *Form 2 (Persalinan/Nifas/BBL):* Bulin, PF, PN, PK, KF1–KF4, Vit A Nifas, KN1 & KN Lengkap, Salep Mata/Vit K1/Hb0, & **SHK**.
   - *Form 3 (Bayi & Balita):* Kunjungan Bayi Lengkap, IDL & Baduta, SDIDTK 2x/th, MTBS, Vit A (Feb/Agt), SKDN, Z-Score WHO.
   - *Form 4 (KB):* PUS, CPR, MKJP vs Non-MKJP, **KBPP**, efek samping, *unmet need*.
3. **Kalkulator Target Sasaran Desa 3 Lapis (Berversi di `A-Dinkes` — Tetap di SIKDA-RME untuk PWS/SPM/API `e-PKP`):**
   - *Lapis 1 (KMK 920/2025):* Distribusi proporsional 443.277 jiwa ke 231 desa aktif.
   - *Lapis 2 (Rumus Proyeksi Mikro Berbasis Penduduk Desa `P` & CBR Kabupaten — Dilarang Hardcode):* Bayi = `CBR x P`; Bumil = `1,1 x CBR x P` (Bumil Risti = `20% x Bumil`); Bulin/Nifas = `1,05 x CBR x P`; Neonatus Risti = `15%–20% x Bayi`; kelompok usia lain dari rasio demografi resmi.
   - *Lapis 3 (Rekonsiliasi Riil):* Membandingkan proyeksi resmi vs data riil `e-Posyandu` (tanda peringatan bila selisih `> ±15%`).
4. **Pelaporan Berjenjang & Auto-Lock Tanggal 5:** *Single Polymorphic Aggregation* (*Titik Layanan* -> *Desa* -> *Puskesmas*). `LIVE_DRAFT` -> konfirmasi desa (tgl 1–3) -> pengesahan Kapus `VERIFIED_ON_TIME` (tgl 1–5) -> **Auto-Lock otomatis tanggal 5 pukul 23:59 WIB (`AUTO_LOCKED_SYSTEM`)**. Data *blank spot* pasca tgl 5 masuk RME & **Addendum Pelaporan** tanpa mengubah *snapshot* resmi.
5. **Katalog Indikator & Internal REST API ke `e-PKP` & `e-BLUD`:**
   - `indicator_catalog` mengadopsi kode indikator `e-PKP` (impor *dry-run*, menolak kode ganda). Kontrak API `e-PKP`: `{indicator_code, facility_id, period, numerator, denominator, scope}` (agregat non-identitas, *upsert* idempoten).
   - Kontrak API `e-BLUD`: hanya agregat jumlah uang masuk per Puskesmas, tanggal, shift, jenis penerimaan (tanpa identitas pasien & tanpa obat).

### G. Modul Cetak Terpusat, Tanda Tangan, & Verifikasi QR 2-Lapis
1. **Prinsip Cetak Terpusat:** Tombol cetak melekat di aksi layanan; katalog template baku di `templates/typst/` & `templates/thermal/` (kop/logo dinamis per faskes, bukan template bebas per Puskesmas).
   - *Thermal:* Etiket Obat, Label Pasien/Barcode RM, Tiket Antrean, Tiket Kode Akses Portal KIA/Lansia (Fase 2).
   - *Struk/Kwitansi:* Struk Kasir Retribusi (Thermal) + Kwitansi Resmi Ber-QR (PDF).
   - *A4 Typst ber-QR:* Surat Keterangan (Sakit/Sehat/Kirkes/Berobat/SKBN/Buta Warna/Kematian), Sertifikat Catin, Rujukan BPJS/Manual, Informed Consent/Refusal, Resume Medis, Hasil Lab/Labkesda, SKL, Partograf WHO, Rapor CKG, Bundel Paket Klaim Non-Kapitasi BPJS, SBBK GFK, Bukti Validasi SPM Ter-Masking (Fase 1), & Rekap Bukti e-Kinerja (Fase 2).
2. **Tanda Tangan Nakes & Verifikasi QR 2-Lapis:**
   - Nakes/Kapus menandatangani via akun + **PIN Transaksi 6 digit** (Argon2id) + `Provenance.signature` -> QR Code unik (spesimen TTD opsional hanya tercetak bila disahkan PIN). Registri QR disimpan **permanen di PostgreSQL**.
   - **Cek QR Publik (`/public/verify-qr/{uuid}`):** *Lapis 1 (Publik)* hanya menampilkan validitas, nomor surat, faskes, penandatangan, & `nama` pasien ter-masking (`B*** S***`); *Lapis 2 (Terotorisasi)* butuh 4–6 digit kode verifikasi fisik atau tanggal lahir. Hasil sensitif ditahan total.

### H. Portal Publik & Peta SVG QGIS 2 Tingkat — Dua Wajah, Satu Aset (Fitur Unggulan Fase 1)
1. **Keunggulan Peta SVG QGIS Lokal (*Zero-Tile, Offline-Ready, < 80 KB*):**
   - Menggunakan aset vektor murni lokal hasil `cmd/geoprep` di `static/maps/` (`viewBox="740 310 730 1860"`, tanpa kotak putih A4, disederhanakan poligonnya agar `< 80 KB`, `data-kode-kec` Kemendagri resmi, `pointer-events: none` pada label, adaptif Light/Dark Mode, tanpa biaya API peta eksternal, dan tetap secepat kilat di jaringan 3G pedalaman).
2. **Wajah 1 — Portal Publik (`rme-puskesmas.kapuaskab.go.id`):**
   - Header memuat tombol **`Masuk Petugas ▾`** di pojok kanan atas, **Taskbar Dock ala macOS**, pencarian cepat kecamatan/Puskesmas, serta Cek QR Surat.
   - **Navigasi 2 Tingkat Interaktif via HTMX:** *Tingkat 1* menampilkan peta 17 kecamatan Kab. Kapuas dengan *hover glow* & *tooltip* halus; *Tingkat 2 (Drill-Down)* mengklik kecamatan mengganti kanvas secara mulus menjadi hanya peta kecamatan terpilih + tombol `« Semua Kecamatan` + pin Puskesmas/Pustu (membedakan ikon **14 Rawat Inap / Jaga 24 Jam** vs **12 Non-Rawat Inap** + lencana karakteristik wilayah KMK 1206/2026). Mengklik pin membuka **Slide-Over Drawer** profil faskes, jam pelayanan, daftar klaster, & tautan arah gratis Google Maps (`?q={lat},{lon}`). Tanpa data pasien atau kasus sensitif.
3. **Wajah 2 — Peta Choropleth Hidup di Dashboard `A-Dinkes` (Internal):**
   - Memakai file SVG 17 kecamatan yang **sama persis** (cukup mengubah warna `fill` per `<path>` dari Go/HTMX tanpa library GIS berat) dilengkapi saklar layer: **Rapor 12 Indikator SPM Kabupaten**, **Status Tutup Buku Tgl 5** (Hijau/Kuning/Merah), **Peringatan Dini SKDR/W2**, **Radar Stok Kritis Obat**, & **Capaian PWS KIA** — 1 klik kecamatan langsung memfilter tabel/KPI di sebelahnya.

### I. Rapor 12 Indikator SPM Bidang Kesehatan — Dashboard & *By Name By Address* (BNBA) di Puskesmas & `A-Dinkes` (Fase 1 — PMK 6/2024 & Permendagri 59/2021)
1. **Cakupan Penuh 12 Indikator SPM (Rapor Wajib Kabupaten):**
   - Meliputi: **(1) Ibu Hamil, (2) Ibu Bersalin, (3) Bayi Baru Lahir, (4) Balita, (5) Usia Pendidikan Dasar, (6) Usia Produktif, (7) Usia Lanjut, (8) Penderita Hipertensi, (9) Penderita Diabetes Melitus, (10) ODGJ Berat, (11) Terduga/Penderita TB, dan (12) Orang dengan Risiko Terinfeksi HIV** — ditarik otomatis dari data klinis 5 Klaster & dibandingkan terhadap target sasaran berversi KMK 920/2025.
2. **Tampilan & Penarikan BNBA di Workspace Puskesmas (`facility_id` Sendiri):**
   - Petugas berwenang Puskesmas (`kapus`, `pj_klaster`, `koordinator_program` terkait) dapat memantau capaian 12 indikator unitnya serta membuka/menarik daftar **By Name By Address (BNBA)** per indikator untuk wilayah kerjanya sendiri (status terpenuhi vs belum lengkap standar layanan, tanggal layanan terakhir, & tindak lanjut sasaran). Peran non-klinis (`loket_kasir`, `gfk`, `kader_posyandu`) tetap dilarang mengakses BNBA klinis.
3. **Tampilan Rapor & BNBA Terkendali di Workspace `A-Dinkes` (Lintas 26 Puskesmas):**
   - **Dashboard Rapor Kabupaten:** Menampilkan agregat 12 indikator per Puskesmas/Kecamatan/Kabupaten (terhubung ke **Peta Choropleth SVG QGIS**) secara *real-time* dan berdasar *snapshot* tutup buku.
   - **Akses BNBA Internal `A-Dinkes`:**
     - *9 Indikator Non-Sensitif (Bumil, Bulin, BBL, Balita, Usia Dikdas, Produktif, Lansia, Hipertensi, DM):* Dapat ditarik BNBA-nya oleh `dinkes_bidang` berwenang (+ wajib TOTP, `audit_logs` *fail-closed*, & watermark ekspor) untuk verifikasi capaian kabupaten.
     - *3 Indikator Sensitif (HIV/AIDS, ODGJ Berat, TB):* Akses BNBA penuh internal hanya bagi `dinkes_bidang` pemegang **SK resmi Kadinkes** pada program terkait (+ wajib TOTP, `audit_logs` *fail-closed*, & watermark ekspor).
4. **Ekspor Bukti Validasi SPM ke Pihak Eksternal (Tim SPM Pemda / Inspektorat / BPK / e-SPM):**
   - Filter spesifik 1 dari 12 indikator (hanya kolom bukti tanggal & pemenuhan standar layanan SPM, tanpa membocorkan SOAP/resep lengkap).
   - Untuk **HIV/AIDS, ODGJ Berat, dan TB**, wajib **Auto-Masking**: `nama` (`B*** S***`), `nik` (`620301********04`), alamat maksimal tingkat desa/kecamatan (tanpa jalan/RT/RW/HP), serta `pseudonym_id` deterministik 48-bit (`SPM-<IND>-v1-<12 hex>`) memakai kunci terpisah **`SPM_PSEUDONYM_KEY`** (rotasi per tahun anggaran), persetujuan 2 pihak (*four-eyes*), watermark, & tercatat di `audit_logs` (`EXPORT_SPM_EVIDENCE`).

---

## 5. Fitur Dibekukan & Pengembangan Susulan (Fase 2 — Spesifikasi Utuh)

*(Seluruh spesifikasi di bawah tetap dijaga utuh; tidak menjadi penghambat Go-Live 12 bulan penggantian vendor lama, namun skema DB dasarnya disiapkan sejak Fase 1).*

### 5.1 Fitur Sudah Terbangun Cukup Jauh di Repo (BEKUKAN — Jangan Dibuang, Jangan Ditambah di Fase 1)
1. **Brankas Arsip (`brankas_dokumen`, ~85% di repo):** Dipertahankan khusus untuk arsip `laporan_terkunci` & dokumen resmi Dinkes dengan *Document Scope* ketat (dilarang *shared account*). Tanpa brankas foto/daftar hadir lokmin per Puskesmas (sesuai Keputusan #14). Pembatalan kategori `umum` hanya oleh pengunggah/admin; berkas pra-migrasi `00051` hanya oleh admin; `laporan_terkunci` khusus admin.
2. **TV Ruang Tunggu (`/rme/loket/tv`, ~70% di repo):** Polling 10 detik, tanpa pita warna/nama poli P2M sensitif. Dipertahankan apa adanya sebagai fitur opsional; uji perangkat keras & TTS penuh masuk Fase 2.
3. **Paket Inti `kinerja` (e-Kinerja Mandiri, ~35–40% di repo):** Paket inti dibiarkan di repo; pembukaan rute & UI ditunda ke Fase 2 agar fokus penuh pada Go-Live klinis & Rapor SPM.

### 5.2 Fitur Ditunda Penuh ke Fase 2 (Spesifikasi Lengkap Tetap Terjaga)
1. **Anjungan Kiosk Mandiri (`/kiosk-mandiri`):** Chromium `--kiosk-printing`/PWA; input scan barcode BPJS/QR IKD/NIK dengan penyamaran nama (UU PDP); pasien lama lewat **Filter Kegawatdaruratan (*Red Flag*)** -> **Matriks Triage Deterministik 5 Klaster** (dilarang *generative AI*) + kartu ikon besar + TTS; pasien baru diarahkan ke Loket; validasi PCare & sinkron Antrol FKTP.
2. **Integrasi Alat Kesehatan (IoT):** Web Bluetooth / Web Serial (`SIG GATT 0x1810/0x181D/0x1809/0x1822`) hanya sebagai *auto-fill* (*Human-in-the-Loop*, dilarang auto-commit); pengadaan alat baru mensyaratkan protokol terbuka (catatan: Safari iOS tidak mendukung Web Bluetooth).
3. **Tanda Tangan Pasien Layar Sentuh / Pen-Pad:** Diambil *per-encounter* (dilarang menempelkan TTD lama otomatis), hapus payload sementara pasca PDF final. (Fase 1 memakai cetak PDF + tanda tangan basah).
4. **Portal Pasien Mandiri — Buku KIA & Buku Lansia Digital:** Modul `patient_portal` (layout `patient_portal.html`, subdomain & koneksi DB *read-only* terpisah). Login **3 faktor cocok sekaligus (`NIK + Tanggal Lahir + Kode Akses acak 8–10 karakter alfanumerik`)** di-hash Argon2id, otomatis hangus saat kunjungan baru (TTL maks 6 bln), pesan gagal netral (anti-enumerasi NIK), *idle timeout* 15 menit. Lansia: huruf isi >= 18 px, target sentuh >= 48 px, kontras tinggi, dukungan suara, & 8 tanda bahaya Buku Lansia. Hasil sangat sensitif ditahan (Pasal 33 UU PDP).
5. **Pengayaan Portal Publik (Tab Leaflet OSM *Lazy-Load* + 4 Tab Akuntabilitas Lintas Aplikasi):** Menambahkan tab kedua **OpenStreetMap + Leaflet (*lazy-load*)** di samping Peta SVG QGIS Fase 1 serta **4 Tab Transparansi Publik *cache pre-computed*** (SPM, PKP, Mutu, & Ringkasan Anggaran Makro tanpa gaji/jaspel individu).
6. **PWS 4 Kuadran Mandiri Sampai Level Posyandu & *Action List* Tindak Lanjut Kader:**
   - Karena **ASDK ILP** Kemenkes belum berjalan di Kab. Kapuas, SIKDA-RME membangun model PWS mandiri (dengan pemetaan ASDK dicadangkan di tabel berversi saat aktif) dan menyimpan **tabel ringkasan hasil** turunan yang diisi worker dari mesin `internal/reporting/` (bukan sumber data kedua).
   - Master Posyandu (wilayah binaan RT/RW/dusun; sasaran belum terpetakan masuk kategori *"Belum terpetakan"*).
   - 4 Kuadran (Baik Hijau, Kurang Kuning, Cukup Biru, Jelek/Waspada Merah) dari capaian kumulatif vs target kumulatif + tren bulan berjalan vs bulan lalu (profil musiman berversi; bulan pertama *"tren belum tersedia"*; sasaran di bawah minimal *"data terbatas"*). Kuadran resmi dari *snapshot* tutup buku.
   - *Action List* BNBA *drop-out* berversi (ANC berdasar HPHT/trimester, Imunisasi sesuai jadwal, PTM default 30 hari, TB definisi mangkir). **Batas pandang `kader_posyandu`:** hanya nama, alamat, & tindakan generik (tanpa diagnosis/program sensitif); indikator TB/HIV/ODGJ berat dilarang terpilah sampai level Posyandu; data offline dibatasi kolom & kedaluwarsa + `audit_logs`. Peta GPS rumah kader wajib DPIA hukum terlebih dahulu.
7. **e-Kinerja Mandiri Pegawai:** Ekspor rekap kinerja sendiri (`.xlsx`/`.pdf`) dari `audit_logs` & `encounters`, **dilarang mencantumkan NIK, Nama Lengkap Pasien, Alamat, atau Diagnosis sensitif** (cukup identitas nakes, tanggal/jam, jenis layanan, inisial/register ter-masking, & volume).
8. **Notifikasi WhatsApp Otomatis:** Wajib `wa_opt_in == true` (dikumpulkan sejak Fase 1 di loket), *Quiet Hours* `08.00–17.00 WIB`, dilarang menyebut penyakit sensitif, dan otomatis dibatalkan bila pasien kontrol lebih awal, resep batal, atau berstatus meninggal dunia.
9. **Integrasi Ekosistem Lanjutan & Edge PC:** Bridging **SIMRS Khanza RSUD** (SATUSEHAT + REST API Middleware *read-only*), **SATUSEHAT–SIAK / 3-in-1 Disdukcapil**, **QRIS Dinamis SNAP BI Bank Kalteng** (webhook `LUNAS`), **TTE BSrE**, **SSO Portal Satu Pintu** (`e-PKP`/`e-BLUD`/`SIMUTU`/`SatuData`), **Portal Pelaporan Ringan Fasyankes Swasta**, use case lanjutan Kemenkes (**SITB, SIHA, SIMKESWA, E-SISMAL, SIGIZI/ASIK, SSL-SMILE, DICOM/MWL**), & *Mini Edge Server* lokal PC (`modernc.org/sqlite`).

---

## 6. Keamanan Berlapis, Standar UI, Ketahanan Sinyal, Migrasi, & Optimalisasi 25 Tahun

1. **Keamanan Berlapis (*Defense in Depth*):**
   - Server Linux Diskominfosantik; Go tanpa `panic()` + `recover()` di router & worker; Cookie `HttpOnly/Secure/SameSite=Strict`; HSTS produksi; middleware pemeriksaan `Origin`/`Sec-Fetch-Site` pada semua POST browser; Anti-IDOR.
   - Argon2id; *Idle Timeout* 30 menit (popup menit ke-28); *Absolute Session Lifetime* configurable (default 12 jam, batas atas 24 jam untuk shift IGD/PONED); pencabutan sesi saat bidang berubah; *Trusted Device*; Captcha SVG lokal (3x gagal) + Lockout 5x gagal (15–30 menit, persisten di PostgreSQL) + Honeypot + Rate Limiter; **TOTP Offline** wajib (produksi *fail-closed*) untuk `A-Dinkes`/Kapus/Admin/GFK; Passkey/WebAuthn; kode pasang TOTP sekali pakai dari Tim IT; reset sandi tatap muka via Admin Puskesmas; pengingat ganti password **3–6 bulan**; VPN/IP Whitelist `A-Dinkes`; Backup 3-2-1 + uji *restore* bulanan; VA/Pentest CSIRT/BSSN.
   - Staging terjangkau internet dilarang menampilkan sandi demo/PIN dan **dilarang berisi data pasien nyata** (wajib `/robots.txt` `Disallow: /`, `X-Robots-Tag: noindex, nofollow`, & pita *"LINGKUNGAN UJI COBA — DATA DUMMY"*).
   - **Watermark & Batas Frekuensi Ekspor Data Individu:** Setiap ekspor Excel/PDF yang memuat data per orang (termasuk bukti SPM & BNBA berwenang) otomatis membubuhkan catatan/watermark *"Diekspor oleh [Nama/Peran] pada [Tanggal & Jam WIB] — Rahasia Medis"* serta menerapkan *rate limit* ekspor per jam guna mencegah dan melacak kebocoran data massal.
2. **Standar Desain Visual (*Impeccable Polish* — Non-AI-Slop), Tema, & Loading Sinyal Lemah (Rujukan Prototipe `SIKDA-RME-Preview.html`):**
   - **Tonal Elevation, Anti-AI-Slop, & Tema:** Estetika konsol klinis modern yang tenang, tajam, dan ringan (bebas hiasan generik AI seperti gradien pelangi, kartu KPI berlebihan, *drop shadow* tebal, atau ikon berulang dalam kotak warna-warni). Canvas `#F8FAFC`, Surface `#FFFFFF`, Sub-Surface `#F1F5F9`, satu aksen primer Kapuas Medical Teal (`#0F766E`/`#0D9488`), border tipis `1px solid rgba(15,23,42,0.08)`, Mode **Light** (default), **Campuran**, & **Dark** (`#0B1120` & `#111827`, dilarang `#000000`). Font lokal `Plus Jakarta Sans` + `Roboto` + `Roboto Mono` (`tabular-nums`). Karakter lokal kesehatan & Kab. Kapuas hadir elegan pada momen fokus (portal publik, layar login *split-screen*, kop cetak, & aksen warna sungai), tanpa mengganggu ketenangan ruang periksa. Cetak selalu hitam di atas putih.
   - **Tata Letak, Komponen Terpusat, & Interaksi Instan:** Seluruh halaman SSR/HTMX menggunakan pustaka komponen partial terpusat (`templates/components/`) & token CSS bersama agar 163+ halaman seragam dan cepat (partial swap HTMX tanpa reload penuh). Bebas *horizontal scrollbar* di 1366px, maks 3 badge per baris tabel, Slide-Over Drawer kanan tanpa modal bertumpuk, *empty state* tenang + validasi form *inline*, sentuhan taktil ringan & *Collapsible Navigation Rail* (`~64px`), dilarang `scale > 1` pada baris tabel klinis/resep, tombol bantuan kontekstual `?` (+ video YouTube Unlisted 2 mnt), Changelog *"Apa yang Baru?"*, & Mode Latihan (*Sandbox*).
   - **Layar Login *Split-Screen*:** Sisi kiri sapaan unit + ilustrasi SVG ringan bernuansa kesehatan & Kab. Kapuas (menyusut di HP); sisi kanan kartu login + ikon mata + animasi bingkai berpendar CSS (`conic-gradient`) -> hijau centang `0,4–0,6 dtk` saat sukses / merah saat gagal.
   - **Standar Loading:** Skeleton berdimensi tetap (CLS = 0), jeda tampil 150–200 ms, timeout default 8 detik -> *"Koneksi lambat, masih mencoba…"* + tombol `Coba Lagi`. Dilarang spinner untuk memuat konten; aksi simpan memakai status teks (`Menyimpan…` -> `Tersimpan` / `Tersimpan di perangkat, menunggu sinyal`). Hormati `prefers-reduced-motion`.
3. **Ketahanan Jaringan & *Change Management*:** SSR+HTMX hemat kuota, PWA `IndexedDB`, Impor Excel, Mode Input Susulan (*Backdate* terkontrol), Tim Champion 26 Puskesmas, Helpdesk, **Paket Formulir Darurat Offline (*Downtime PDF Pack*)** di cache browser + **Banner Status Layanan**.
4. **Strategi Migrasi Vendor Lama (12 Bulan):** *Database dump* sebelum *cut-off* -> Auto-Fetch IHS Nakes -> Pipeline Staging & Cleansing -> **Tab *Read-Only Legacy Viewer*** (retensi 25 tahun PMK 24/2022).
5. **Optimalisasi & Pemeliharaan Berkala (25 Tahun):** Partisi otomatis 3 bulan ke depan + `REINDEX CONCURRENTLY` dini hari; *Housekeeping Worker* membersihkan data *ephemeral* (sesi expired, Captcha, file temp Excel) & mengarsipkan payload `outbox_jobs` sukses `> 90 hari` (dilarang hapus RM atau `audit_logs`); rekonsiliasi DLQ mingguan, *Soft-Merge* pasien darurat, penonaktifan nakes mutasi, `govulncheck` & *patch* Linux bulanan, uji *restore* bulanan, dipantau lewat **Panel Kesehatan Sistem `A-Dinkes`**.

---

## 7. Tahap Realisasi & Syarat Mutlak *Go-Live Gate*

- **FASE 0 (Bulan 1–3 — Fondasi & Percontohan):** Repo Go 1.26 (`net/http`), CI (`gofmt`/`golangci-lint`/`go test -race`/`govulncheck`), DB berpartisi (`goose` + `sqlc`), pre-load Master KMK 920/2025 & KMK 1206/2026, *Split-Screen Login* + Portal Publik dasar (info 26 Puskesmas & Cek QR), alur klinis *end-to-end* di 1 Puskesmas percontohan (akun sandbox SATUSEHAT).
- **FASE 1 (Bulan 4–12 — *Mandatory Cut-Over* Menggantikan Vendor Lama di 26 Puskesmas):**
  - **FASE 1A (Bulan 4–9 — Inti Klinis, PostgreSQL-First, & Bridging Nyata):** Hapus bersih P1–P3 ke `e-PKP`; migrasi produksi **PostgreSQL-First** (termasuk failed-login/TOTP & registri QR permanen); 6 workspace inti; Rawat Jalan 4 mode + Modul Lansia Buku 2025; IGD/Ranap/PONED 6 Tab + SHK + Bundel Klaim Non-Kapitasi BPJS + Mode Jaga Malam; Farmasi (KFA/FEFO/POR/Racikan/Sub-Stok) & GFK; Lab Tk 1 & Labkesda Tk 2; `e-Pustu`/`e-Posyandu` offline + Impor Excel *Dry-Run*; SIP inti + PWS KIA 1–4 + Auto-Lock Tgl 5; **Klien Nyata BPJS PCare + Antrol FKTP** & **SATUSEHAT Rawat Jalan penuh**; QRIS Statis Bank Kalteng; & **Migrasi Data 25 Tahun (*Legacy Viewer*)**.
  - **FASE 1B (Bulan 10–12 — Pelengkapan Pelaporan, Rapor 12 Indikator SPM + BNBA, Peta SVG Unggulan, Internal API, & Penguatan Uji):** Kelengkapan penuh 20 Form SIP PMK 31/2019; **12 Indikator SPM (Dashboard + BNBA Puskesmas & `A-Dinkes` + Ekspor Bukti Validasi Ter-Masking)**; **Peta SVG QGIS 2 Tingkat** (Portal Publik 17 kecamatan -> drill-down 26 Puskesmas/Pustu + Mode Choropleth internal `A-Dinkes`); **Internal REST API agregat ke `e-PKP` & `e-BLUD`**; penutupan lubang unit test (`pustu`, `posyandu`, `klaimjkn`, `typst`, `sinkron`); *Downtime PDF Pack*; & pelatihan Tim Champion 26 Puskesmas.
  - **Syarat Mutlak *Go-Live Gate* (Sebelum Memutus Kontrak Vendor Lama):**
    1. 100% arsip 25 tahun teramankan di *Legacy Viewer* + backup 3-2-1 & uji *restore* lulus (RPO <= 15 mnt, RTO <= 2 jam).
    2. *Shadow Run* paralel minimal 2 minggu (Puskesmas perkotaan/Ranap + terpencil/Pustu).
    3. Tingkat sukses bridging SATUSEHAT & BPJS PCare **>= 98%**.
    4. *Load Test* 26 Puskesmas serentak pada jalur PostgreSQL (**p95 < 300 ms**), UAT Tim Champion lulus, & lolos VA/Pentest CSIRT/BSSN.
- **FASE 2 (Pasca Go-Live 26 Puskesmas Stabil):** Seluruh fitur pada Bagian 5.2 (Kiosk, IoT Bluetooth, Pen-Pad TTD, Portal Pasien KIA/Lansia, Tab Leaflet OSM *lazy-load* + 4 Tab Transparansi Lintas Aplikasi, PWS 4 Kuadran Posyandu + GPS Kader, e-Kinerja Mandiri, WA Notifikasi *Quiet Hours*, Bridging SIMRS Khanza RSUD, SATUSEHAT–SIAK 3-in-1, QRIS Dinamis SNAP BI, TTE BSrE, SSO Portal Satu Pintu, Portal Fasyankes Swasta, Program Kemenkes Lanjutan, & Mini Edge Server PC).
