# Peta Jalan Fitur Ditunda & Fitur Dibekukan (Selaras Audit `a53e2cd`)

**Prinsip Utama:** Target paling krusial dalam 12 bulan pertama adalah **menggantikan RME vendor lama di 26 Puskesmas dengan nol gangguan layanan klinis, jalur PostgreSQL stabil di produksi, bridging BPJS/SATUSEHAT >= 98%, dan arsip 25 tahun aman**.

Berdasarkan hasil audit progres kode aktual (`rme-kapuas-app` commit `a53e2cd`), fitur non-kritis dibagi menjadi **2 kategori**:
1. **Sudah Terlanjur Matang -> BEKUKAN (Jangan Dibuang, Jangan Ditambah Dulu)**
2. **Masih 0–40% -> TUNDA PENUH KE FASE 2**

---

## Bagian 1 — Fitur yang Sudah Terbangun Cukup Jauh (BEKUKAN, Jangan Dibuang)

> **Catatan Pembaruan (Keputusan Zali):**
> 1. **Peta SVG QGIS 2 Tingkat (`cmd/geoprep` & `static/maps/`, ~60%)** resmi **naik ke Fase 1** sebagai fitur unggulan (Portal Publik 17 kecamatan -> *drill-down* 26 Puskesmas/Pustu + Mode Choropleth internal `A-Dinkes`).
> 2. **12 Indikator SPM (`dinkes/spm`, ~35–40%)** resmi **naik ke Fase 1** sebagai rapor wajib Kabupaten (Dashboard + daftar **By Name By Address / BNBA** di Puskesmas & `A-Dinkes` sesuai kewenangan bidang + ekspor bukti validasi ter-masking untuk Inspektorat/e-SPM).

| Fitur | Progres Aktual | Keputusan Praktis |
|---|---|---|
| **Brankas Arsip (`brankas_dokumen`)** | **~85%** (sudah PostgreSQL, unggah/unduh/batal) | **Pertahankan** khusus untuk arsip `laporan_terkunci` & arsip resmi Dinkes. Jangan tambah fitur baru (seperti brankas foto lokmin) di Fase 1. |
| **TV Ruang Tunggu (`/rme/loket/tv`)** | **~70%** (polling 10 dtk, poli sensitif disamarkan) | **Pertahankan apa adanya** sebagai fitur opsional bagi Puskesmas yang sudah punya TV. Jangan habiskan waktu uji perangkat keras/TTS sebelum Go-Live inti selesai. |
| **Paket Inti `kinerja` (e-Kinerja Mandiri)** | **~35–40%** (logika inti sudah ada, rute belum dibuka) | **Biarkan paket intinya di repo (bekukan).** Tunda pembukaan rute UI & ekspor e-Kinerja Mandiri sampai setelah Fase 1 stabil. |

---

## Bagian 2 — 13 Fitur yang Layak Ditunda Penuh ke Fase 2 (Masih 0–10% atau Ketergantungan Luar Tinggi)

### Kelompok A — Perangkat Keras & Otomasi Lapangan

| No | Fitur | Progres Aktual | Pengganti Sementara di Fase 1 | Syarat Skema DB di Fase 1 |
|---:|---|---|---|---|
| **1** | **Alat Kesehatan IoT (Timbangan/Tensimeter/Oximeter Bluetooth)** | 0% | Input manual cepat di form TTV / Antropometri + validasi rentang nilai wajar. | Siapkan kolom opsional `measurement_source` (`manual`/`iot`). |
| **2** | **Anjungan Kiosk Mandiri (`/kiosk-mandiri` + `--kiosk-printing`)** | ~5% | Pendaftaran via Loket Puskesmas + cetak struk antrean thermal sederhana. | Pastikan service antrean & pendaftaran rapi agar Kiosk tinggal memanggil service yang sama nanti. |
| **3** | **Pen-Pad / Tanda Tangan Layar Sentuh Pasien (SVG/PNG)** | Belum | Cetak PDF *Informed Consent* / Penolakan dari Typst -> tanda tangan basah di kertas. | Siapkan kolom opsional `consent_method` (`paper`/`digital`). |
| **4** | **Mini Edge Server Lokal PC (`modernc.org/sqlite`)** | 0% | Gunakan PWA `IndexedDB` (`e-Pustu`/`e-Posyandu`), Impor Excel *Dry-Run*, Input Susulan, & *Downtime PDF Pack*. | Wajibkan `client_mutation_id` (UUID idempoten) pada seluruh transaksi offline. |

### Kelompok B — Portal Warga, Notifikasi, & Peta Mikro

