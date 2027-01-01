# AGENTS.md — Pedoman Pengembangan SIKDA-RME Kab. Kapuas (v4.0 — Konsolidasi Utuh)

Dokumen ini adalah **satu-satunya aturan teknis mengikat** bagi seluruh developer dan agen AI (Kiro, Claude, Antigravity/Agy, GitHub Copilot) dalam repositori `rme-kapuas-app`.

> **Catatan Konsolidasi v4.0:** Seluruh aturan v3.5–v3.10 telah disatukan tanpa duplikasi dan diselaraskan dengan codebase aktual (`Go 1.26`, stdlib `net/http`, blok migrasi `00063+`). Satu-satunya modul yang dibatalkan dari repo ini adalah **Siklus Manajemen P1–P2–P3 (SMD, MMD, Lokmin, USG/3H1P, RUK/RPK, RTL)** karena dipusatkan di aplikasi `e-PKP`. **Aturan Emas Anti-Regresi:** dilarang mengubah, me-refactor massal, atau mematikan modul/templat yang sudah bekerja baik di luar ruang lingkup tugas yang diminta. Pastikan `CLAUDE.md` dan `.kiro/steering/kerja-zali.md` tidak memuat aturan lama yang bertentangan dengan file ini.

---

## 1. Tech Stack Wajib & Konvensi Codebase Aktual
- **Bahasa & Web Router:** **Go 1.26+** menggunakan **stdlib `net/http` (`http.ServeMux`)**. **DILARANG** menambahkan framework router eksternal (Echo, Gin, Chi) tanpa persetujuan tim. Wajib mendukung *graceful shutdown* untuk proteksi IGD & PONED 24 jam.
- **Database, Query, & Aturan Produksi PostgreSQL-First:**
  - PostgreSQL + `pgx/v5` (bukan `database/sql` generik) + **`sqlc`** (seluruh SQL ditulis di `db/queries/*.sql` -> `internal/db/`) + **`goose/v3`** (`db/migrations/`, di-embed via `embed.FS`).
  - **DILARANG KERAS** string concatenation SQL, `fmt.Sprintf` untuk query, atau query SQL inline di kode Go. Gunakan `pg_trgm` & `tsvector` untuk sub-pencarian cepat.
  - **Konvensi Penomoran Migrasi:** Hormati blok migrasi berjalan (`00050–00059` khusus `A-Dinkes`; migrasi umum terbaru `00063+`). Dilarang mengubah/menghapus migrasi lama yang sudah berjalan—selalu tambah file baru (`00064_...`).
  - **Aturan Produksi PostgreSQL-First (Transisi Aman & Dilarang Tambah Store In-Memory Baru):** Pola *in-memory store with write-through* (`PakaiPenyimpan(...)`) **tetap dipertahankan hanya** untuk uji unit / fallback dev lokal tanpa `DATABASE_URL` agar tes lama tidak patah selama transisi. Di produksi, seluruh data transaksional (pasien, kunjungan, resep, lab, audit, sesi, hitungan gagal login/TOTP, & registri verifikasi QR) dipindahkan **secara bertahap per modul** agar persisten langsung di PostgreSQL (dilarang menahan riwayat 25 tahun di RAM). **Dilarang keras menambah store in-memory baru** pada modul baru maupun perubahan modul lama; seluruh pekerjaan baru wajib langsung membaca/menulis ke PostgreSQL dan teruji terhadap **PostgreSQL sungguhan** di CI. **Pengecualian tercatat (disetujui pemilik, Desember 2026):** pembatas laju beban untuk rute publik anonim (`publicportal.pembatasLaju`: hitungan akses per menit per alamat, berkapasitas tetap dengan bucket limpahan, hilang saat restart tanpa dampak pada kebenaran data) boleh di memori, karena menulis ke PostgreSQL pada tiap permintaan anonim justru membuka jalan banjir ke database. Pengecualian ini tidak berlaku untuk hitungan gagal login/TOTP/PIN maupun data transaksional.
  - **Table Partitioning (25 Tahun):** Wajib pada `encounters`, `audit_logs`, dan `outbox_jobs` (`PRIMARY KEY` menyertakan kolom partisi; tabel anak dilarang memasang FK langsung ke tabel berpartisi; seluruh query wajib menyertakan filter rentang tanggal demi *partition pruning*). `Housekeeping Worker` wajib membuat partisi otomatis minimal **3 bulan ke depan** dan mengirim alert ke Panel Kesehatan Sistem bila partisi bulan depan belum siap.
