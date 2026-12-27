# Daftar Keputusan yang Dapat Ditetapkan Langsung Tanpa Rapat Dinkes

**Dokumen Sumber:** `daftar-keputusan.md` (47 butir, 18 Desember 2026)  
**Tujuan:** Memisahkan **21 butir** yang aman diputuskan langsung oleh Product Owner / Lead Developer (bersifat standar keamanan, higienitas arsitektur, atau sudah tertutup karena P1–P3 dipindah ke `e-PKP`), agar rapat Dinkes nanti cukup membahas **butir kebijakan klinis/hukum yang esensial saja**.

---

## Bagian 1 — 21 Butir Siap Ditetapkan Langsung (Tanpa Rapat)

| No | Butir Diskusi | Keputusan yang Ditetapkan | Alasan & Tindak Lanjut Teknis |
|---:|---|---|---|
| **14** | Foto dan daftar hadir lokmin P2 | **Selesai & Pindah ke `e-PKP`** (tautan HTTPS opsional, tanpa brankas per Puskesmas) | Modul P1–P3 dipindahkan ke `e-PKP`. Hapus fitur lokmin dari repo RME; di `e-PKP` wajib validasi skema `https://` & larangan link publik untuk daftar hadir. |
| **15** | Rentang nilai prioritas USG (1–5) & 3H1P (1–10) | **Pindah ke `e-PKP`** (tidak lagi relevan di repo RME) | Siklus P1 dipindah ke `e-PKP`. Hapus tabel/logika USG & 3H1P dari RME. |
| **23** | Hak membuat versi konfigurasi & mencatat uji restore di `A-Dinkes` | **Konfigurasi:** bidang perencanaan/program + admin. **Uji restore:** admin/IT saja | Sesuai *separation of duties*; sudah sebagian terpasang di `#265`. |
| **27** | Format pseudonim SPM & pemisahan kunci | **Gunakan 48 bit (`SPM-<IND>-v1-<12 hex>`) + kunci terpisah `SPM_PSEUDONYM_KEY`** | 24 bit terlalu rentan tabrakan & *brute-force*; pemisahan kunci dari `SESSION_KEY` wajib demi keamanan kriptografi & rotasi tahunan. |
| **28** | Produksi fail-closed `APP_TOTP=wajib`, counter salah per akun, cabut sesi saat ganti bidang & max lifetime | **Setuju semua** | Standar keamanan produksi wajib. Pastikan skenario *bootstrap* `superadmin_it` & pemulihan lulus uji di staging terlebih dahulu. |
| **29** | Pemasangan/reset TOTP pertama | **Kode sekali pakai dari Tim IT** (TTL 15–30 menit + verifikasi dua jalur via Kapus/video call) | Realistis secara geografis untuk 26 Puskesmas termasuk wilayah terpencil Kapuas tanpa mengorbankan verifikasi identitas. |
| **30** | Kata sandi demo & PIN di halaman login staging | **Matikan secara default.** Hanya boleh tampil lewat flag eksplisit di intranet tertutup; **dilarang data pasien nyata di staging** | Mencegah kebocoran akses jika staging dapat dijangkau dari luar jaringan kantor. |
| **31** | Jejak audit fail-closed, layar jejak Dinkes, & `facility_id` non-cookie | **Setuju semua** | Menutup celah *log spoofing* dan memastikan tidak ada baca/ekspor BNBA tanpa jejak audit. Dampingi dengan alert otomatis partisi `audit_logs`. |
| **32** | Pemeriksaan `Origin`/`Sec-Fetch-Site` untuk semua POST | **Setuju (middleware umum browser/HTMX)** | Pertahanan CSRF modern di atas `SameSite=Strict`. Endpoint Internal API/webhook non-browser menggunakan autentikasi token/HMAC tersendiri. |
| **33** | Brankas: pembatalan berkas kategori `umum` | **Hanya pengunggah asli atau admin** | Menjaga integritas berkas lintas staf; wajib *soft-void* + alasan + audit log. |
| **34** | Kunjungan rumah peran non-klinis ("pantau minum obat" & Desa/Tempat) | **Pertahankan penyamaran semua alasan "pantau minum obat"; tampilkan maksimal tingkat Desa** (sembunyikan nama tempat/RT/RW spesifik) | Mencegah *inference attack* (tebak penyakit TB/HIV dari kolom yang disamarkan) sekaligus melindungi alamat persis warga. |
| **35** | Konsolidasi fungsi `aman()` anti Formula Injection Excel/CSV | **Satukan menjadi 1 fungsi bersama di paket `internal/platform`** | Menutup celah formula injection (`=`, `+`, `-`, `@`, LF, spasi awal) secara seragam di `laporan`, `kinerja`, `apotek`, dan modul ekspor lainnya. |
| **38** | Brankas: admin membatalkan semua kategori vs `laporan_terkunci` | **Tetap seperti sekarang (hanya `laporan_terkunci`)** sampai ada kebutuhan operasional nyata | Mengurangi risiko pembatalan sepihak atas arsip unit lain. |
| **39** | Umur sesi maks 12 jam vs shift 24 jam IGD/Ranap | **Buat configurable via env (bawaan 12 jam, batas atas 24 jam)** | Melindungi alur kerja shift jaga 24 jam IGD/PONED tanpa melonggarkan *idle timeout* 30 menit. |
| **40** | Pengecualian POST lintas-origin | **Tidak ada pengecualian** | Tidak ada kebutuhan lintas-origin saat ini; SSO Fase 2 dirancang memakai OAuth2/OIDC redirect, bukan cookie POST lintas-origin. |
| **41** | Pembatalan berkas Brankas lama (pra-migrasi 00051) tanpa ID pengunggah | **Batasi hanya untuk admin** | Menutup celah kecocokan nama tampil yang tidak unik antar pegawai. |
| **43** | Kebocoran teks bebas `Pulang.Kondisi`/`Pulang.Kontrol` ke `dischargeDisposition.text` SATUSEHAT | **Setuju ubah:** kosongkan (atau isi teks generik baku) untuk kunjungan dengan diagnosis yang ditahan | Menutup kebocoran data sensitif lewat teks bebas dokter di payload SATUSEHAT. |
| **44** | Migrasi 0053: batasi `UPDATE` peran aplikasi pada `totp_kode_pasang` | **Setuju** (hanya kolom `dipakai_at` & `gagal_hitung` + uji `peran_app.sql`) | Prinsip *least privilege* database dengan risiko minimal. |
| **45** | Tombol buka-kunci TOTP oleh admin | **Tunda** (pemulihan tetap lewat Tim IT) | Mencegah penambahan permukaan serangan lokal selama belum ada kejadian nyata. |
| **46** | Sembunyikan tab "Jejak" di `web.Base` untuk non-admin & GFK | **Setuju** | Kerapian UX; pemeriksaan otorisasi `403` di server tetap dipertahankan. |
| **47** | Error `gitleaks` 8 detik di CI repo referensi | **Tindakan teknis murni:** tempel log langkah merah dari tab Actions lalu perbaiki konfigurasi CI | Kemungkinan besar terkait `GITLEAKS_LICENSE` (org repo), `fetch-depth: 1`, atau aturan `.gitleaks.toml` pasca PR #43—tidak butuh rapat Dinkes. |

