# AGENTS.md — Pedoman Pengembangan SIKDA-RME Kab. Kapuas (v3.5 — Edisi Go Lengkap)

Dokumen ini adalah aturan teknis mengikat bagi seluruh developer dan agen AI (Kiro, Claude, Antigravity/Agy, GitHub Copilot) dalam repositori `rme-kapuas-app`.

> **Catatan Revisi v3.5:** Teknologi backend menggunakan **Go (Golang)**. Seluruh aturan regulasi, keamanan, tata kelola, desain visual (*Impeccable Polish*), alur pelaporan berjenjang + *Auto-Lock* tgl 5, harmonisasi PWS KIA & PMK 31/2019, **Modul Validasi SPM Auto-Masking**, **Portal Pasien Mandiri (Buku KIA & Buku Lansia)**, **Peta SVG QGIS Drill-Down**, **Mode Tema**, dan **Sentuhan Taktil / Dock macOS** telah terkonsolidasi utuh.

## 1. Tech Stack Wajib (Dilarang Mengganti Tanpa Persetujuan Tim)
- **Bahasa & Runtime:** **Go (stable terbaru, min. 1.23)**.
- **Web Framework:** `labstack/echo` (atau `gin-gonic/gin`) — pilih satu dan konsisten. Wajib mendukung *graceful shutdown* untuk proteksi layanan IGD dan PONED 24 jam.
- **Database & Query:** PostgreSQL + `pgx/v5` (bukan `database/sql` generik). **WAJIB `sqlc`**: seluruh SQL ditulis di `db/queries/*.sql`, dan `sqlc` menghasilkan kode Go yang dicek saat kompilasi (*parameterized by design*). **DILARANG KERAS string concatenation SQL** atau `fmt.Sprintf` untuk membangun query. Gunakan ekstensi `pg_trgm` & `tsvector` untuk sub-pencarian cepat. **Table Partitioning** sejak migrasi awal pada `audit_logs`, `encounters`, dan `outbox_jobs` *(catatan wajib PostgreSQL: `PRIMARY KEY` pada tabel berpartisi wajib menyertakan kolom partisinya, misalnya `PRIMARY KEY (id, visited_at)`, tabel anak tidak merujuk Foreign Key langsung ke tabel berpartisi, dan seluruh query wajib menyertakan filter tanggal agar partition pruning bekerja efektif selama 25 tahun)*.
- **Frontend & UI:** SSR dengan `html/template` bawaan Go (*auto-escaping XSS by default*, wajib di-*parse* dan di-*cache* di memori satu kali saat server startup, dilarang membaca ulang file template dari disk per request HTMX; atau opsi `a-h/templ` jika diperlukan) + `htmx` + `alpinejs` (hanya untuk *state* UI lokal) + `tailwindcss` + `daisyui`. Dilarang menambahkan SPA berat (React/Vue/Angular).
- **Kiosk & Offline Pembungkus:**
  - **Anjungan Kiosk (`/kiosk-mandiri`):** Chrome/Chromium Kiosk Mode atau PWA, wajib diluncurkan dengan flag **`--kiosk-printing`** agar struk antrean thermal tercetak otomatis tanpa dialog konfirmasi OS.
  - **Mode Offline (`e-Pustu` & `e-Posyandu`):** Browser HP kader (`e-Posyandu` PWA) **murni menggunakan `IndexedDB`** (karena kode Go tidak berjalan di dalam browser HP). Sedangkan **`modernc.org/sqlite`** (SQLite pure Go) digunakan khusus apabila perangkat PC/laptop (`e-Pustu` / *Mini Edge Server*) menjalankan biner agen Go lokal.* Catat bahwa Web Bluetooth pada PWA browser hanya didukung Chrome Android/Desktop dan tidak berjalan di Safari iOS; kader pengguna iOS/HarmonyOS wajib tetap dilayani optimal oleh input manual cepat dan Impor Excel.
- **Dokumen, Laporan, & Impor Batch:** **Typst CLI** (dieksekusi dari Go via `os/exec`, template `.typ` di `templates/typst/`) — **WAJIB menggunakan *worker pool / semaphore* pembatas konkurensi (maks. 4–8 proses serentak)** agar pencetakan massal dari 26 Puskesmas tidak menghabiskan RAM server; **`excelize`** untuk ekspor Excel dinas & baca/impor `.xlsx`; `@media print` HTML untuk etiket obat/antrean thermal.
- **Keamanan & Auth:** `golang.org/x/crypto/argon2` (Argon2id), `pquerna/otp` (TOTP offline), `go-webauthn/webauthn` (Passkey), Captcha SVG lokal (tanpa Turnstile/reCAPTCHA eksternal), `encoding/json` stdlib.

## 2. Arsitektur, Workspaces, & Tata Kelola Data
- **Modular Monolith:** Struktur `internal/modules/<nama_modul>/` (`routes.go`, `handlers.go`, `service.go`, `models.go`). Paket `internal/` mencegah impor dari luar modul.
- **Interoperability Engine & Outbox:** Pisahkan `internal/integrations/satusehat/`, `internal/integrations/bpjs/`, `internal/integrations/dukcapil/`, & `internal/integrations/whatsapp/` menggunakan **Transactional Outbox / Background Worker** di PostgreSQL. Handler HTTP klinis TIDAK BOLEH memblokir respon nakes menunggu API eksternal; menu sinkronisasi manual tidak boleh muncul di alur kerja dokter/perawat harian.
- **Zona Waktu:** Simpan seluruh timestamp DB sebagai `TIMESTAMPTZ` (UTC) dan konversi tampilan ke **WIB (`Asia/Jakarta` / UTC+7)** di seluruh UI, log, maupun cetakan PDF dan Excel. Di Go, wajib gunakan `time.LoadLocation("Asia/Jakarta")`.
- **Dedicated Template Base Layouts (Anti-Menu-Bloat):** Dilarang memakai satu `base.html` seragam. Pisahkan kerangka di `templates/layouts/`: `pub.html`, `patient_portal.html`, `kiosk.html`, `rme.html`, `mobile_offline.html`, `logistics.html`, `labkesda.html`, `dinkes.html`.
- **Engine Pelaporan Berjenjang Hirarkis (*Single Polymorphic Aggregation*):**
  - Gunakan 1 modul bersama (`internal/reporting/aggregation.go`) yang menerima lingkup data dinamis (`Scope::Kabupaten`, `Scope::Puskesmas(id)`, `Scope::Desa(id)`).
  - Label kolom pertama beradaptasi otomatis: `"Titik Layanan (Pustu/Polindes/Poskesdes)"` di `e-Pustu`, `"Desa/Kelurahan"` di Puskesmas, dan `"Nama Puskesmas"` di `A-Dinkes`.
  - **Alur Berjenjang & Auto-Lock Scheduler:** Data operasional mengalir *real-time* sebagai `LIVE_DRAFT`. Tgl 1–3 desa melakukan konfirmasi di `e-Pustu` (*pre-check* data offline tertunda), Tgl 1–5 Kapus mengesahkan laporan Puskesmas (`VERIFIED_ON_TIME`). Background worker (goroutine ticker + `recover()`) otomatis membekukan *snapshot* laporan bulanan tepat **tanggal 5 pukul 23:59 WIB** bagi faskes yang belum menutup buku dengan status **`AUTO_LOCKED_SYSTEM`**.
  - **Addendum Daerah *Blank Spot* (> Tgl 5):** Data klinis yang baru tersinkronisasi setelah tanggal 5 tetap masuk ke RME pasien, namun laporan bulanannya dialokasikan ke **Addendum Pelaporan** tanpa mengubah angka *snapshot* resmi bulan sebelumnya secara diam-diam.
  - **Zero Reporting Standard:** Baris indikator/penyakit yang memiliki 0 kasus DILARANG dihapus pada ekspor Excel/PDF resmi Permenkes 31/2019 (wajib tercetak angka `0` atau `-`). Pengecualian berlaku untuk **Formulir 14 (10 Penyakit Terbanyak)** yang hanya menampilkan peringkat kasus aktif. Opsi *"Sembunyikan Baris Nol"* HANYA diizinkan sebagai saklar (*toggle*) di layar antarmuka web (UI) petugas.