- **Konvensi Bahasa Kode:** Paket/folder modul baru, templat, dan tabel domain baru mengikuti konvensi **Bahasa Indonesia** yang dominan di repo (`apotek`, `rajal`, `ranap`, `pustu`, `posyandu`, `gfk`, `labkesda`, `laporan`, `dinkes`, `dokumen`). Pertahankan nama tabel fondasi awal berbahasa Inggris apa adanya (`facilities`, `users`, `user_roles`, `roles`, `audit_logs`, `patients`, `encounters`, `outbox_jobs`, `medical_record_amendments`).
- **Frontend & UI:** SSR `html/template` bawaan Go (*auto-escaping XSS*, wajib di-*parse* & di-*cache* satu kali saat startup, dilarang baca disk per request HTMX) + `htmx` + JS ringan / `alpinejs` (hanya *state* UI lokal) + CSS/Tailwind lokal (*self-hosted*). **Dilarang SPA berat (React/Vue/Angular).**
- **Offline & Kiosk:**
  - `e-Pustu` & `e-Posyandu` (PWA browser) murni menggunakan Service Worker + `IndexedDB`. Web Bluetooth hanya didukung Chrome Android/Desktop (bukan Safari iOS), sehingga input manual cepat & Impor Excel wajib selalu optimal.
  - Anjungan Kiosk (Fase 2, `/kiosk-mandiri`) menggunakan Chromium `--kiosk-printing`/PWA. Opsi `modernc.org/sqlite` (`cmd/edge-agent/`) ditunda ke Fase 2.
- **Dokumen, Spreadsheet, & Cetak:**
  - **Typst CLI** via `os/exec` (template baku di `templates/typst/`, 1 jenis dokumen = 1 template, kop/logo via context; font lokal di `assets/fonts/`: `Plus Jakarta Sans` untuk laporan/lab & `Liberation Sans / Carlito` untuk surat dinas) **WAJIB** menggunakan *worker semaphore* pembatas konkurensi (maks. 4–8 proses serentak). Setiap PDF resmi wajib ber-QR (registri QR tersimpan permanen di PostgreSQL).
  - **`excelize/v2`** untuk ekspor & impor `.xlsx`. **Seluruh ekspor Excel/CSV wajib melewati satu fungsi penetral formula bersama di paket `internal/platform/`** (menetralkan awalan `=`, `+`, `-`, `@`, `\t`, `\r`, `\n`, dan spasi di depan untuk mencegah *Formula Injection*) — dilarang menduplikasi fungsi `aman()` di masing-masing modul.
  - `boombuler/barcode` & `@media print` HTML untuk etiket obat/label RM/antrean thermal.
- **Keamanan & Auth:** `golang.org/x/crypto/argon2` (Argon2id), `pquerna/otp` (TOTP offline), `go-webauthn/webauthn` (Passkey), Captcha SVG lokal (tanpa Turnstile/reCAPTCHA eksternal), `encoding/json` stdlib.
- **Lisensi & Tata Repositori:** Seluruh library, ikon, & font lokal wajib berlisensi permisif aman bagi instansi pemerintah (MIT, Apache-2.0, BSD, ISC, SIL OFL). Aplikasi dilarang membaca `rme-kapuas-referensi` saat runtime; data master masuk lewat *seed migration* (`goose`) berversi melalui *code review*. **Dilarang keras meng-commit berkas basis data (`*.db`, `*.sqlite*`, `*.sql.gz`, `*.dump`), secret, atau data pasien/pegawai nyata** di Git (pastikan masuk `.gitignore`).

---

## 2. Arsitektur Modular, Batas Integrasi, & Engine Pelaporan
- **Modular Monolith & Batas Repo:** Struktur `cmd/server/`, `internal/config/`, `internal/platform/`, `internal/modules/`, `internal/integrations/`, `internal/reporting/`, `internal/db/`, `db/migrations/`, `db/queries/`, `templates/`, `static/`.
  - **Dilarang membangun Siklus Manajemen P1–P2–P3 (SMD, MMD, Lokmin, USG/3H1P, RUK/RPK, RTL)** di repo ini — seluruhnya berada di `e-PKP`.
  - **Kontrak Internal API `e-PKP`:** `{indicator_code, facility_id, period, numerator, denominator, scope}` — hanya agregat non-identitas, *upsert* idempoten, kode dari `indicator_catalog` (impor *dry-run*, menolak kode ganda). RME tidak menghitung skor akhir PKP.
  - **Kontrak Internal API `e-BLUD`:** Hanya mengembalikan agregat finansial (jumlah uang masuk per Puskesmas, tanggal, shift, jenis penerimaan). **Dilarang menyertakan `patient_id`, nama, NIK, diagnosis, atau pemakaian obat/persediaan.**