---

## Bagian 2 — Ringkasan Sisa Butir yang Masih Butuh Pengesahan / Pihak Luar

Dengan menetapkan 21 butir di atas sekarang, agenda rapat Dinkes menyusut drastis menjadi **2 kelompok ringkas**:

### A. Butuh Pengesahan Kebijakan / Klinis di Rapat Dinkes (16 Butir)
- **Prioritas Buka Pekerjaan (2 butir):** `#1` (Penetapan 1 Puskesmas percontohan & akun sandbox SATUSEHAT), `#2` (Pilih 3 modul klinis awal: Rajal/KIA/TB vs Gigi/Gizi/TB).
- **Klinis & Surveilans (7 butir):** `#4` (Aturan alert SKDR & konfirmasi fase malaria Kapuas), `#6` (SATUSEHAT: tanpa NIK, diagnosis sensitif HIV/TB/Jiwa, dokter penyetuju terminologi, peta 8->28 lokasi), `#7` (Daftar 10–20 penyakit konsil & dokter pemeriksa), `#18` (Jangka kunjungan rumah 60 hari vs per program), `#25` (Daftar kode ODGJ berat & HIV tambahan), `#36` (Penerapan `F20-29#` di LB-1 mulai periode berjalan), `#37` (Pemisahan kode SPM `F20-29` vs kode penyamaran privasi `F30.2`/`F06.x`).
- **Privasi, Hukum, & Keuangan (7 butir):** `#3` & `#42` (Ambang penyamaran `< 5` khusus publik/eksternal vs angka asli pada laporan internal PMK 31/2019), `#5` (Peta rumah GPS kader — *bisa ditunda ke Fase 2*), `#11` & `#12` (Setoran retribusi & konsultasi dokter Labkesda), `#13` (Penetapan 1 set target PWS kabupaten), `#20` (Kewenangan Kirim Ulang SATUSEHAT), `#24` & `#26` (SK bidang akses BNBA sensitif Dinkes & persetujuan *four-eyes* ekspor bukti SPM — **prioritas Fase 1** karena Rapor 12 SPM + BNBA aktif di Fase 1).

### B. Cukup Kirim Surat / Permintaan Data ke Pihak Luar (8 Butir)
- `#8` Nilai rujukan 16 pemeriksaan awal ke **PJ Labkesda**.
- `#9` & `#22` Dokumen API **PCare vs Antrol FKTP** (pisah kredensial, konfirmasi VClaim bukan FKTP) & PDF asli tarif klaim ke **BPJS Cabang**.
- `#10` Status izin distribusi deck SATUSEHAT Klaim & kebutuhan Leaflet *(tidak mendesak / Fase 2)*.
- `#16` & `#17` Salinan **Perda PDRD / Perbup BLUD** (tarif Pustu) & **SK Pelimpahan Wewenang Pustu** ke **Subbag Hukum / Yankes**.
- `#19` Daftar **IP statis kantor & VPN resmi** `A-Dinkes` ke **Diskominfosantik**.
- `#21` Koordinasi izin referensi **SDKI/SLKI/SIKI** dengan **DPD PPNI Kab. Kapuas** (kepatuhan hak cipta).