| No | Fitur | Progres Aktual | Pengganti Sementara di Fase 1 | Syarat Skema DB di Fase 1 |
|---:|---|---|---|---|
| **5** | **Portal Pasien Mandiri (Buku KIA & Buku Lansia Digital 3-Faktor)** | ~0–5% | Cetak ringkasan kunjungan / Buku KIA & Lansia fisik atau pasien memakai *SATUSEHAT Mobile*. | Jaga data KIA/Lansia tetap terstruktur agar nanti Portal tinggal membaca *view* DB *read-only*. |
| **6** | **WhatsApp Notifikasi Otomatis (*Quiet Hours* & Guardrail)** | ~0–5% | Pengingat jadwal kontrol tertulis pada tiket/resume pulang pasien. | **Kumpulkan `wa_opt_in` & nomor HP aktif di loket sejak Fase 1** (default `false`). |
| **7** | **Peta Rumah Kader (GPS) & PWS Penuh Level Posyandu** | 0% GPS / ~40% Posyandu | Jalankan dulu PWS KIA 1–4 & SIP sampai level Desa & Puskesmas (cukup untuk pelaporan wajib bulanan). | Pertahankan `posyandu_id` pada pencatatan `e-Posyandu` & kode desa Kemendagri pada profil pasien. |
| **8** | **Tab Leaflet Peta Jalan & 4 Tab Transparansi Publik Lintas Aplikasi** | 0% | Gunakan **Peta SVG QGIS 2 Tingkat (Fase 1)** + *Slide-Over Drawer* profil & jadwal 26 Puskesmas + link Google Maps gratis + Cek QR. | Pertahankan koordinat Puskesmas/Desa di tabel master wilayah. |
| **9** | **Portal Pelaporan Fasyankes Swasta** | 0% | Ikuti alur pelaporan rutin Dinkes yang sedang berjalan. | Pastikan tabel `facilities` mendukung tipe `faskes_swasta`. |

### Kelompok C — Integrasi Lintas Instansi & Birokrasi Panjang

| No | Fitur | Progres Aktual | Pengganti Sementara di Fase 1 | Syarat Skema DB di Fase 1 |
|---:|---|---|---|---|
| **10** | **Bridging SIMRS Khanza RSUD (*Khanza Bridge*)** | 0% | Rujukan memakai PCare / SISRUTE + PDF surat rujukan ber-QR. | Simpan nomor rujukan & kode FKRTL tujuan secara terstruktur. |
| **11** | **SATUSEHAT–SIAK / 3-in-1 Disdukcapil** | 0% | Cetak SKL PDF ber-QR dari Typst (sudah ada templatnya). | Wajib tolak nama bayi draf `By. Ny.` & simpan NIK ibu pada data kelahiran. |
| **12** | **QRIS Dinamis SNAP BI Bank Kalteng & TTE BSrE** | Simulasi | **QRIS Statis Bank Kalteng** (konfirmasi kasir) + **PIN 6 digit + QR Verifikasi 2-Lapis** (permanen di DB). | Abstraksikan interface *payment* & *signature* di Go agar mudah ditukar di Fase 2. |
| **13** | **SSO Portal Satu Pintu & Program Lanjutan (SSL-SMILE/SITB/SIHA/SIMKESWA/SISMAL/DICOM)** | 0% | Internal REST API agregat ke `e-PKP`/`e-BLUD` + ekspor Excel format standar program. | Gunakan kunci nasional seragam (Kode Fasyankes 10 digit, NIK, Kemendagri, ICD-10, KFA, LOINC). |

---

## Urutan Eksekusi Pasca Go-Live 26 Puskesmas Stabil (Gelombang Fase 2)

1. **Gelombang 2A (Bulan 13–15):** Pelengkapan e-Kinerja Mandiri, PWS 4 Kuadran level Posyandu, Tab Leaflet OSM + 4 Tab Transparansi Lintas Aplikasi, & uji lapangan TV Ruang Tunggu yang sudah 70% jadi.
2. **Gelombang 2B (Bulan 16–18):** QRIS Dinamis Bank Kalteng, TTE BSrE, Kiosk Mandiri (dimulai 2–3 Puskesmas perkotaan ramai), & Portal Pasien KIA/Lansia.
3. **Gelombang 2C (Bulan 19–24):** *Khanza Bridge* (RSUD), SATUSEHAT–SIAK 3-in-1, WhatsApp Notifikasi *Quiet Hours*, SSO Portal Satu Pintu, & uji terbatas Alkes Bluetooth SIG GATT.