- **Interoperability Engine & Outbox:** Pisahkan `internal/integrations/{satusehat,bpjs,dukcapil,whatsapp}/` memakai **Transactional Outbox** di PostgreSQL. Handler klinis TIDAK BOLEH memblokir nakes menunggu API eksternal; tidak ada tombol sinkronisasi manual di alur dokter/perawat harian.
- **Zona Waktu:** Simpan semua timestamp DB sebagai `TIMESTAMPTZ` (UTC); konversi tampilan ke **WIB (`Asia/Jakarta` / UTC+7)** di seluruh UI, log, PDF, & Excel (`time.LoadLocation("Asia/Jakarta")`).
- **Dedicated Base Layouts (Anti-Menu-Bloat):** Pisahkan layout di `templates/layouts/`: `pub.html`, `rme.html`, `mobile_offline.html`, `logistics.html`, `labkesda.html`, `dinkes.html` (plus `patient_portal.html` & `kiosk.html` di Fase 2). Hormati *Progressive Feature Toggle* per Puskesmas.
- **Engine Pelaporan Berjenjang Tunggal (`internal/reporting/`):**
  - Satu mesin agregasi polimorfik (`Scope::Kabupaten`, `Scope::Puskesmas(id)`, `Scope::Desa(id)`, dan `Scope::Posyandu(id)` pada Fase 2). Dilarang membuat logika hitung terpisah di modul lain. Hasil PWS dapat disimpan pada **tabel ringkasan hasil** turunan (diisi worker terjadwal dari logika yang sama, bukan sumber data kedua); bulan pertama mengembalikan `"tren belum tersedia"`, sasaran di bawah minimal ditandai `"data terbatas"`, dan sasaran belum terpetakan ke Posyandu masuk `"Belum terpetakan"`. Indikator non-klinis (**ABJ, air minum, jamban, dan pengawasan pangan**) dibaca dari kegiatan lapangan Klaster 4 & impor Excel (bukan tabel kunjungan pasien).
  - **Auto-Lock Tanggal 5:** `LIVE_DRAFT` -> konfirmasi desa (tgl 1–3) -> pengesahan Kapus `VERIFIED_ON_TIME` (tgl 1–5) -> worker (goroutine + `recover()`) membekukan *snapshot* tepat **tgl 5 pukul 23:59 WIB** (`AUTO_LOCKED_SYSTEM`). Data *blank spot* pasca tgl 5 masuk RME & **Addendum Pelaporan** tanpa mengubah *snapshot* resmi.
  - **Filter Blok `Z00–Z99`:** Klausul `AND icd10_code NOT SIMILAR TO 'Z[0-9]%'` WAJIB pada Formulir 11 (LB-1) & Formulir 14 (10 Penyakit Terbanyak), dan **HANYA** berlaku pada agregasi kesakitan — indikator layanan & PWS dihitung dari jenis layanan/kunjungan sehingga ANC (`Z34`), imunisasi, KB, & CKG tetap terhitung.
  - **LB-1 & Zero Reporting:** Formulir 11 memakai 10 interval umur baku, Baru vs Lama, L/P, dan pola psikotik **`F20-29#`** (diterapkan berversi agar *snapshot* tutup buku lama tidak berubah). Angka `0` wajib tetap tercetak pada ekspor resmi Form 1–20 (kecuali Form 14); *"Sembunyikan Baris Nol"* hanya boleh sebagai *toggle* UI. Penyamaran angka kecil (`< 5`) berlaku untuk publik/eksternal, **bukan** laporan resmi internal PMK 31/2019.
- **Master Wilayah & Data Puskesmas (Berversi):** Simpan Puskesmas (kode 10 digit KMK 1206/2026, kemampuan pelayanan, karakteristik wilayah, koordinat) dan pemetaan 231 desa -> 26 Puskesmas (KMK 920/2025) di tabel berversi (`effective_from`/`effective_to`) dengan ID internal stabil. Perubahan hanya lewat `A-Dinkes` + `audit_logs`.

---

## 3. Aturan Keamanan, Privasi UU PDP, RBAC Dua Lapis, & Kredensial Bridging
1. **Anti-Crash (Zero Panic):** DILARANG memanggil `panic()` di handler, service, atau worker. Bungkus error dengan `fmt.Errorf("...: %w", err)`. Pasang `recover()` di router utama DAN setiap *goroutine* worker.
2. **Isolasi Tenant, Active Role, & Batas Pandang:**
   - Ambil `facility_id` dan `active_role` **hanya dari session server** (dilarang dari cookie/parameter klien).
   - Katalog role terkunci di migration (tidak dapat diedit UI Puskesmas); tanpa *self-assignment*; tanpa *shared account concurrent login*; patuhi *segregation of duties* (`apoteker_unit` != `loket_kasir` pada transaksi sama); mutasi pegawai -> `inactive`.
   - Satu akun boleh multi-role, tetapi izin dihitung dari **`active_role` aktif SAJA** (dilarang union semua role).
   - **Batas Pandang Tegas:** `loket_kasir` dilarang akses SOAP/diagnosis/lab; `gfk` Zero Patient Data; `kader_posyandu` dilarang akses obat dokter/diagnosis sensitif (daftar tindak lanjut hanya nama, alamat, & kode tindakan generik; TB/HIV/ODGJ berat dilarang terpilah sampai Posyandu); `dinkes_bidang` default hanya agregat (BNBA sensitif wajib SK bidang + TOTP + audit; akun tanpa bidang ditolak pada laporan Puskesmas); `superadmin_it` dilarang membaca catatan klinis tanpa otorisasi audit resmi.
   - Sembunyikan tab/menu yang pasti `403` di UI (mis. tab "Jejak" di `web.Base` untuk non-admin & GFK), namun **selalu pertahankan pengecekan 403 di server**.