- **Progressive Feature Toggle:** Hormati tabel konfigurasi modul aktif per Puskesmas (mis. sembunyikan menu Ranap pada Puskesmas non-Ranap).

## 3. Aturan Keamanan, Privasi UU PDP, & Model RBAC Dua Lapis
1. **Anti-Crash & Nil-Safety:** DILARANG KERAS memanggil `panic()` di handler HTTP, service bisnis, atau background worker. Selalu kembalikan `error`. Middleware `recover()` wajib terpasang di router utama DAN di setiap *goroutine* background worker agar layanan IGD/PONED 24 jam tidak tumbang akibat error terisolasi.
2. **Isolasi Tenant, Batas Pandang Peran (`RequireWorkspaceScope`), & Validasi SPM Ter-Masking:**
   - Setiap query & handler data klinis/stok/transaksi WAJIB memverifikasi `facility_id` (`puskesmas_id`) dan `active_role` dari session server.
   - **Pemisahan Tegas Data:** Peran `kasir`/`loket` DILARANG mengakses endpoint SOAP/diagnosis/lab; peran `gfk` DILARANG mengakses data/NIK pasien (Zero Patient Data); peran `posyandu` DILARANG mengakses riwayat obat dokter/diagnosis sensitif; `A-Dinkes` BNBA sensitif (HIV/TB/ODGJ) wajib verifikasi SK bidang terkait & mencatat ke `audit_logs`; Superadmin IT dilarang mengakses isi catatan rekam medis pasien tanpa otorisasi audit resmi.
   - **Ekspor Bukti Validasi SPM & Auto-Masking:** Endpoint ekspor validasi 12 Indikator SPM wajib memfilter spesifik per 1 indikator (hanya kolom bukti tanggal & pemenuhan standar layanan SPM, tanpa membocorkan SOAP/resep lengkap) serta mencatat `audit_logs` (`EXPORT_SPM_EVIDENCE`). Untuk indikator sensitif **HIV/AIDS, ODGJ Berat, dan TB**, backend Go WAJIB menerapkan *masking* otomatis tanda bintang (`*`) pada `nama` (`B*** S***`) dan `nik` (`620301********04`), membatasi alamat maksimal tingkat `desa/kecamatan` (dilarang jalan/RT/RW/no_hp), serta menghasilkan kolom `pseudonym_id` deterministik berbasis HMAC-SHA256 (`APP_SECRET_KEY + patient_id`) agar verifikator/Inspektorat tetap dapat memvalidasi ketiadaan data ganda tanpa mengetahui identitas asli pasien.
3. **No Hard Delete Rekam Medis & Retensi 25 Tahun:** Data pasien, kunjungan, CPPT, e-MAR, resep, lab, dan `audit_logs` TIDAK BOLEH dihapus (`DELETE`). Gunakan status `cancelled` / `void`, tabel `medical_record_amendments` (Addendum), dan *Soft-Merge* untuk penggabungan profil duplikat/pasien darurat.
4. **Kepatuhan Data Kependudukan (Dukcapil):** Dilarang membuat migrasi/importer salinan penuh database penduduk Dukcapil. Data penduduk hanya diperoleh secara legal sebagai **Data Agregat Proyeksi Pusdatin** (KMK No. HK.01.07/MENKES/920/2025 — 231 desa/kelurahan definitif aktif, melewati 2 desa non-definitif berpenduduk 0 di Kec. Dadahup) atau via **Verifikasi Real-Time Web Service Dukcapil (PKS) / IHS SATUSEHAT** saat pasien mendaftar, serta pengiriman **Data Balikan** kelahiran dan kematian hanya lewat jalur resmi **SATUSEHAT–SIAK / PKS Layanan 3-in-1 Disdukcapil Kapuas**.
5. **Immutable Audit Trail:** Wajib mencatat `LOGIN`, `FAILED_LOGIN`, `VIEW_CROSS_FACILITY_RECORD`, `PATIENT_PORTAL_VIEW`, `CREATE`, `UPDATE`, `CANCEL`, `SOFT_MERGE`, `BACKDATE_ENTRY`, `EXPORT_DATA`, `EXPORT_SPM_EVIDENCE`, `IMPORT_EXCEL`, `PRINT_CERT`, & `REMOTE_SIGNOFF` ke `audit_logs`.
6. **Model RBAC Dua Lapis + Multi-Role & Active Role (Katalog Role Terkunci):**
   - **Lapis 1 — Katalog Role (Terpusat, Seed Migration):** Definisi role & matriks izin didefinisikan oleh tim IT Dinkes (tabel `roles`) — TIDAK BISA diedit dari UI oleh Admin Puskesmas. Katalog: `loket_kasir`, `dokter`, `dokter_gigi`, `perawat`, `bidan`, `apoteker_unit`, `lab_analyst`, `pj_klaster` (1–4), `koordinator_program`, `kapus`, `admin_puskesmas`, `nakes_pustu`, `kader_posyandu`, `gfk`, `dinkes_bidang`, `superadmin_it`.
   - **Lapis 2 — Penugasan User ke Role (Delegasi Berpagar):** Admin Puskesmas membuat akun & memilih role dari katalog (tabel `user_roles`) dengan aturan: *no self-assignment*; role sensitif (`dinkes_bidang`, `gfk`, `superadmin_it`) hanya via Admin Dinkes + TOTP + audit; *segregation of duties* (mis. `apoteker_unit` + `loket_kasir` pada transaksi sama dilarang); akun mutasi diberi status `inactive` (bukan hapus).
   - **Multi-Role & Active Role Session:** Satu pegawai (satu akun/NIK) boleh memiliki banyak role. Session WAJIB membawa tepat satu `active_role` + `active_workspace` + `active_facility_id`, dipilih via **Role Switcher** di header. Izin dihitung dari `active_role` SAJA — **DILARANG menghitung izin dari union semua role**.
   - **Audit Log Mencatat Role Aktif:** Kolom `audit_logs` wajib memuat `(user_id, facility_id, active_role, action, target)`.
7. **Session, Auth Petugas, & Keamanan Portal Pasien Mandiri (Buku KIA & Buku Lansia):**
   - Cookie sesi wajib `HttpOnly`, `Secure`, `SameSite=Strict`; idle timeout petugas **30 menit** di server (peringatan popup menit ke-28); idle timeout Portal Pasien **15 menit**.
   - DILARANG mewajibkan Cloudflare Turnstile / CAPTCHA eksternal atau OTP Email pada login harian.
   - Wajib *Honeypot field* + *Rate Limiter* + **Captcha SVG lokal** (muncul setelah 3x gagal login) + blokir sementara 15–30 menit (setelah **5x gagal login**).
   - Terapkan **Trusted Device** untuk PC Puskesmas, wajibkan **TOTP Offline (`pquerna/otp` + recovery codes)** untuk `A-Dinkes`/Kapus/Admin/GFK atau perangkat baru/luar kantor, & dukung reset sandi oleh Admin Puskesmas secara tatap muka untuk wilayah tanpa sinyal.
   - **Portal Pasien Mandiri (Buku KIA & Buku Lansia Digital):** Portal hanya membaca (*read-only*) via Internal API RME (dilarang input ganda). Autentikasi pasien wajib memakai **3 faktor cocok sekaligus (`NIK + Tanggal Lahir + Kode Akses acak 8–10 karakter alfanumerik`)** yang di-hash **Argon2id**, otomatis hangus & diganti saat pasien berkunjung baru (TTL maks 6 bulan). Pesan gagal login wajib netral (*"Kombinasi NIK, Tanggal Lahir, dan Kode Akses tidak sesuai"*, anti-enumerasi NIK). Hasil sangat sensitif (HIV reaktif / psikiatri risiko tinggi) wajib ditahan dari tampilan web dengan pesan konsultasi dokter sesuai **Pasal 33 UU PDP**.
