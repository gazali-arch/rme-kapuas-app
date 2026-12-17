# Catatan Labkesmas Tingkat 1 (Puskesmas) dan Tingkat 2 (Labkesda)

Panduan bagi pengembang dan agen AI saat membuat fitur laboratorium. Sumber di repo referensi:
KMK HK.01.07/MENKES/1801/2024 tentang Standar Laboratorium Kesehatan Masyarakat (Tabel 1 fungsi, Tabel 2 rincian
pemeriksaan, Tabel 3 tenaga) dan *policy brief* Labkesmas. Permenkes 24/2023 dan 25/2023 di referensi berupa hasil
pindai tanpa teks, sehingga yang dikutip di sini hanya dari KMK 1801/2024.

## 14 fungsi Labkesmas dan pembagian tingkat

| No | Fungsi | Tk 1 Puskesmas | Tk 2 Labkesda kab/kota |
|----|--------|:--:|:--:|
| 1 | Pemeriksaan spesimen klinik | ✓ | ✓ |
| 2 | Pengujian sampel (lingkungan, pangan, vektor) | ✓ | ✓ |
| 3 | Surveilans penyakit dan faktor risiko berbasis laboratorium, respon KLB/wabah/bencana | ✓ | ✓ |
| 4 | Pengelolaan dan analisis data laboratorium | ✓ | ✓ |
| 5 | Komunikasi dengan pemangku kepentingan | ✓ | ✓ |
| 6 | Penguatan kapasitas SDM | – | ✓ |
| 7 | Pengelolaan logistik khusus laboratorium | – | ✓ |
| 8 | Penjaminan mutu laboratorium | – | ✓ |
| 9–14 | Jejaring, kerja sama, biorepository, analisis masalah kesmas, teknologi tepat guna, rekomendasi kebijakan | – | – |

Tingkat 3 (provinsi) menjalankan fungsi 1–12, tingkat 4 (regional Kemenkes) 1–13, tingkat 5 (nasional) 1–14.
Labkesmas Puskesmas tetap punya penanggung jawab mutu (PMI, PME, manajemen risiko, biosafety, PPI, K3) walau fungsi 8
secara kelembagaan ada di tingkat 2.

## Tingkat 1: yang dikerjakan Lab Puskesmas

**Spesimen klinik (KMK 1801 Tabel 2 butir 1.a):**
- Hematologi: Hb (strip atau analyzer), hematokrit, eritrosit, indeks eritrosit, trombosit, leukosit (hitung dan
  jenis), LED, apus darah tepi (untuk rujukan).
- Kimia klinik: glukosa, SGOT, SGPT, asam urat, ureum, kreatinin, kolesterol total, HDL, LDL, trigliserida, HbA1c.
- Urinalisis (makroskopis, kimia strip, mikroskopis) dan feses rutin.
- Mikrobiologi, parasitologi, imunologi: BTA TB (mikroskopis atau TCM), BTA kusta, diplokokus Gram negatif,
  trikomonas, kandida, vaginosis bakterial, jamur, malaria, telur cacing, mikrofilaria, anti-Salmonella, TPHA,
  VDRL/RPR, HBsAg, anti-HCV, anti-HIV, HIV-sifilis, dengue IgG/IgM, leptospira, rotavirus, golongan darah, tes kehamilan.

**Sampel lingkungan dengan Sanitarian Kit (skrining; hasil tertentu ditindaklanjuti ke tingkat 2):**
- Air minum: suhu, TDS, kekeruhan, warna, bau, E. coli, pH, nitrat, nitrit, krom heksavalen, mangan, besi, sisa klor,
  fluorida, aluminium.