3. **No Hard Delete, Pasien Tanpa NIK & *Soft-Merge* 2-Persetujuan, Encounter Lock, & Kepatuhan Dukcapil:**
   - Dilarang `DELETE` pada pasien, kunjungan, CPPT, e-MAR, resep, lab, & `audit_logs`. Gunakan `cancelled`/`void`, Addendum (`medical_record_amendments`), & *Soft-Merge*.
   - Registrasi darurat tanpa NIK (`Mr. X` / Bayi Baru Lahir / warga pedalaman) memakai nomor RM sementara; penggabungan (**Soft-Merge**) ke profil definitif wajib **persetujuan 2 pihak (petugas + Admin Puskesmas/PJ)** + `audit_logs`, memindahkan utuh seluruh kunjungan, lab, resep, dan antrean *outbox* tanpa memutus referensi atau salah gabung.
   - Mutasi langsung pada encounter `SIGNED/LOCKED` wajib ditolak (hanya lewat Addendum + `audit_logs`).
   - Dilarang membuat importer salinan penuh database penduduk Dukcapil (hanya proyeksi agregat KMK 920/2025, verifikasi *real-time* PKS Dukcapil/IHS, & Data Balikan resmi).
4. **Immutable Audit Trail (Fail-Closed):**
   - Wajib mencatat `(user_id, facility_id, active_role, action, target, occurred_at)` — `facility_id` dari session server. Aksi wajib: `LOGIN`, `FAILED_LOGIN`, `VIEW_CROSS_FACILITY_RECORD`, `PATIENT_PORTAL_VIEW`, `CREATE`, `UPDATE`, `CANCEL`, `SOFT_MERGE`, `BACKDATE_ENTRY`, `EXPORT_DATA`, `EXPORT_SPM_EVIDENCE`, `IMPORT_EXCEL`, `PRINT_CERT`, `REMOTE_SIGNOFF`, `NIGHT_SHIFT_COLLECTION`, `DOWNLOAD_VAULT_DOC`.
   - Baca data per orang sensitif & ekspor data wajib **fail-closed** bila penulisan `audit_logs` gagal.
5. **Auth, Session, TOTP, CSRF, & Staging:**
   - Cookie `HttpOnly`, `Secure` (produksi), `SameSite=Strict`, header HSTS di produksi.
   - Middleware pemeriksaan **`Origin` / `Sec-Fetch-Site`** wajib aktif untuk semua `POST`/`PUT`/`DELETE` browser/HTMX tanpa pengecualian lintas-origin.
   - *Idle timeout* petugas **30 menit** (popup menit ke-28); Portal Pasien **15 menit**; *absolute session lifetime* default 12 jam dan configurable via env hingga maks 24 jam (shift IGD/PONED). Cabut sesi otomatis saat bidang/peran berubah.
   - Dilarang CAPTCHA/OTP eksternal pada login harian. Wajib Honeypot + Rate Limiter + Captcha SVG lokal (3x gagal) + Lockout 15–30 menit (5x gagal, persisten di PostgreSQL).
   - Terapkan **Trusted Device** untuk PC Puskesmas serta dukung **reset sandi tatap muka oleh Admin Puskesmas** (dengan verifikasi identitas & `audit_logs`) untuk wilayah tanpa sinyal.
   - **TOTP Offline (`pquerna/otp`):** Produksi **wajib fail-closed** menolak start jika `APP_TOTP` bukan wajib untuk `A-Dinkes`/Kapus/Admin/GFK. Penghitung gagal TOTP per akun persisten di DB. Pada `totp_kode_pasang`, batasi hak DB `UPDATE` peran aplikasi hanya pada kolom `dipakai_at` & `gagal_hitung` (teruji di `db/tests-peran/peran_app.sql`).
   - Jika `APP_ENV=staging` & `ALLOW_PUBLIC_INDEXING=false`, wajib layani `/robots.txt` (`Disallow: /`), header `X-Robots-Tag: noindex, nofollow`, dan pita *"LINGKUNGAN UJI COBA — DATA DUMMY"*. Staging terjangkau internet dilarang menampilkan sandi demo/PIN & **dilarang berisi data pasien nyata**.
6. **Kredensial Bridging, Enkripsi, & Kunci Terpisah:**
   - Kredensial **PCare**, **Antrol FKTP** *(terpisah dari PCare)*, **SATUSEHAT**, & **SISRUTE** diisi oleh **`admin_puskesmas`** (wajib TOTP, hanya `facility_id` sendiri; tanpa VClaim di FKTP). Daftar **FKRTL** tujuan rujukan, nomor rujukan PCare, & status peserta (**Utama/Tanggungan**) ditarik melalui bridging Puskesmas tersebut. Kredensial kabupaten (PKS Dukcapil) tetap di `A-Dinkes`.
   - Enkripsi rahasia integrasi & `totp_secret` di DB dengan `AES-256-GCM`. Jangan pernah tampilkan ulang setelah disimpan atau tulis ke log. `A-Dinkes` hanya melihat status koneksi (`superadmin_it` boleh nonaktifkan darurat + TOTP + alasan + audit).
   - Pisahkan kunci: **`SPM_PSEUDONYM_KEY`** (48-bit `SPM-<IND>-v1-<12 hex>` HMAC-SHA256) terpisah dari `SESSION_KEY`.