8. **Pencarian & Privasi Kiosk / Ruang Tunggu:**
   - `Ctrl+K` Global Command Palette HANYA mengindeks menu (terfilter RBAC), pengaturan tema, fasilitas/wilayah, & bantuan `?` — DILARANG mengembalikan data pasien.
   - Layar `/kiosk-mandiri` wajib menyamarkan nama pasien saat konfirmasi NIK dan dilarang menampilkan alamat lengkap atau diagnosis. Penentu poli anjungan WAJIB menggunakan **Rule-Based Triage Matrix** (Langkah 1 *Red Flag* IGD/PONED) — dilarang memakai *generative AI*.
   - Pita warna map P2M/sensitif hanya tampil di layar petugas, DILARANG tampil di TV ruang tunggu.
9. **Klinis, IoT, WhatsApp, & AI Guardrails:**
   - **Alat Kesehatan IoT (BLE GATT / Web Serial):** Hanya boleh melakukan *auto-fill* ke input form (*Human-in-the-Loop*); DILARANG auto-commit ke DB tanpa aksi simpan nakes.
   - **WhatsApp Outbox (Fase 2):** Wajib cek `wa_opt_in == true`, kirim hanya di *Quiet Hours* (`08.00–17.00 WIB`), **DILARANG menyebut nama penyakit sensitif (TB/HIV/Jiwa)**, dan **Clinical Guardrail WAJIB membatalkan antrean pengingat secara otomatis apabila pasien sudah kontrol lebih awal, resep dibatalkan, atau tercatat berstatus meninggal dunia**.
   - **Guardrail Penggunaan Obat Rasional (POR):** Sistem farmasi wajib memvalidasi dan membatasi peresepan antibiotik pada ISPA non-pneumonia dan diare non-spesifik, serta injeksi pada myalgia sesuai indikator mutu Kemenkes.
   - **AI TOR/RAB (`e-BLUD`):** Angka tarif, satuan, & perkalian RAB WAJIB dihitung deterministik oleh kode Go dari tabel Master SSH/SBU & SIPD — dilarang mempercayakan perhitungan angka anggaran kepada LLM.
10. **Rahasia, Lingkungan Uji (`staging`), & Validasi Impor Excel:**
    - Jangan pernah menulis secret/token/data pasien nyata ke kode, test, atau log. Gunakan `.env` dan data dummy. Halaman depan publik dilarang menampilkan data identitas pasien atau kasus individu.
    - Jika `APP_ENV=staging` & `ALLOW_PUBLIC_INDEXING=false`, backend WAJIB melayani `/robots.txt` (`Disallow: /`), menyisipkan header `X-Robots-Tag: noindex, nofollow`, dan menampilkan pita `"LINGKUNGAN UJI COBA — DATA DUMMY"`.
    - Impor `.xlsx` (Posyandu/CKG/luar gedung) wajib menggunakan template resmi, batas ukuran `≤ 5 MB`, cek *magic bytes* OOXML/ZIP (`.xlsx`), melewati tahap pratinjau *dry-run* (Hijau/Kuning/Merah), cek anti-duplikasi `(patient_id, visited_at::date, facility_id, activity_type)`, menghapus file sementara setelah diproses, & mencatat sumber `excel_import` + nama file ke `audit_logs`.

## 4. Standar Visual, Design System, Tema, Taktil, Peta, & Portal Login (*Self-Hosted*)
- **Filosofi Visual ("Clinical Precision Meets Effortless Craft"):**
  - **High Signal-to-Noise Ratio:** Memprioritaskan hierarki tipografi, kejelasan data klinis, dan ruang bernapas (*whitespace*) terukur.
  - **Tonal Elevation & Mode Tema (Light / Campuran / Dark):**
    - Canvas `#F8FAFC`, Surface Kartu `#FFFFFF`, Sub-Surface `#F1F5F9`, border tipis `1px solid rgba(15, 23, 42, 0.08)`, bayangan halus `0 1px 2px rgba(15, 23, 42, 0.04)`.
    - Default tampilan klinis siang hari adalah `Light`. Sediakan pengalih tema yang disimpan di `localStorage`: **Light**, **Campuran** (header/sidebar gelap `#0F766E` / `#0F172A`, area kerja/form tetap terang `#FFFFFF`), dan **Dark** shift malam (`#0B1120` & `#111827` — DILARANG hitam pekat `#000000` agar mata tidak lelah). Saat cetak PDF/Thermal (`@media print` & `Typst`), wajib selalu memaksa latar putih dengan teks hitam.