- Udara dalam ruang: PM10, PM2,5, suhu, kelembapan, ventilasi.
- Pangan: suhu, E. coli, boraks, formalin, metanil yellow, rhodamin B.
- Vektor dan binatang pembawa penyakit: ABJ, indeks habitat *Anopheles*/*Culex*, lalat dan kecoa (saat KLB), *success
  trap* tikus, pinjal (pes), keong (schistosomiasis), serta pengambilan dan rujukan sampel vektor.

**Tenaga minimal:** ATLM (ahli teknologi laboratorium medik) dan tenaga kesehatan lingkungan (sanitarian).
Pemeriksaan klinik divalidasi penanggung jawab yang kompeten (patologi klinik/mikrobiologi atau yang didelegasikan);
pengujian lingkungan oleh tenaga kesling/vektor yang kompeten.

## Tingkat 2: tambahan di Labkesda Kabupaten

- Spesimen klinik tambahan: retikulosit, bilirubin, ALP, protein total/albumin/globulin, elektrolit (Na, K, Cl),
  mikroalbumin, difteri, kultur *N. gonorrhoeae*, IgM HAV, NAPZA urin (morfin, metamfetamin, amfetamin, THC,
  benzodiazepin, kokain).
- Pengujian sampel dengan metode laboratorium (SNI/APHA): kualitas air, udara, pangan, air hemodialisis, biomarker,
  limbah cair, vektor.
- Fungsi 6–8: pelatihan SDM lab Puskesmas, logistik khusus lab (reagen, media, alat), dan penjaminan mutu (PME bagi lab
  Puskesmas, pembinaan PMI).
- Menerima rujukan spesimen dan sampel dari Puskesmas, mengirim rujukan ke tingkat 3 bila di luar kemampuan.

## Arti untuk aplikasi

| Kebutuhan | Tempat di aplikasi | Status |
|-----------|-------------------|--------|
| Worklist, hasil, validasi PJ spesimen klinik tingkat 1 | RME Puskesmas `/rme/lab` | Ada; katalog `data/klinis/lab-pemeriksaan.csv` 21 pemeriksaan (PoCT, kebanyakan RDT) |
| Rujukan spesimen Puskesmas → Labkesda | `/rme/lab/rujukan`, `/labkesda` (lihat `catatan-labkesda.md`) | Ada |
| Pengujian sampel lingkungan dan vektor tingkat 1 | Kegiatan lapangan Klaster 4 (AGENTS 11.6), bukan kunjungan pasien | Belum |
| Rujukan sampel lingkungan ke Labkesda | Workspace `e-Labkesmas` | Belum |
| Surveilans berbasis lab (fungsi 3) | Umpan hasil lab positif (malaria, dengue, TB, leptospira) ke peringatan dini A-Dinkes | Belum |
| Mutu (PMI/PME), logistik reagen, pelatihan (fungsi 6–8) | Workspace `e-Labkesmas` tingkat 2 | Belum |

Aturan saat menambah fitur:
1. Satu katalog pemeriksaan berversi dengan kolom tingkat (`1`/`2`), LOINC, satuan, nilai rujukan. Pemeriksaan
   tingkat 2 di Puskesmas hanya bisa **dirujuk**, tidak diisi hasilnya.
2. **Ikuti KMK 1801/2024 apa adanya:** daftar pemeriksaan dan fungsi tidak dikurangi dan tidak ditambah. Pemeriksaan
   yang alat atau tenaganya belum ada di suatu Puskesmas tetap tercantum, karena Puskesmas akan melengkapinya
   bertahap (arahan Zali, Desember 2026). Jangan membuat saklar "tersedia/tidak" per Puskesmas.
3. Hasil sensitif (anti-HIV, HIV-sifilis, TPHA, VDRL/RPR, HBsAg, anti-HCV, NAPZA) wajib ditahan dari verifikasi QR
   publik lapis kedua dan Portal Pasien (AGENTS 3.7, Pasal 33 UU PDP), dan tidak dipilah sampai level Posyandu.
4. Sampel lingkungan tidak memuat data pasien. Identitasnya lokasi (desa, titik sampel) dan petugas pengambil.
5. Hasil Sanitarian Kit adalah skrining; hasil tidak memenuhi syarat menampilkan saran rujuk uji ke Labkesda.
6. Labkesda Kapuas diperlakukan sebagai Labkesmas tingkat 2 (fungsi 1–8) sesuai panduan.

## Perlu konfirmasi

1. Format formulir pengambilan sampel lingkungan dan lembar hasil uji yang dipakai Kapuas.
2. Nilai ambang baku mutu air minum, udara, dan pangan (Permenkes kesehatan lingkungan) belum ada di referensi dalam
   bentuk teks; perlu salinan teks sebelum dibuat tabel ambang berversi.

## Pasien mandiri di Labkesda (Desember 2026)

Sumber: layanan dan tarif Labkesda Kapuas di situs resmi (`juknis/labkesmas/labkesda-kapuas-layanan-dan-tarif-klinik.md`
di repositori referensi). Persyaratan: KTP; surat rujukan dokter bila sebelumnya konsultasi (dokter pengirim boleh kosong,
keputusan Zali). Alur: daftar di loket, pilih pemeriksaan, bayar retribusi, ambil sampel, hasil.

Yang dibangun (`/labkesda/mandiri`): cari pasien (NIK atau nomor RM) atau daftar pasien baru dengan isian sama seperti Loket dan Pustu,
pilih pemeriksaan dari `data/tarif/tarif-labkesda.csv` (26 pemeriksaan, Perda 9/2025), terima retribusi tunai (kuitansi = kode spesimen),
ambil sampel, isi hasil, validasi PJ dengan PIN. Spesimen memakai tabel dan status yang sama dengan rujukan Puskesmas, ditandai `mandiri`.

Batasan dan keputusan:
- Tarif memakai daftar Labkesda (berbeda dari tarif Puskesmas pada beberapa pemeriksaan, mis. LDL Rp60.000 dan NAPZA Rp245.000).
  Pemeriksaan yang tidak ada dalam daftar Labkesda tidak ditawarkan.
- Hasil pasien mandiri diketik analis apa adanya (nilai dan satuan, maksimal 60 huruf). Nilai rujukan dan tanda abnormal
  tidak dihitung otomatis karena nilai rujukan alat Labkesda belum ada di referensi.
- Tanpa pemeriksaan dokter, resep, obat, dan klaim JKN. Alur dibuat untuk pasien umum yang membayar sendiri.
- HBsAg dan NAPZA ditandai sensitif: hasil diserahkan langsung dengan konseling.
- Situs menyebut hasil dikirim lewat WhatsApp dan tersedia cetak. Pengiriman WhatsApp dan cetak PDF hasil ber-QR belum ada.
- Pasien dari luar Kab. Kapuas belum bisa didaftarkan karena pilihan desa hanya desa Kapuas.

## Perlu konfirmasi (tambahan)

3. Pencatatan dan penyetoran retribusi Labkesda ke kas daerah (apakah mengikuti alur setoran Puskesmas atau berbeda).
4. Apakah "konsultasi dokter umum" pada prosedur situs menjadi layanan tercatat di aplikasi, atau cukup di luar aplikasi.
5. Nilai rujukan alat Labkesda per pemeriksaan, bila ingin tanda abnormal otomatis.