7. **Brankas Arsip (`brankas_dokumen`), Lampiran Medis, & Impor Excel:**
   - Simpan berkas di luar `static/` dengan nama UUID, validasi *magic bytes* (`<= 5 MB`), bersihkan EXIF/GPS, layani hanya via handler terotorisasi + *Document Scope* (`dinkes_bidang` terkunci per kategori). Pembatalan kategori `umum` hanya pengunggah/admin; berkas pra-migrasi `00051` hanya admin; `laporan_terkunci` khusus admin.
   - Impor `.xlsx` wajib *dry-run* (Hijau/Kuning/Merah), anti-duplikasi `(patient_id, visited_at::date, facility_id, activity_type)`, hapus file temp pasca proses, & catat `audit_logs`.
   - **Watermark & *Rate-Limit* Ekspor Data Individu:** Setiap ekspor Excel/PDF yang memuat data per orang (termasuk BNBA berwenang & bukti SPM) otomatis menyematkan catatan/watermark *"Diekspor oleh [Nama/Peran] pada [Tanggal & Jam WIB] — Rahasia Medis"* serta memberlakukan batas frekuensi ekspor per jam per akun.
   - **Data Offline Terbatas (`e-Pustu`/`e-Posyandu`):** Daftar tindak lanjut offline hanya memuat kolom minimum, memiliki masa kedaluwarsa otomatis di `IndexedDB`, dan setiap unduhan/aksesnya dicatat di `audit_logs`.
8. **Privasi Kiosk, QR 2-Lapis, Portal Pasien, & e-Kinerja:**
   - `Ctrl+K` dilarang mengembalikan data pasien. Kiosk (Fase 2) menyamarkan nama & wajib **Rule-Based Triage Matrix** (tanpa generative AI). Pita warna P2M dilarang tampil di TV ruang tunggu.
   - `/public/verify-qr/{uuid}` menampilkan validitas + nama ter-masking (`B*** S***`); rincian butuh PIN 4 digit atau tgl lahir. Hasil sensitif (Anti-HIV, HIV-sifilis, TPHA, VDRL/RPR, HBsAg, anti-HCV, NAPZA, psikiatri risiko tinggi) ditahan dari QR publik, Portal Pasien (Pasal 33 UU PDP), & Posyandu.
   - Portal Pasien (Fase 2 — pemisahan layout `web-kesehatan-lansia`: portal warga di `patient_portal.html`, dashboard petugas Dinkes di `dinkes.html`) memakai koneksi DB *read-only* hak minimal, login 3-faktor Argon2id, error netral anti-enumerasi, & kode akses hangus tiap kunjungan baru (TTL maks **6 bulan**).
   - Ekspor e-Kinerja Mandiri (Fase 2) memfilter `user_id`/`practitioner_id` dari session & dilarang menyertakan `nik`, `nama_lengkap`, `alamat`, atau `diagnosis_sensitif`.
   - **Modul 12 Indikator SPM & BNBA (Aktif Fase 1 — Puskesmas & `A-Dinkes`):**
     - **Di Puskesmas (`facility_id` sendiri):** `kapus`, `pj_klaster`, & `koordinator_program` berwenang dapat melihat/menarik daftar BNBA 12 indikator SPM unitnya sendiri (status terpenuhi vs belum lengkap; `loket_kasir`/`gfk`/`kader_posyandu` tetap `403`); akses/ekspor BNBA sensitif (HIV/TB/ODGJ) wajib `audit_logs` *fail-closed* + watermark.
     - **Di `A-Dinkes` (Rapor 26 Puskesmas):** Tampilan default adalah agregat 12 indikator (+ layer Choropleth SVG). BNBA 9 indikator non-sensitif dapat ditarik oleh `dinkes_bidang` sesuai bidang (+ TOTP + `audit_logs` + watermark); BNBA penuh 3 indikator sensitif (HIV/ODGJ/TB) khusus `dinkes_bidang` pemegang SK Kadinkes (+ TOTP + `audit_logs` *fail-closed* + watermark).
     - **Ekspor Bukti Validasi Eksternal (Inspektorat / Tim SPM Pemda / e-SPM):** Memfilter 1 indikator (tanpa SOAP lengkap), **Auto-Masking `*`** untuk HIV/ODGJ/TB (`nama` `B*** S***`, `nik` `620301********04`, alamat maks desa/kecamatan tanpa RT/RW/HP), `pseudonym_id` HMAC 48-bit (`SPM_PSEUDONYM_KEY`), persetujuan *four-eyes*, watermark, & `audit_logs` (`EXPORT_SPM_EVIDENCE`).

---