- **Palet Warna & Pita Status Klinis:**
  - Aksen primer: **Kapuas Medical Teal (`#0F766E` / `#0D9488`)**.
  - Status klinis (kontras wajib **WCAG AA ≥ 4.5:1**): Merah/Rose (alergi/risti/gagal/*Red Flag*), Kuning/Amber (peringatan/pending), Hijau/Emerald (aman/lunas/terkirim). Gunakan *tinted badge* halus (`bg-emerald-50 text-emerald-700 ring-1 ring-emerald-600/20`).
  - Pita warna map digital internal (Putih/Slate=Dewasa, Kuning=Anak, Hijau=KIA/Bumil, Pink=Gigi, Merah=IGD, Oranye=P2M, Ungu/Teal=Lansia) wajib berpasangan dengan **ikon dan label teks** agar ramah buta warna.
- **Tipografi Lokal (*Self-Hosted*) & Skala Geometri:**
  - Headings: `Plus Jakarta Sans` (tracking `-0.02em`), Body: `Roboto`, Angka medis/NIK/Waktu/Dosis/Stok/Rupiah wajib `Roboto Mono` atau `tabular-nums`. Seluruh file font (`.woff2`/`.ttf`) wajib disimpan lokal di `static/fonts/` (DILARANG memuat dari CDN eksternal). PDF `Typst` memakai font lokal di `assets/fonts/` (`Plus Jakarta Sans` untuk laporan/lab; `Liberation Sans / Carlito` untuk surat dinas).
  - Skala geometri 4px/8px: `rounded-xl` (12px) untuk kartu utama, `rounded-lg` (8px) untuk tombol/input/item sidebar, `rounded-full` hanya untuk pill status/avatar. Target sentuh $\ge 40\text{px}$ desktop klinis / $\ge 48\text{px}$ mobile & kiosk.
- **Sentuhan Taktil, Taskbar Dock macOS (CSS-Only), & Anti-Pattern UI:**
  - **Zero Layout Shift (CLS = 0):** Transisi HTMX wajib memakai progress bar tipis di atas atau *skeleton placeholder* berdimensi tetap.
  - **Anti-Modal Bertumpuk:** DILARANG membuka modal di atas modal. Gunakan **Slide-Over Drawer** di sisi kanan untuk melihat detail riwayat pasien atau pratinjau dokumen.
  - Efek taktil ringan berbasis GPU (`transform` & `box-shadow` dengan kurva pegas `cubic-bezier(0.34, 1.56, 0.64, 1)`): tombol terangkat halus `-1.5px` saat hover dan membal `scale(0.95)` (`70ms`) saat diklik; tambahkan `navigator.vibrate?.(10)` saat aksi simpan sukses di modul mobile (`e-Posyandu`/`e-Pustu`).
  - Taskbar / Portal Dock ekosistem memakai animasi gelombang pembesaran ala macOS berbasis CSS `:has()` murni tanpa JS berat.
  - **Larangan Anti-Pattern UI (Wajib Lolos Review Visual):**
    1. DILARANG memakai gaya komponen DaisyUI mentah tanpa penyesuaian padding, tipografi, dan border halus.
    2. DILARANG membuat tabel dengan *horizontal scrollbar* pada resolusi 1366px, badge bertumpuk lebih dari 3 per baris, atau gradien warna pelangi pada kartu metrik.
    3. DILARANG menampilkan tabel kosong mentah atau kode error teknis HTTP; wajib ada *empty state* tenang (ikon + 1 kalimat penjelasan + 1 tombol aksi) serta validasi form *inline* tepat di bawah kolom terkait tanpa menghapus isian pengguna.
    4. DILARANG memasang efek pembesaran/pergeseran posisi (`scale > 1`) pada baris tabel pasien, resep, atau dosis obat agar tidak salah klik. Wajib sertakan `@media (prefers-reduced-motion: reduce)`.
  - **Collapsible Navigation Rail & Live Badge (Gaya YouTube Google TV):** Sidebar kiri pada `rme.html` dan workspace terkait wajib mendukung mode ciut menjadi jalur ikon vertikal ramping (`~64px`) lengkap dengan *badge* jumlah antrean/resep/lab *real-time* dan *tooltip* hover (status ciut/terbuka tersimpan di `localStorage`).
- **Pemisahan Layout `web-kesehatan-lansia`:** Portal akses mandiri pasien (warga Ibu Hamil & Lansia) wajib memakai `patient_portal.html` dengan autentikasi 3-faktor, sedangkan Dashboard Pantauan Lansia bagi petugas Dinkes ditempatkan terpisah di `dinkes.html`.
- **Portal Publik, Peta Drill-Down QGIS 2 Tingkat, & Split-Screen Login:**
  - Tombol menu `Masuk Petugas ▾` di **pojok kanan atas header** (`RME Puskesmas`, `Pustu/UPKDK`, `e-Posyandu`, `GFK`, `Labkesda`, dan `A-Dinkes`), disertai akses Portal Pasien (KIA/Lansia) & Cek QR Surat.
  - **Peta Halaman Depan (2 Tingkat Terisolasi):**
    - *Tingkat 1 (Induk Kabupaten):* Peta vektor SVG batas **17 kecamatan Kab. Kapuas (ekspor QGIS)** yang di-host lokal di `static/maps/` (`viewBox="740 310 730 1860"`, kotak putih A4 dibersihkan, `pointer-events: none` pada label teks, adaptif Dark Mode, plus *tooltip*).
    - *Tingkat 2 (Drill-Down Terisolasi via HTMX):* Mengklik salah satu kecamatan (`/public/kecamatan/{kode_kec}`) langsung mengganti kanvas menjadi **HANYA peta kecamatan terpilih** menggunakan `viewBox` presisi masing-masing file SVG kecamatan (atau proyeksi GeoJSON dinamis dari Go) beserta pin Puskesmas/Pustu dan tombol `« Kembali ke Peta Kabupaten` (disertai *fallback* daftar bila peta kecamatan belum diunggah). Mengklik pin Puskesmas (`/public/puskesmas/{id}`) membuka profil + Jam Pelayanan + **4 Tab Transparansi Publik** dari tabel *cache pre-computed*.
    - Tab kedua **OpenStreetMap + Leaflet** wajib di-*lazy-load*, dan tautan petunjuk arah memakai link URL gratis Google Maps (`?q={lat},{lon}`) tanpa API Key berbayar.
  - **Layar Login *Split-Screen*:** Sisi kiri menampilkan sapaan unit (*"Selamat Datang Kembali, [Nama Puskesmas]"*) dan ilustrasi vektor **SVG ringan**; pada layar HP (`< 768px`) sisi kiri menyusut menjadi header ringkas di atas form. Sisi kanan kartu berbingkai + ikon mata pada password + tombol awal Teal/Amber lembut (DILARANG merah awal). Animasi bingkai berpendar CSS murni (`@property` + `conic-gradient`), lalu berubah menjadi hijau + centang (`✓`) selama `0.4–0.6 detik` saat sukses (`200 OK`), atau berhenti merah saat gagal.
- **Bantuan Kontekstual:** Sertakan tombol `?` di header tiap modul untuk menampilkan ringkasan panduan halaman tersebut.

## 5. Modul Cetak Terpusat (Anti-Custom-Print-Bebas)
- Katalog template cetak BAKU terpusat di repositori (`templates/typst/` untuk PDF A4 ber-QR, `templates/thermal/` untuk HTML `@media print`) dengan nomor versi — BUKAN template bebas per Puskesmas.
- Satu jenis dokumen = satu template (parameter `jenis_surat`, `kop/logo per faskes` lewat data context Typst, bukan file baru).
- Menambah/mengubah template wajib lewat *code review* & berlaku seragam untuk 26 Puskesmas.
- Setiap PDF resmi wajib memuat QR verifikasi.

## 6. Standar Kode, Optimalisasi 25 Tahun, & Verifikasi Sebelum Selesai
- **Optimalisasi & Kebersihan Sistem (*Housekeeping Worker*):** Sediakan *goroutine worker* terjadwal (wajib dibungkus `recover()`) untuk:
  - Menghapus data *ephemeral* kadaluwarsa (session expired, Captcha SVG, dan file sementara unggahan Excel).
  - Mengarsipkan payload JSON `outbox_jobs` yang berstatus sukses `> 90 hari` (**DILARANG keras menghapus rekam medis pasien atau `audit_logs`**).
  - Menjalankan `REINDEX CONCURRENTLY` terjadwal pada dini hari agar indeks PostgreSQL tetap cepat selama 25 tahun tanpa memblokir transaksi IGD/PONED 24 jam.
  - Menyediakan endpoint metrik internal untuk **Panel Kesehatan Sistem `A-Dinkes`** (pantau query lambat via `pg_stat_statements`, antrean gagal *Dead-Letter Queue*, kapasitas disk Linux, & status uji *restore* backup bulanan).
- SQL terpusat di `db/queries/*.sql` (dihasilkan `sqlc generate`); **dilarang query inline di kode Go**.
- Migrasi via `pressly/goose` (direkomendasikan), di-embed via `embed.FS`.
- Error di service wajib dibungkus dengan `fmt.Errorf("...: %w", err)`.
- Setiap selesai menulis/mengubah kode, WAJIB lulus tanpa error:
  1. `gofmt -l .` (tidak ada output)
  2. `golangci-lint run` (aktifkan `errcheck`, `nilerr`, `wrapcheck`)
  3. `go vet ./...`
  4. `go test -race ./...`
- `govulncheck` wajib di CI mingguan.
- **Cakupan Pengujian Wajib:**
  - Isolasi multi-tenant antar-Puskesmas dan pembatasan peran Kasir/GFK/Posyandu.
  - Ekspor bukti validasi SPM indikator HIV/ODGJ/TB selalu menghasilkan `nama` & `nik` ter-masking (`*`), alamat tanpa RT/RW/HP, serta `pseudonym_id` HMAC yang konsisten.
  - Keamanan Portal Pasien (3-faktor login, hash Argon2id kode akses, invalidasi kode saat kunjungan baru, pesan error netral, dan penahanan hasil sensitif Pasal 33 UU PDP).
  - Perhitungan otomatis rumus Sasaran Bumil Risti Kemenkes ($20\%$) dan PWS KIA Form 1–4.
  - Evaluasi *auto-lock* penutupan laporan bulanan tanggal 5 pukul 23:59 WIB serta alokasi Addendum pasca tgl 5 (*Blank Spot*).
  - Pengelompokan umur agregat LB-1 (Formulir 11) ke dalam 10 interval baku + logika Kasus Baru vs Lama.
  - Standarisasi *Zero Reporting* (nilai 0 tetap utuh saat ekspor Excel/PDF Form 1–20, kecuali Form 14).
  - Pembatalan otomatis antrean WhatsApp jika pasien berstatus meninggal dunia, resep batal, atau sudah kontrol lebih awal.
  - Skor Morse, EWS Modified, VIP Phlebitis, Barthel Index, impor Excel *dry-run* & anti-duplikasi, validasi JSON FHIR SATUSEHAT, dan tombol cetak kontekstual.

---

## 7. Addendum Kesiapan Produksi, Struktur Repo, & Penyelarasan (v3.5+)

> Bagian ini ditambahkan tanpa mengubah atau mengurangi aturan pada Bagian 1–6. *(Catatan klarifikasi bahasa: referensi `"dari Rust"` pada Bagian 4 Tingkat 2 di atas telah beralih ke **Go** sesuai penetapan Tech Stack Go pada Bagian 1).*

1. **Penyelarasan "Zero Config Nakes", Isolasi Menu Bridging, & Prototipe UI:**
   - Konfigurasi kredensial integrasi (BPJS P-Care/Antrol, SATUSEHAT, Dukcapil, & API Key eksternal) **WAJIB terisolasi hanya di workspace `A-Dinkes`** (`dinkes.html`) dengan izin `superadmin_it`/`dinkes_bidang` + TOTP. Halaman administrasi Puskesmas hanya memuat **pengaturan operasional kontekstual** (jadwal poli, shift jaga, ruang/bed, serta saklar *Progressive Feature Toggle*).
   - Implementasi tata letak, warna, *Collapsible Navigation Rail*, dan *Taskbar Dock* merujuk pada dokumen **`SIKDA-RME-Preview.html`**.
2. **Struktur Direktori Baku Repositori Go (`rme-kapuas-app`):**
   - `cmd/server/` (entrypoint server & workers), `cmd/edge-agent/` (opsional agen lokal `e-Pustu` berbasis `modernc.org/sqlite`), `internal/config/`, `internal/platform/` (`pgxpool`, middleware, `Typst` semaphore, `excelize`, housekeeping & partition scheduler), `internal/modules/` (`auth`, `patient`, `kiosk`, `encounter`, `ranap_poned`, `pharmacy`, `lab`, `pustu`, `posyandu`, `gfk`, `labkesda`, `dinkes`, `reporting`, `spm`, `ekinerja`, `p123_manajemen`, `patient_portal`, `public_portal`), `internal/integrations/`, `db/migrations/`, `db/queries/`, `internal/db/` (output `sqlc`), `templates/`, dan `static/`.
3. **Ketahanan Database, Partisi Otomatis, Konkurensi, & Idempotency:**
   - **Otomatisasi Partisi PostgreSQL:** `Housekeeping Worker` wajib memeriksa dan membentuk partisi tabel otomatis (`encounters`, `audit_logs`, `outbox_jobs`) minimal **3 bulan ke depan** setiap pekan serta mengirim alert ke **Panel Kesehatan Sistem `A-Dinkes`** bila partisi bulan depan belum tersedia.
   - **Anti-Race Condition & Idempotency Sync:** Pemotongan stok FEFO, penomoran surat/e-RM, dan pemesanan bed Ranap wajib menggunakan transaksi DB (`pgx.Tx`) + row-level locking (`SELECT ... FOR UPDATE`) atau optimistic locking. Sinkronisasi offline (`e-Pustu`, `e-Posyandu`) wajib memvalidasi `client_mutation_id` (UUID unik) untuk mencegah duplikasi record saat jaringan putus.
   - **Enkripsi Rahasia & Pemisahan Kunci:** Token integrasi eksternal dan `totp_secret` di DB wajib dienkripsi (`AES-256-GCM`). Kunci `SPM_PSEUDONYM_KEY` wajib dipisah dari `SESSION_KEY`.
4. **Penguncian Rekam Medis, Privasi e-Kinerja, & Lampiran Medis:**
   - Mutasi langsung pada encounter berstatus `SIGNED/LOCKED` wajib ditolak; perubahan hanya lewat Addendum (`medical_record_amendments`) + `audit_logs`.
   - Handler ekspor **e-Kinerja Mandiri** wajib memfilter `user_id`/`practitioner_id` dari session aktif (dengan filter tanggal) dan dilarang menyertakan `nik`, `nama_lengkap`, `alamat`, atau `diagnosis_sensitif`.
   - Unggahan lampiran klinis wajib divalidasi *magic bytes* (`≤ 5 MB`), dibersihkan metadata EXIF/GPS-nya, disimpan di luar `static/`, dan dilayani lewat handler terotorisasi `RequireWorkspaceScope`.
5. **Kepatuhan Lisensi & Tambahan Pengujian Wajib (`go test -race ./...`):**
   - Seluruh library Go, JS/CSS, ikon, dan font lokal wajib berlisensi permisif aman bagi instansi pemerintah (MIT, Apache-2.0, BSD, ISC, SIL OFL).
   - Wajib menguji: idempotency `client_mutation_id`, konkurensi stok FEFO, penolakan edit encounter `SIGNED/LOCKED`, kebocoran identitas di ekspor e-Kinerja, serta insert partisi otomatis pergantian bulan.

---

## 8. Addendum Pedoman Teknis: Modul Manajemen Puskesmas (P1–P2–P3), SMD Otomatis, & Kalkulator Sasaran

> Bagian ini ditambahkan tanpa mengubah atau mengurangi aturan pada bagian sebelumnya.

1. **Penempatan & Hak Akses Modul P1–P2–P3:**
   - Ditempatkan pada **Workspace RME Puskesmas** (`rme.html`, Klaster 1 Manajemen), hanya untuk `active_role` **`kapus`**, **`pj_klaster`** (Klaster 1), dan **`admin_puskesmas`** (dengan pantauan **`dinkes_bidang`** di `dinkes.html`).
   - Pengelolaan **Bank Pertanyaan Standar SMD**, jadwal pengingat siklus P1 (default Juli–Agustus), serta **Tabel Konstanta Rasio Sasaran & CBR berversi** dikunci hanya di workspace **`A-Dinkes`**.
2. **Integritas Perhitungan Sasaran & Performa *Gap Analyzer*:**
   - **Dilarang Hardcode Koefisien:** Angka CBR, pengali $1{,}1$ / $1{,}05$ / $20\%$, serta rasio demografi KMK 920/2025 wajib dibaca dari tabel konfigurasi berversi tahunan di DB (dengan unit test verifikasi rumus).
   - **Snapshot Sasaran Historis & Query Partisi:** Dokumen RUK/SMD mengikat versi sasaran tahun berjalan agar laporan lama tidak berubah retroaktif. Query *Gap Analyzer* wajib menyertakan filter rentang tanggal pada `encounters` demi *partition pruning* dan memakai modul `internal/reporting/`.
3. **Jembatan `e-PKP` & Privasi Dokumen Manajemen:**
   - Data yang dikirim ke `e-PKP` dan yang tercetak di paket **SMD, MMD, & Lokmin** hanya boleh memuat **agregat non-identitas** (dilarang BNBA/NIK/Nama pasien), serta dicetak lewat template terpusat **Typst** ber-QR (`templates/typst/`).

---

## 9. Addendum Penandaan Field Interoperabilitas, *Pre-Flight Check*, & Notifikasi Gagal Bridging

> Bagian ini ditambahkan tanpa mengubah atau mengurangi aturan pada bagian sebelumnya.

1. **Penandaan Visual Halus (*Subtle Micro-Badge*):**
   - Komponen UI klinis (`templates/`) wajib menandai kolom pemetaan wajib SATUSEHAT (`SS`) dan BPJS (`JKN`) menggunakan **lencana mikro halus** beserta *tooltip* di samping label kolom — **dilarang menggunakan blok warna mencolok atau ikon error merah** agar tidak mengganggu fokus klinis maupun memicu bias terhadap tanda bahaya (*Red Flag*).
2. **Peringatan Kesiapan Lokal (*Pre-Flight Check* — Non-Blokir):**
   - Sebelum mutasi status encounter menjadi selesai/terkunci (`SIGNED/LOCKED`), service klinis wajib menjalankan pengecekan kesiapan pemetaan **secara lokal di memori/DB tanpa panggilan jaringan ke API eksternal** (misal cek IHS pasien/nakes, kode KFA obat, LOINC lab, atau batch vaksin).
   - Jika ditemukan kekurangan berisiko gagal kirim, endpoint mengembalikan respons *Soft Warning* HTMX yang memberi nakes pilihan `[Lengkapi Sekarang]` atau `[Tetap Selesaikan Pemeriksaan]` (dilarang keras memblokir penyimpanan layanan klinis).
3. **Alur Notifikasi Kegagalan Bridging Bertingkat:**
   - **Retry Senyap:** Kegagalan sementara jaringan/server pusat (`5xx`/timeout) ditangani otomatis oleh *Outbox Worker* (`exponential backoff`) tanpa mengganggu UI ruang periksa.
   - **Notifikasi Terarah ke Admin:** Kegagalan permanen (`4xx Data Reject`) dan antrean *Dead-Letter Queue* (DLQ) wajib memunculkan **badge notifikasi real-time & daftar tindak lanjut** pada **Admin Puskesmas** (untuk perbaikan data/mapping tingkat unit + aksi `Kirim Ulang`) serta pada **Panel Kesehatan & Sync Monitoring `A-Dinkes`** (untuk gangguan masif/master mapping kabupaten), lengkap dengan *unit test* alur DLQ dan *Soft Warning* non-blokir.

   ---

## 8B. Tambahan Pedoman Teknis Implementasi, Keamanan, & Interoperabilitas (v3.5 Final)

> Bagian ini adalah aturan teknis mengikat (*append-only*) bagi seluruh pengembang dan agen AI. Seluruh kode backend dan worker dibangun murni menggunakan **Go (Golang)**.

### A. Arsitektur Brankas Arsip Terpadu (*Document Vault*) & RBAC Bidang
1. **Penyimpanan Berkas Terisolasi:** Berkas arsip administrasi (Rekap Absen, KAK/TOR/RAB BOK, Berita Acara Stok Opname) disimpan di direktori terproteksi di luar `static/`, dengan validasi *magic bytes* ketat (`PDF`, `XLSX`, `DOCX`, ukuran $\le 5\text{ MB}$), nama file berbasis UUID/Hash aman, dan dilarang dapat diakses lewat URL publik langsung.
2. **Batas Pandang Dokumen (*Document Scope Enforcement*):**
   - Handler Brankas Arsip wajib memeriksa atribut bidang pada peran `dinkes_bidang`.
   - Pengguna dengan ruang lingkup BOK/Perencanaan DILARANG menerima berkas kategori absensi pegawai; pengguna kepegawaian DILARANG menerima berkas perencanaan dan data pasien.
   - Setiap unduhan berkas wajib memicu `audit_logs` dengan format `(user_id, facility_id, active_role, action='DOWNLOAD_VAULT_DOC', target=document_id)`.
   - DILARANG membuat mekanisme multi-login pada satu akun (*shared account concurrent login*).

### B. Otomasi Modul P1–P2–P3 & Kalkulator Sasaran
1. **Perhitungan Deterministik di Go:** Seluruh rumus sasaran riil 231 desa (Lapis 1, 2, dan 3) wajib dihitung secara deterministik oleh kode Go membaca tabel konstanta berversi tahunan (`target_projection_constants`), DILARANG mengandalkan kalkulasi sisi browser (JS) atau AI.
2. **Mesin SMD Otomatis:** Service `p1_smd` bertugas mencocokkan indikator kesenjangan (*gap*) hasil query pelaporan dengan relasi `smd_question_banks.indicator_code` yang telah ditetapkan Dinkes untuk membentuk kuesioner desa.
3. **Filter Partisi:** Setiap query rekap P1–P2–P3 ke tabel `encounters` dan `audit_logs` WAJIB menyertakan klausul batas tanggal (`visited_at >= ... AND visited_at < ...`) agar *PostgreSQL partition pruning* bekerja maksimal.

### C. Mesin Pelaporan & Pengecualian Kasus Sehat (Filter Blok `Z`)
1. **Pengecualian Mutlak Blok Z:** Pada fungsi agregasi `internal/reporting/` untuk Formulir 11 (LB-1 Kesakitan) dan Formulir 14 (10 Penyakit Terbanyak), query SQL wajib menyisipkan filter pengecualian:
   `AND icd10_code NOT SIMILAR TO 'Z[0-9]%'`
   sehingga kunjungan CKG, ANC normal, atau imunisasi tidak menggeser peringkat penyakit kesakitan.
2. **Kunjungan Sehat vs Sakit:** Kunjungan CKG tanpa temuan klinis hanya dicatat ke Formulir 10 (Total Kunjungan & Layanan) dan dikirim sebagai `Kunjungan Sehat` pada P-Care BPJS. Jika ditemukan kondisi medis abnormal dan nakes memilih *Alihkan ke Dokter*, barulah encounter/diagnosis sekunder pasien tersebut masuk ke agregasi penyakit LB-1.

### D. Penandaan Visual Interoperabilitas & Pre-Flight Check
1. **Lencana Mikro Halus (*Subtle Micro-Badge*):**
   - Kolom form input yang dipetakan ke SATUSEHAT dan BPJS ditandai dengan badge mikro teks tipis ber-tooltip: `<span class="badge badge-xs badge-ghost text-teal-700" title="Sinkron ke SATUSEHAT">SS</span>` atau `JKN`.
   - DILARANG menggunakan warna merah menyala, animasi berkedip, atau tanda bintang selain untuk menandai kolom wajib simpan lokal.
2. **Local Pre-Flight Check (< 10 ms):**
   - Handler finalisasi pemeriksaan (`/encounter/{id}/sign`) wajib memvalidasi kesiapan data secara internal (cek ketersediaan IHS nakes/pasien, KFA obat, LOINC lab, batch vaksin) di memori DB lokal sebelum commit status `SIGNED`.
   - Jika belum lengkap, kembalikan fragmen HTML HTMX berupa modal peringatan ramah (*Soft Warning*) yang menyediakan tombol `[Lengkapi Sekarang]` atau `[Tetap Selesaikan Pemeriksaan]`. Sistem DILARANG menggagalkan/memblokir aksi dokter bila dokter memilih tetap menyelesaikan.
3. **Dead-Letter Queue (DLQ) & Notifikasi Admin:**
   - Error bridging sementara (koneksi timeout / HTTP 5xx) ditangani outbox retry senyap (`exponential backoff`).
   - Error data ditolak (HTTP 4xx) setelah 3x percobaan dialihkan ke status `DEAD_LETTER` dan memicu SSE (*Server-Sent Events*) notifikasi badge merah khusus pada header antarmuka `Admin Puskesmas` dan `A-Dinkes` lengkap dengan tombol perbaikan dan kirim ulang.

### E. Standarisasi Tanda Tangan & Verifikasi QR Publik 2-Lapis
1. **Otentikasi Tanda Tangan Nakes:** Penandatanganan resume/surat/laporan diverifikasi via pencocokan PIN Transaksi 6 digit yang di-hash Argon2id, mencatat `Provenance.signature` (system `urn:iso-astm:E1762-95:2013`), serta menghasilkan hash SHA-256 dokumen yang tertanam dalam payload QR Code Typst.
2. **Tanda Tangan Pasien Layar Sentuh:** Endpoint `/signature/patient/capture` menerima data koordinat sentuh/SVG/base64 PNG dari canvas layar, menyimpannya melekat pada baris transaksi kunjungan saat itu, dan langsung memusnahkan payload sementara setelah dokumen PDF final digenerate.
3. **Proteksi Endpoint Cek QR Publik (`/public/verify-qr/{uuid}`):**
   - Respons awal publik hanya menampilkan status validitas, nomor dokumen, faskes, nama penandatangan, dan `nama` pasien ter-masking (`B*** S***`).
   - Tampilan rincian isi dokumen hanya dikembalikan apabila request POST menyertakan 4-digit PIN verifikasi fisik surat atau tanggal lahir pasien yang cocok.

### F. Mode Jaga Malam Puskesmas Terpencil & Sub-Stok UGD
1. **Bypass Alur Loket untuk Kasus IGD/PONED:** Nakes jaga malam dengan role `perawat`/`bidan`/`dokter` memiliki hak akses langsung ke endpoint registrasi cepat `/encounter/emergency-register` untuk membuat rekam medis baru di luar jam operasional loket.
2. **Audit Tagihan Malam:** Setiap transaksi pembayaran tunai yang dicatat nakes pada mode darurat malam wajib menyertakan kolom `cashier_shift='NIGHT'` dan mencatat aksi `NIGHT_SHIFT_COLLECTION` ke `audit_logs` untuk verifikasi setoran fisik di meja kasir pagi.
3. **Sub-Stok Lemari Emergensi:** Ruang UGD/PONED memiliki kode lokasi gudang sub-stok (`sub_inventory`). Transaksi pemakaian obat darurat di UGD malam wajib memotong saldo `sub_inventory` ruangan melalui transaksi `pgx.Tx` (`SELECT ... FOR UPDATE`), bukan gudang utama apotek.

### G. Standardisasi Pemetaan SATUSEHAT Terkini (v7.24–v7.25 / V12.0)
1. **Data Kelahiran:**
   - Validasi backend Go wajib menolak pendaftaran kelahiran ke SATUSEHAT jika nama bayi masih berstatus draf sementara (`By. Ny.` / `Bayi Nyonya`).
   - Pengiriman `Task` Akta Lahir memakai code `444561001` (SNOMED-CT) dan wajib mencatat nomor balikan `Task.identifier` sistem `http://sys-ids.kemkes.go.id/task/transaction-number` (`TRX-...`).
2. **Pemetaan Imunisasi 3 Lapis:** Outbox worker imunisasi wajib menyusun elemen `Immunization.vaccineCode.coding` membawa 3 sistem sekaligus: KFA (`http://sys-ids.kemkes.go.id/kfa`), CVX Group (`VGxx`), dan CVX Name (`http://hl7.org/fhir/sid/cvx`), serta menyertakan `Observation` untuk `Status Sekolah` pada sasaran anak sekolah (BIAS).
3. **Penyelarasan Pengujian Tambahan (`go test -race ./...`):**
   - Uji filter pengecualian kode `Z` pada kalkulasi agregasi Formulir 11 & 14.
   - Uji simulasi Pre-Flight Check non-blokir (memastikan status kunjungan tetap berhasil disimpan saat pemetaan tidak lengkap).
   - Uji isolasi akses dokumen Brankas Arsip (memastikan akun perencanaan BOK ditolak saat meminta file kategori absensi).
   - Uji integritas saldo sub-stok obat UGD saat diakses konkuren.

   ---

## 10. Addendum Terminologi Berversi, Presisi Dosis, Standar Loading, & Tata Repositori (v3.6)

> Bagian ini ditambahkan tanpa mengubah konteks Bagian 1–9.

1. **Tata Repositori:** `rme-kapuas-app` memuat seluruh kode dan dokumen aturan. Aplikasi dilarang membaca `rme-kapuas-referensi` saat berjalan. Data master masuk lewat *seed migration* (`goose`) berversi yang melalui *code review*. Dilarang menyimpan data pasien, data pegawai, token, atau rahasia di kedua repositori.
2. **Portal Pasien:** Modul `internal/modules/patient_portal/` memakai layout `patient_portal.html`, grup rute dan subdomain terpisah, dan koneksi database dengan peran *read-only* hak minimal (idealnya *view* khusus). Migrasi data portal lansia lama melalui *staging* dan pemeriksaan duplikat NIK.
3. **Terminologi Berversi:**
   - Pemetaan kode disimpan di tabel berversi (dikelola di `A-Dinkes`). Dilarang *hardcode* kode SNOMED/KFA/CVX/LOINC di handler atau template.
   - Setiap `outbox_jobs` menyimpan `terminology_version` yang dipakai agar kegagalan `4xx` dapat dipetakan ulang dan dikirim ulang.
   - Impor tabel terminologi wajib memakai pratinjau *dry-run*. Ambang IMT dibaca per modul dari tabel berversi.
4. **Presisi Dosis & Racikan:** Konversi unit, pembulatan, dan penyebut racikan memakai aritmetika desimal presisi (dilarang `float`). Narkotika tidak dibulatkan. Non-narkotika dibulatkan ke atas hanya pada nilai yang dikirim, sedangkan stok dipotong dengan nilai asli. Hanya kode KFA tingkat POV/POA yang boleh menjadi `Medication.code`. Imunisasi mendukung banyak kode `VGxx`/CVX per vaksin (relasi 1-ke-N).
5. **Standar Loading:** Template memakai komponen skeleton berdimensi tetap dengan jeda tampil 150–200 ms dan batas waktu (default 8 detik, dapat diatur) menuju status "Koneksi lambat" dengan `Coba Lagi`. Spinner dilarang untuk memuat konten. Aksi simpan memakai status teks. HTMX wajib menangani `htmx:timeout` dan `htmx:sendError`. Hormati `prefers-reduced-motion`.
6. **Pemisahan Filter Blok `Z` dan PWS:** Pengecualian blok `Z00–Z99` (Bagian 8B butir C.1) hanya berlaku untuk agregasi penyakit (Formulir 11 dan 14). Indikator layanan dan PWS dihitung dari jenis layanan/kunjungan, bukan dari kode diagnosis, sehingga ANC normal (`Z34`), imunisasi, KB, dan CKG tetap terhitung sebagai capaian.
7. **Pengujian Tambahan Wajib:** pembulatan racikan (narkotika dan non-narkotika), penolakan `Medication.code` tingkat BZA, imunisasi 1-ke-N, penggantian versi terminologi, penyimpanan `terminology_version` pada *outbox*, dan capaian PWS yang tidak terpengaruh filter blok `Z`.

---

## 11. Addendum Pedoman Teknis: PWS Mandiri Sampai Level Posyandu & Penutupan P1 (v3.7)

> Bagian ini ditambahkan tanpa mengubah aturan Bagian 1–10.

1. **Mesin Tunggal PWS:** Perhitungan memakai `internal/reporting/aggregation.go` dengan lingkup `Scope::Desa(id)` dan `Scope::Posyandu(id)`. Dilarang membuat logika hitung terpisah di modul lain. Seluruh query wajib memakai filter rentang tanggal (*partition pruning*) dan `facility_id` dari session.
2. **Tabel Ringkasan Hasil:** Hasil PWS per unit, indikator, dan periode disimpan di tabel ringkasan yang diisi oleh worker terjadwal (berbungkus `recover()`), memakai logika `aggregation.go` yang sama. Tabel ini adalah turunan, bukan sumber data kedua. Kuadran resmi hanya dibaca dari *snapshot* tutup buku.
3. **Konfigurasi Berversi (`A-Dinkes`):** Daftar indikator, target tahunan, profil target musiman, batas minimal sasaran, nama/warna status, definisi *drop-out* (ambang hari, jadwal imunisasi, definisi TB mangkir), dan jadwal kunjungan ANC disimpan di tabel konfigurasi berversi. Dilarang *hardcode*. Perhitungan memakai aritmetika desimal presisi.
4. **Kuadran:** Status dari capaian kumulatif vs target kumulatif. Tren dari capaian bulan berjalan vs bulan lalu. Bulan pertama tanpa pembanding mengembalikan "tren belum tersedia". Sasaran di bawah batas minimal diberi penanda "data terbatas".
5. **Master Posyandu & Wilayah:** Tambahkan master Posyandu dan pemetaan wilayah binaan (RT/RW atau dusun). Sasaran belum terpetakan wajib muncul sebagai kategori "Belum terpetakan". Alokasi sasaran Posyandu disimpan berversi.
6. **Sumber Data Non-Klinis:** Indikator ABJ, air minum, jamban, dan pengawasan pangan dibaca dari modul kegiatan lapangan Klaster 4 dan impor Excel (`dry-run` dan anti-duplikasi sesuai Bagian 3), bukan dari tabel kunjungan pasien.
7. **Batas Pandang `kader_posyandu`:** Endpoint daftar tindak lanjut untuk `kader_posyandu` hanya mengembalikan nama, alamat, dan kode tindakan generik. Dilarang mengembalikan diagnosis, nama program sensitif (TB/HIV/jiwa), atau riwayat obat. Indikator TB, HIV, dan ODGJ berat dilarang terpilah sampai level Posyandu.
8. **Data Offline Terbatas:** Daftar tindak lanjut pada `e-Pustu`/`e-Posyandu` hanya memuat kolom minimum dan memiliki masa kedaluwarsa. Setiap akses atau unduhan dicatat di `audit_logs`.
9. **Penutupan P1:** Rekap SMD disimpan agregat tanpa identitas rumah tangga. Dokumen MMD (termasuk daftar hadir) disimpan di Brankas Arsip Terpadu dengan *Document Scope*. Payload ke `e-PKP` hanya berisi status. Koreksi memakai tabel revisi append-only.
10. **Pengujian Tambahan Wajib (`go test -race ./...`):** keempat kuadran beserta kasus batas (sama dengan target, tren tetap, bulan pertama, sasaran di bawah minimal); profil target musiman; sasaran "Belum terpetakan"; definisi *drop-out* ANC berdasarkan usia kehamilan; kader tidak menerima data sensitif; indikator sensitif tidak tampil di level Posyandu; kuadran resmi dari *snapshot*; keluaran tabel ringkasan sama dengan perhitungan langsung; payload `e-PKP` tanpa isi dokumen; dan revisi SMD/MMD tidak menimpa versi lama.


---

## 12. Addendum Data Puskesmas, Katalog Indikator, Modul Lansia, & Batas Integrasi (v3.8)

> Bagian ini ditambahkan tanpa mengubah aturan Bagian 1–11.

1. **Data Puskesmas & Wilayah Kerja:** Simpan Puskesmas, kemampuan pelayanan, karakteristik wilayah kerja, dan pemetaan desa ke Puskesmas pada tabel berversi (`effective_from`/`effective_to`). Kode KMK dan koordinat berasal dari seed berversi (`goose`), bukan ditulis tetap di kode. Kunci basis data memakai ID internal yang stabil, bukan nama atau *slug*. Perubahan hanya lewat `A-Dinkes` dan tercatat di `audit_logs`.
2. **Katalog Indikator & Internal API `e-PKP`:** Tabel `indicator_catalog` memuat `kode` (kode `e-PKP`), klaster, nama, definisi, cara hitung, target, satuan, sumber data, penanda opsional, dan versi. Kontrak API: `{indicator_code, facility_id, period, numerator, denominator, scope}`, hanya agregat non-identitas, *upsert* idempoten, dan penyamaran angka kecil sesuai Bagian 11 butir 7. RME tidak menghitung skor akhir PKP.
3. **Mesin Skor Lansia:** Letakkan aturan skor (IMT, tensi, GDS, kolesterol, lingkar perut, SKILAS, Barthel, IADL, SARC-CalF, RAPUH, Mini-Cog, AD8, GDS-4/GDS-15, MNA-SF, SPPB) pada paket Go tersendiri yang deterministik. Ambang batas dibaca dari tabel berversi. Skor memakai bilangan bulat atau desimal presisi, bukan `float`. Dilarang menghitung skor di sisi peramban.
4. **Batas `e-BLUD`:** Endpoint Internal API ke `e-BLUD` hanya mengembalikan agregat finansial (jumlah per Puskesmas, tanggal, shift, jenis penerimaan). Dilarang menyertakan `patient_id`, nama, NIK, diagnosis, atau pemakaian obat.
5. **Berkas Basis Data di Git:** Dilarang meng-*commit* berkas basis data (`*.db`, `*.sqlite`, `*.sqlite3`, dump `*.sql.gz`/`*.dump`) walau berisi data uji. Pastikan pola tersebut ada di `.gitignore`.
6. **Pengujian Tambahan Wajib (`go test -race ./...`):** batas tiap instrumen lansia (nilai di bawah, tepat di, dan di atas ambang) dengan *golden test* terhadap nilai acuan web lansia; payload `e-BLUD` tanpa identitas pasien; pemetaan wilayah kerja satu desa tepat satu Puskesmas pada tanggal tertentu; dan impor katalog indikator `e-PKP` menolak kode ganda.

---

## 13. Addendum Labkesmas Tingkat 1 (Puskesmas) & Tingkat 2 (Labkesda) (v3.9)

> Bagian ini ditambahkan tanpa mengubah aturan Bagian 1–12. Rincian dan daftar pemeriksaan: `docs/catatan-labkesmas.md`.

1. **Dasar:** KMK HK.01.07/MENKES/1801/2024 (Standar Labkesmas). Tingkat 1 = lab Puskesmas, menjalankan fungsi 1–5 (spesimen klinik, pengujian sampel, surveilans berbasis lab, pengelolaan data lab, komunikasi). Tingkat 2 = Labkesda kabupaten, fungsi 1–8 (ditambah penguatan SDM, logistik khusus lab, penjaminan mutu).
2. **Katalog Berjenjang:** Katalog pemeriksaan berversi wajib memuat kolom tingkat. Di RME Puskesmas, pemeriksaan tingkat 2 hanya dapat dirujuk ke Labkesda, tidak diisi hasilnya. Isi katalog mengikuti daftar KMK 1801/2024 apa adanya (tidak dikurangi dan tidak ditambah); pemeriksaan yang alatnya belum ada di suatu Puskesmas tetap tercantum karena akan dilengkapi bertahap.
3. **Sampel Lingkungan & Vektor:** Pengujian Sanitarian Kit (air minum, udara dalam ruang, pangan, vektor) dicatat di modul kegiatan lapangan Klaster 4 tanpa data pasien (identitas = lokasi + petugas). Hasil skrining yang tidak memenuhi syarat menampilkan saran rujuk uji ke Labkesda.
4. **Hasil Sensitif:** Anti-HIV, HIV-sifilis, TPHA, VDRL/RPR, HBsAg, anti-HCV, dan NAPZA wajib ditahan dari verifikasi QR publik, Portal Pasien (Pasal 33 UU PDP), dan pemilahan level Posyandu.
5. **Validasi:** Hasil klinik divalidasi penanggung jawab lab yang kompeten dengan PIN; hasil lingkungan oleh tenaga kesling/vektor yang kompeten.

---

## 14. Addendum Kredensial Bridging Milik Puskesmas (v3.10)

> Bagian ini ditambahkan tanpa menghapus Bagian 1–13. Butir 1 di bawah **menggantikan** ketentuan Bagian 7 butir 1 kalimat pertama untuk kredensial BPJS (PCare/Antrol/VCLAIM), SATUSEHAT, dan SISRUTE (keputusan Zali, Desember 2026).

1. **Pemilik & Pengisi:** Akun bridging PCare/Antrol/VCLAIM, SATUSEHAT (Organization ID, client ID/secret), dan SISRUTE adalah milik **masing-masing Puskesmas**, karena terkait akun admin Puskesmas di aplikasi tersebut. Kredensial diisi dan diperbarui oleh **`admin_puskesmas`** di halaman Admin Puskesmas, hanya untuk `facility_id` dari session. Kredensial yang berlaku satu kabupaten (mis. PKS Dukcapil) tetap di `A-Dinkes`.
2. **Pengamanan:** Halaman kredensial mewajibkan TOTP (AGENTS 3.7). Rahasia disimpan terenkripsi `AES-256-GCM` (Bagian 7 butir 3), tidak pernah ditampilkan ulang setelah disimpan (hanya "tersimpan, diubah <tanggal> oleh <nama>"), tidak masuk log, dan setiap simpan/ubah/uji koneksi dicatat ke `audit_logs`. Peran klinis (`dokter`, `perawat`, `bidan`, dll.) tidak melihat menu ini.
3. **Batas Pandang Dinkes:** `A-Dinkes` hanya melihat **status** per Puskesmas (terisi/kosong, uji koneksi terakhir berhasil/gagal, kedaluwarsa) di Panel Sync Monitoring, tanpa membaca atau mengubah isi rahasia. `superadmin_it` boleh menonaktifkan kredensial yang bocor (darurat, wajib TOTP + alasan + audit), bukan menggantinya.
4. **Zero Config Nakes tetap berlaku:** nakes tidak mengisi kredensial dan tidak menjalankan sinkronisasi manual; pengiriman tetap lewat Outbox (Bagian 2).