## 4. Aturan Klinis, Farmasi, Labkesmas, Lansia, & Interoperabilitas
1. **Konkurensi & Idempotency:** Pemotongan stok FEFO, sub-stok lemari emergensi UGD (`sub_inventory`), penomoran surat/e-RM, & pemesanan bed Ranap wajib memakai `pgx.Tx` + row-level lock (`SELECT ... FOR UPDATE`) atau optimistic locking. Sync offline wajib memvalidasi `client_mutation_id` (UUID unik).
2. **Presisi Dosis, KFA, & Guardrail POR:**
   - **Dilarang `float`** untuk dosis, racikan, skor klinis, PWS, & rupiah — gunakan integer atau desimal presisi.
   - `Medication.code` hanya boleh KFA tingkat **POV atau POA** (tolak `BZA`). Racikan narkotika tidak dibulatkan; non-narkotika dibulatkan ke atas hanya pada nilai *dispense*, stok dipotong nilai asli.
   - Validasi & batasi peresepan antibiotik pada ISPA non-pneumonia/diare non-spesifik serta injeksi pada myalgia (POR).
   - **Peringatan Dosis Anak Otomatis (`mg/kgBB`, *Non-Blokir*):** Hitung rentang dosis pediatrik secara deterministik di Go (tanpa `float`) dari berat badan antropometri kunjungan hari itu dan tampilkan peringatan halus bila melebihi batas aman tanpa mengunci penyimpanan dokter.
3. **Terminologi Berversi, Lansia, & Labkesmas (KMK 1801/2024):**
   - Dilarang *hardcode* kode SNOMED/ICD-10/LOINC/KFA/CVX, koefisien sasaran KMK 920/2025, ambang IMT (ANC vs MCU/Lansia), aturan kuadran/drop-out PWS, maupun cut-off skor Lansia. Baca dari `konfigurasi_berversi` / tabel berversi (impor *dry-run*). Simpan `terminology_version` pada setiap `outbox_jobs`.
   - **Mesin Skor Lansia:** Paket Go deterministik tersendiri (IMT, tensi, GDS, kolesterol, lingkar perut, SKILAS, Barthel, IADL, SARC-CalF, RAPUH, Mini-Cog, AD8, GDS-4/GDS-15, MNA-SF, SPPB); dilarang menghitung skor di browser.
   - **Labkesmas:** Katalog berjenjang KMK 1801/2024 apa adanya (rincian: `docs/catatan-labkesmas.md`); pemeriksaan Tingkat 2 di Puskesmas hanya bisa dirujuk ke Labkesda. Sampel lingkungan/vektor (Sanitarian Kit) dicatat di Klaster 4 tanpa data pasien (lokasi + petugas). Validasi klinik oleh PJ lab kompeten dengan PIN; lingkungan oleh tenaga kesling/vektor kompeten.
4. **Mode Jaga Malam & Tanda Tangan:**
   - Nakes jaga malam (`perawat`/`bidan`/`dokter`) dapat mengakses `/encounter/emergency-register`. Transaksi tunai malam wajib `cashier_shift='NIGHT'` + `NIGHT_SHIFT_COLLECTION` di `audit_logs` & memotong `sub_inventory` UGD.
   - Penandatanganan nakes diverifikasi PIN 6 digit Argon2id + `Provenance.signature` (`urn:iso-astm:E1762-95:2013`) + SHA-256 pada payload QR Typst.
   - **Tanda Tangan Pasien Layar Sentuh (Fase 2):** Endpoint `/signature/patient/capture` menangkap koordinat sentuh/SVG/PNG per transaksi kunjungan (*per-encounter*, dilarang menempel TTD lama otomatis) dan langsung memusnahkan payload sementara setelah PDF final selesai digenerate.
5. **Interoperabilitas SATUSEHAT (v7.24–v7.25), IoT, & WhatsApp:**
   - Lencana mikro halus `SS`/`JKN` ber-tooltip (dilarang warna merah bahaya).
   - **Local Pre-Flight Check (< 10 ms)** sebelum `SIGNED` mengembalikan *Soft Warning* HTMX (`[Lengkapi Sekarang]` / `[Tetap Selesaikan]`) — dilarang memblokir layanan medis. Error `5xx` retry senyap; error `4xx` (3x) masuk **Dead-Letter Queue** (`DEAD_LETTER`) + notifikasi badge real-time via **`SSE` (*Server-Sent Events*)** ke Admin Puskesmas & `A-Dinkes`.
   - **Proteksi Teks Bebas:** Kosongkan atau ganti dengan teks generik baku field `dischargeDisposition.text` (`Pulang.Kondisi`/`Pulang.Kontrol`) pada kunjungan dengan diagnosis ditahan.
   - Kelahiran ke SATUSEHAT wajib menolak nama draf `By. Ny.` / `Bayi Nyonya`; `Task` Akta Lahir memakai SNOMED `444561001` & mencatat `TRX-...`. Imunisasi mendukung relasi **1-ke-N** (KFA + multiple `VGxx` & CVX + `Observation` Status Sekolah BIAS).
   - IoT (Fase 2 — Web Bluetooth/Serial `SIG GATT 0x1810/0x181D/0x1809/0x1822`) hanya *auto-fill* (*Human-in-the-Loop*). WhatsApp Outbox (Fase 2) cek `wa_opt_in == true`, *Quiet Hours* `08.00–17.00 WIB`, tanpa penyakit sensitif, & batal otomatis bila kontrol awal/resep batal/meninggal.

---

## 5. Standar Visual (*Non-AI-Slop*), Komponen UI Ringan, Tema, Peta, & Loading
- **Pustaka Komponen Terpusat (*Single Source of UI Primitives* — Penerapan Bertahap):**
  - Seluruh elemen berulang (tombol, input, tabel data, *badge* status, *empty state*, *slide-over drawer*, *toast*, & *skeleton*) pada halaman baru atau modul yang sedang disentuh wajib dipanggil dari partial Go bersama di `templates/components/` dan memakai *CSS Design Tokens* terpusat (`static/css/tokens.css`). **Dilarang agen AI mengarang gaya kartu/tabel/tombol baru secara ad-hoc**, dan **dilarang melakukan refactor massal seluruh 163+ templat lama sekaligus tanpa instruksi** agar halaman yang sudah bekerja tidak rusak.
  - Prioritaskan interaksi instan tanpa *full page reload* melalui **HTMX partial swap** (`hx-get`/`hx-post`/`hx-boost`) dan CSS transisi GPU ringan — tanpa menambah bundle JS besar.
- **Rujukan Prototipe, Palet, & Tema (`SIKDA-RME-Preview.html`):** Aksen tunggal Kapuas Medical Teal (`#0F766E`/`#0D9488`), Canvas `#F8FAFC`, Surface `#FFFFFF`, Sub-Surface `#F1F5F9`, border tipis `1px solid rgba(15,23,42,0.08)`, kontras WCAG AA >= 4.5:1. Mode Tema tersimpan di `localStorage`: Light (default), Campuran, Dark (`#0B1120` & `#111827`, dilarang `#000000`). Cetak (`@media print` & Typst) selalu hitam di atas putih.
- **Tipografi Lokal & Geometri:** `Plus Jakarta Sans` (heading), `Roboto` (body), `Roboto Mono` / `tabular-nums` (angka medis/NIK/dosis/stok/rupiah) — seluruhnya di `static/fonts/` (tanpa CDN). Skala geometri 4px/8px: `rounded-xl` (12px) kartu utama, `rounded-lg` (8px) tombol/input/sidebar, `rounded-full` hanya untuk pill status/avatar. Target sentuh >= 40px desktop / >= 48px mobile & kiosk. Pita warna map digital internal (*Putih/Slate=Dewasa, Kuning=Anak, Hijau=KIA/Bumil, Pink=Gigi, Merah=IGD, Oranye=P2M, Ungu/Teal=Lansia*) selalu berpasangan ikon & label teks.
- **Taktil, Portal Publik, Peta QGIS, & *Split-Screen Login*:**
  - Efek taktil GPU (`cubic-bezier(0.34, 1.56, 0.64, 1)`), `navigator.vibrate?.(10)` saat simpan mobile sukses, dan Taskbar Dock CSS `:has()` murni.
  - **Peta SVG QGIS 2 Tingkat — Fitur Unggulan Fase 1 (*Dual-Mode*, Zero External GIS):** Portal publik menampilkan tombol `Masuk Petugas ▾` di pojok kanan atas header dan peta SVG QGIS 17 kecamatan (`static/maps/`, hasil `cmd/geoprep` dengan penyederhanaan poligon `< 80 KB`, `viewBox="740 310 730 1860"`, `data-kode-kec` Kemendagri, `pointer-events: none` pada label teks, adaptif Dark Mode). Klik kecamatan menukar kanvas via HTMX ke peta kecamatan terisolasi + pin pembeda **14 Ranap (24 Jam)** vs **12 Non-Ranap** + *Slide-Over Drawer* profil & link gratis Google Maps (`?q={lat},{lon}`). Aset SVG yang sama dipakai ulang di **`A-Dinkes` sebagai Peta Choropleth hidup** (cukup ubah warna `fill` per `<path>` untuk Rapor 12 SPM/Tutup Buku/SKDR/Stok/PWS). Tab kedua **OpenStreetMap + Leaflet** (Fase 2) wajib di-*lazy-load* tanpa API Key berbayar.
  - Layar login *split-screen* membawa identitas kesehatan & Kab. Kapuas dengan animasi bingkai CSS murni (`@property` + `conic-gradient`) -> hijau centang (`0,4–0,6 dtk`) saat `200 OK` / merah saat gagal. Karakter lokal Kapuas hadir elegan pada momen fokus (portal publik, login, kop cetak), tidak memenuhi layar klinis dokter.
- **Disiplin Anti-AI-Slop & Anti-Pattern UI (Wajib Lolos Review):**
  1. Dilarang tampilan "AI slop": kartu KPI hiasan berlebihan, ikon berulang di dalam kotak berwarna-warni, gradien pelangi/neon, *drop shadow* tebal, teks pengisi generik, atau komponen mentah tanpa penyesuaian padding/border/tipografi.
  2. Dilarang *horizontal scrollbar* di 1366px; maks 3 badge per baris tabel; jaga rasio sinyal-ke-derau tinggi dengan *whitespace* terukur dan border `1px` halus (ala konsol modern).
  3. Dilarang modal bertumpuk — gunakan **Slide-Over Drawer** kanan; sediakan *Collapsible Navigation Rail* (`~64px`) + live badge dan tombol bantuan `?`.
  4. Dilarang tabel kosong mentah atau error teknis HTTP — wajib *empty state* tenang (ikon + 1 kalimat + 1 aksi) & validasi form *inline* tanpa menghapus isian pengguna.
  5. Dilarang `scale > 1` pada baris tabel pasien/resep/dosis; hormati `prefers-reduced-motion`.
- **Standar Loading Sinyal Lemah:** Gunakan **skeleton berdimensi tetap (CLS = 0)** dengan jeda tampil 150–200 ms & timeout default 8 detik menuju *"Koneksi lambat"* + `Coba Lagi`. Dilarang spinner untuk memuat konten; aksi simpan pakai status teks. Tangani `htmx:timeout` & `htmx:sendError`.

---

## 6. Housekeeping 25 Tahun & Gerbang Verifikasi Wajib
- **Housekeeping Worker (berbungkus `recover()`):** Buat partisi otomatis 3 bulan ke depan; bersihkan data *ephemeral* kadaluwarsa (sesi, Captcha, temp Excel); arsipkan payload `outbox_jobs` sukses `> 90 hari` (dilarang hapus RM/`audit_logs`); jalankan `REINDEX CONCURRENTLY` dini hari; dan pasok metrik untuk **Panel Kesehatan Sistem `A-Dinkes`** (`pg_stat_statements`, DLQ, disk Linux, uji restore bulanan).
- **Aturan Kerja Agen AI (Anti-Halusinasi & Anti-Simulasi Terselubung):**
  - **Dilarang menyamarkan simulasi/stub sebagai fitur produksi:** integrasi yang belum terhubung API nyata (mis. Dukcapil, QRIS) wajib berada di belakang *feature flag*, berlabel jelas pada lingkungan non-produksi, dan gagal-aman di produksi.
  - **Wajib Uji Jalur Gagal (*Negative Tests*):** setiap penambahan/perubahan handler wajib menyertakan uji penolakan (`403` lintas peran, lintas `facility_id`, dan akses konkuren), bukan hanya jalur sukses.
  - **Jaga Konsistensi UI:** setiap perubahan templat wajib memakai partial komponen bersama (`templates/components/`) dan token CSS terpusat; dilarang menyalin-tempel kelas/gaya mentah yang merusak keseragaman.
- **Perintah Verifikasi Wajib Sebelum Selesai:**
  1. `gofmt -l .` (kosong)
  2. `golangci-lint run` (`errcheck`, `nilerr`, `wrapcheck`)
  3. `go vet ./...`
  4. `go test -race ./...` (wajib menyertakan uji terhadap **PostgreSQL sungguhan** di CI; prioritas menutup kekosongan tes pada `pustu`, `posyandu`, `klaimjkn`, `typst`, `sinkron`)
  5. `govulncheck ./...` (CI mingguan)
- **Cakupan Pengujian Wajib:**
  - Isolasi multi-tenant, `active_role` (bukan union), & batas pandang Kasir/GFK/Kader/Dinkes/Brankas (termasuk penolakan akun tanpa bidang & penyamaran kunjungan rumah).
  - Audit trail fail-closed & `facility_id` non-cookie; fungsi penetral formula tunggal di `internal/platform` (termasuk LF & spasi awal); watermark & *rate-limit* ekspor individu; middleware `Origin`/`Sec-Fetch-Site`; hak `UPDATE` terbatas pada `totp_kode_pasang`.
  - Konkurensi stok FEFO & sub-stok UGD; idempotency `client_mutation_id`; penolakan edit encounter `SIGNED/LOCKED`; *Soft-Merge* 2-persetujuan pasien tanpa NIK; partisi otomatis pergantian bulan.
  - Racikan narkotika vs non-narkotika; peringatan dosis anak `mg/kgBB` (*non-blokir*, non-`float`); penolakan KFA `BZA`; imunisasi 1-ke-N; penggantian versi terminologi & `terminology_version` di outbox; Pre-Flight Check non-blokir & DLQ; `dischargeDisposition.text` aman untuk diagnosis ditahan.
  - Filter blok `Z` pada Form 11 & 14 tanpa merusak PWS; LB-1 10 interval umur & `F20-29#`; *Zero Reporting*; rumus Bumil Risti 20% & PWS KIA 1–4; Auto-Lock tgl 5 pukul 23:59 WIB + Addendum; **akses BNBA SPM Puskesmas (terisolasi `facility_id`) & `A-Dinkes` (berbasis bidang/SK + TOTP) serta masking & `pseudonym_id` 48-bit ekspor bukti validasi SPM**.
  - *Golden test* batas tiap instrumen Lansia; skor Morse, EWS Modified, VIP Phlebitis, Humpty Dumpty >= 12, Barthel Index; pemetaan 1 desa = 1 Puskesmas; impor katalog `e-PKP` menolak kode ganda; payload `e-BLUD` tanpa identitas/obat; impor Excel *dry-run* & anti-duplikasi.
  - (Untuk modul Fase 2 saat diaktifkan): keamanan 3-faktor & Pasal 33 Portal Pasien, 4 kuadran & *drop-out* PWS Posyandu, kebocoran identitas e-Kinerja, & pembatalan otomatis antrean WA.
