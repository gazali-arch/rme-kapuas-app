# Terjemahan Pedoman Kerja Pustu ke Aplikasi (rencana)

Sumber: *Pedoman Kerja Puskesmas Pembantu dan Puskesmas Pembantu Desa*, Kemenkes 2024 (repo referensi
`juknis/ilp/pustu-puskesmas-pembantu.pdf`, 415 halaman; nomor halaman di bawah = halaman PDF), KMK
HK.01.07/MENKES/84/2026 (Juknis CKG), dan koleksi Postman SATUSEHAT. Dokumen ini memetakan isi pedoman ke fitur aplikasi
dan menandai yang sudah ada, yang belum, dan yang perlu konfirmasi. Status modul Pustu saat ini: `catatan-pustu.md`.

## 1. Peran Pustu menurut pedoman

Pustu adalah jaringan Puskesmas yang **permanen di desa** dan menjadi Unit Pelayanan Kesehatan Desa/Kelurahan (UPKD/K)
(hal. 22–24). Dua fungsi:

1. **Paket layanan terstandar sesuai siklus hidup**: edukasi, skrining dan imunisasi, laboratorium dengan PoCT,
   pengobatan terbatas standar Pustu, kunjungan rumah.
2. **Menggerakkan partisipasi masyarakat**: Pemantauan Wilayah Setempat (PWS), perencanaan desa (SMD/MMD), dan
   manajemen kader Posyandu.

Tenaga: minimal 1 perawat + 1 bidan (SK Kepala Puskesmas) dan 2 kader Pustu (ditunjuk Kepala Desa, SK Kepala
Puskesmas) (hal. 34). Tugas kader Pustu: membantu registrasi, mendampingi kunjungan rumah, menyiapkan rujukan,
mengompilasi laporan Posyandu, rapat evaluasi mingguan (hal. 35–36).

## 2. Alur layanan dalam gedung (hal. 38)

Pasien datang → **gawat darurat?** (ya: tangani sesuai kewenangan perawat/bidan, observasi, rujuk segera) →
registrasi → layanan **sesuai siklus hidup** (skrining, edukasi, PoCT bila perlu) → perlu penanganan lanjutan? (ya:
**rujuk** ke Puskesmas) → obat terbatas bila perlu → perlu pemantauan lanjutan? (ya: **daftarkan untuk pemantauan di
Posyandu/kunjungan rumah**) → pulang.

Arti untuk aplikasi: layar pemeriksaan Pustu dipilih menurut **kelompok siklus hidup**, bukan menurut poli. Setiap
kunjungan berakhir dengan salah satu: selesai, rujuk ke Puskesmas, atau pemantauan lanjutan (masuk daftar tindak
lanjut kader Posyandu).

## 3. Layanan per kelompok siklus hidup (hal. 25, Bab C)

| Kelompok | Layanan di Pustu menurut pedoman | Padanan di aplikasi |
|---|---|---|
| **Ibu hamil, bersalin, nifas** (C.1, hal. 39–113) | ANC terpadu **K2, K3, K4, K6** (K1 tetap dirujuk ke Puskesmas untuk pemeriksaan dokter, hal. 42); pemeriksaan fisik dan obstetrik, status gizi/LiLA, TTD, skrining pre-eklampsia, skrining TB, status T dan imunisasi tetanus, skrining kekerasan, temu wicara; nifas KF2–KF4 (payudara, kesehatan jiwa, komplikasi, vitamin A, **KB pasca salin/pasca keguguran**); kelas ibu hamil, kunjungan rumah, PMT ibu hamil KEK | Mode **KIA-KB** (baru). Sekarang hanya sub-layanan ANC/KB sederhana di Kunjungan Sehat |
| **Bayi, balita, anak prasekolah 0–71 bulan** (C.2, hal. 114–185) | Pelayanan neonatal esensial KN1–KN3 memakai **bagan MTBS bayi muda** (hal. 118), perawatan metode kanguru, pemantauan tumbuh kembang, konseling menyusui, SHK, imunisasi, vitamin A dan obat cacing, PMBA, skrining indra, anemia, TB, malaria (endemis), perilaku/autisme/GPPH, kekerasan; pengobatan standar Pustu; rujukan; kelas ibu balita | Mode **Bayi-Balita / MTBS** (baru). Sekarang: CKG balita (antropometri) dan imunisasi di Kunjungan Sehat |
| **Usia sekolah dan remaja 6–18 tahun** (C.3, hal. 186–216) | Status gizi dan obesitas, TTD remaja putri, imunisasi, skrining TB, malaria, anemia, hipertensi, diabetes, talasemia, indra, jiwa, kekerasan, merokok, kebugaran | CKG sekolah (sudah ada) + Kunjungan Sehat |
| **Dewasa 18–59 tahun** (C.4, hal. 217–) | Skrining obesitas, hipertensi, DM, jiwa, indra, kanker payudara dan leher rahim, risiko kanker paru, layak hamil, talasemia, kekerasan, TB, malaria; **pelayanan KB**, berhenti merokok, layanan inklusi disabilitas | Mode **PTM Dewasa** (baru) di atas CKG dewasa yang sudah ada |
| **Lanjut usia ≥ 60 tahun** (C.4) | Skrining sama dengan dewasa + **geriatri terpadu** (SKILAS, AKS), katarak, kebugaran; pemantauan kepatuhan obat penyakit kronis | Mode **Lansia** (baru); SKILAS dan AKS sudah ada di paket `internal/lansia` |
| **Semua kelompok** | **Pengobatan terbatas standar Pustu** (C.6) dan **lanjutan pengobatan** dari resep dokter Puskesmas | Kunjungan Sakit (SOAP) yang sudah ada |
| **Semua kelompok** | **Laboratorium PoCT** (C.5, hal. 346): Hb, glukosa, asam urat, kolesterol total, RDT malaria, anti-Salmonella, TPHA, HBsAg, anti-HCV, anti-HIV, HIV-sifilis, dengue IgG/IgM, NS1, leptospira, antigen SARS-CoV-2, rotavirus, tes kehamilan, golongan darah | **Belum.** Saat ini laboratorium sengaja disembunyikan di Pustu |
| **Semua kelompok** | **Kunjungan rumah khusus** (C.7, hal. 374–380) bersama kader | Belum di Pustu; kunjungan rumah kader ada di e-Posyandu |

**Tidak dilayani di Pustu** (dirujuk ke Puskesmas), sesuai arahan Zali dan isi pedoman:
- **Poli TB/paru** (penegakan diagnosis dan pengobatan awal TB). Yang tetap di Pustu: **skrining gejala TB** di semua
  kelompok dan **pemantauan minum obat TB** saat kunjungan rumah (hal. 375–376).
- **Poli gigi.** Pedoman tidak memuat layanan gigi di Pustu; karies gigi hanya disebut sebagai masalah kesehatan
  remaja (hal. 24). Catatan: Juknis CKG memuat pemeriksaan gigi dan periodontal dengan set pemeriksaan gigi, jadi
  butir gigi CKG yang dilakukan di Pustu perlu konfirmasi (lihat bagian 8).
- Lab di luar daftar PoCT (dirujuk sebagai spesimen ke Puskesmas/Labkesda).

**CKG di Pustu:** KMK 84/2026 menyatakan Puskesmas *dapat mendelegasikan CKG kepada Puskesmas Pembantu atau UPKD/K
lainnya sesuai alur ILP*. Mode CKG Pustu sudah ada.

## 4. Pengobatan terbatas dan farmasi (C.6, hal. 356–373)

- Obat dasar untuk ibu, anak, dewasa, lansia; alat kontrasepsi; perawatan luka; pertolongan pertama gawat darurat;
  bedah minor. Kasus lebih kompleks hanya dengan **pelimpahan wewenang mandat** yang ditetapkan Puskesmas.
- Penerimaan obat dari apoteker Puskesmas dengan pemeriksaan jenis, jumlah, mutu, ED; kartu stok; penyimpanan
  **FEFO/FIFO**; karantina obat rusak/kedaluwarsa. *Sudah ada:* sub-stok obat desa, kiriman dua langkah, FEFO.
- Farmasi klinis terbatas: pengkajian resep, PIO, konseling, pemantauan terapi, MESO. *Belum:* pencatatan efek samping
  obat (formulir MESO) dari Pustu.

## 5. Kunjungan rumah (C.7, hal. 374–380)

- Sasaran: tidak mengakses layanan (*missing services*), tidak patuh pengobatan (hipertensi, DM, TB, gangguan jiwa,
  HIV), punya tanda bahaya, atau rujuk balik dari Puskesmas. Layanan: edukasi, skrining, obat sementara, pemantauan
  minum obat, pendampingan rujukan ibu dan balita gawat.
- Kader Posyandu: satu kali per bulan per keluarga, checklist per kelompok sasaran (ibu hamil, nifas, bayi, balita,
  remaja, dewasa, lansia, TBC, malaria), langkah **SAJI** (Salam, Ajak bicara, Jelaskan, Ingatkan), rekap dan lapor ke
  Pustu **setiap minggu**.
- *Sudah ada:* kunjungan rumah kader dan daftar tindak lanjut di e-Posyandu. *Belum:* layar Pustu yang menerima rekap
  mingguan kunjungan rumah kader dan mencatat kunjungan rumah khusus oleh nakes Pustu.

## 6. Posyandu dan peran kader (Bab D, hal. 381–408)

- Pustu mengoordinasi Posyandu di RT/RW/dusun; Posyandu terintegrasi **seluruh siklus hidup**, buka setiap bulan
  (menggantikan Posyandu KIA, Posbindu PTM, Posyandu Lansia, Posyandu Remaja yang terpisah) (hal. 33).
- Pembagian peran kader (hal. 401–404): **penggerak** (sebelum, saat, sesudah hari buka), **penyuluh**, **pencatat dan
  pelapor** (plotting KMS, IMT dan status gizi, pemutakhiran sasaran, diagram **SKDN**), **pendamping** kunjungan rumah.
- **25 keterampilan dasar kader** dalam 5 kelompok (pengelolaan Posyandu, ibu hamil/menyusui, bayi-balita, usia
  sekolah-remaja, usia produktif-lansia), tingkat Purwa/Madya/Utama (hal. 405–408).
- Perencanaan desa: SMD dengan metode **USG** (Urgency, Seriousness, Growth, skala 1–5), MMD dipimpin Kepala Desa
  (hal. 386–395). *Sudah ada:* SMD/MMD di modul P1 Puskesmas.
- *Sudah ada di e-Posyandu:* 4 kelompok sasaran (balita, bumil, remaja, lansia), kunjungan rumah, mode tanpa sinyal,
  impor Excel. *Belum:* kelompok **dewasa/usia produktif** sebagai sasaran Posyandu sendiri, diagram SKDN, rekap
  Posyandu per desa untuk Pustu, catatan tingkat keterampilan kader.

## 7. Pencatatan, PWS, dan SATUSEHAT (hal. 409–415)

- Layanan dalam gedung Pustu dicatat di "SIMPUS versi mini" yang mengikuti interoperabilitas SATUSEHAT; layanan luar
  gedung lewat ASIK; kader lewat ASIK/WhatsApp. **Wilayah tanpa internet: pencatatan manual, dilaporkan minimal saat
  lokmin.** Arti untuk aplikasi: mode tanpa sinyal Pustu (tahap 3 di `catatan-pustu.md`) sesuai pedoman.
- PJ PWS di Pustu: input data, pantau PWS, umpan balik ke Posyandu/kader, tindak lanjut, paparan di lokmin.
  *Sudah ada:* ringkasan PWS sederhana per desa (bukan mesin PWS lengkap menurut AGENTS 11, lihat `catatan-pustu.md`). *Belum:* kuadran, target, dan capaian tahunan (ringkasan desa untuk nakes Pustu sudah ada) (desa
  penugasan saja).
- SATUSEHAT: koleksi Postman tidak punya alur khusus Pustu. Pustu dikirim sebagai **Location** di bawah Organization
  Puskesmas ("00. Membuat Struktur Organisasi dan Lokasi"), sedangkan isi layanan memakai use case yang sama dengan
  Puskesmas: 06 ANC, 08 PNC, 09 Neonatus, 12 MTBS Prioritas, 13 Imunisasi, 14 Gizi, 15 Tumbuh Kembang, 19 Skrining
  PTM, 42 Geriatri, 34 Tuberkulosis (skrining), 30 Rujukan.

## 8. Rencana bertahap

| Tahap | Isi | Catatan |
|---|---|---|
| 1 | Saat mendaftar di Pustu, pilih **layanan siklus hidup**: Pengobatan terbatas, CKG, KIA-KB (ANC K2–K6, nifas, KB), Bayi-Balita (neonatal, imunisasi, tumbuh kembang, MTBS), PTM Dewasa, Lansia. Hasil akhir kunjungan: selesai, rujuk ke Puskesmas, atau pemantauan lanjutan (masuk daftar tindak lanjut kader) | Kolom layanan baru pada kunjungan; laporan tetap memakai jenis Sakit/Sehat/CKG |
| 2 | Formulir per layanan: ANC terpadu (K2–K6, 10T), nifas KF2–KF4 + KB pasca salin, neonatal KN1–KN3 dan MTBS (bagan), PTM dewasa, lansia (SKILAS, AKS). **ANC, nifas, KB, neonatal, dan MTBS sudah dibuat**; PTM dewasa dan lansia menyusul | Satu tahap per formulir; mengikuti daftar tilik pedoman dan Postman 06/08/09/12/19/42 |
| 3 | Laboratorium **PoCT** di Pustu (18 pemeriksaan hal. 346), hasil sensitif ditahan sesuai `catatan-labkesmas.md` | **Sudah dibuat**, lihat `catatan-pustu.md` bagian Laboratorium PoCT |
| 4 | Kunjungan rumah khusus nakes Pustu + rekap mingguan kunjungan rumah kader + dasbor PWS desa | |
| 5 | Mode tanpa sinyal Pustu (PWA IndexedDB, `client_mutation_id`) | AGENTS 1, `catatan-pustu.md` tahap 3 |
| 6 | Posyandu: kelompok dewasa, SKDN, rekap per desa untuk Pustu, tingkat keterampilan kader | |

## Keputusan Zali (Desember 2026)

1. **K1 ANC boleh dicatat di Pustu**, dengan pengingat agar ibu dirujuk ke dokter Puskesmas untuk K1 lengkap.
2. **Butir gigi CKG dirujuk** ke Poli Gigi Puskesmas.
3. Ada **SK pelimpahan wewenang dari dokter** di tiap Puskesmas. Untuk aplikasi tidak perlu melampirkan berkasnya; yang
   dibutuhkan adalah **daftar obat dan tindakan** yang dilimpahkan (lihat perlu konfirmasi butir 1).
4. **Masih ada Polindes/Poskesdes yang menolong persalinan.** Keputusan lanjutan: layanan persalinan **dibuka di semua
   Pustu/UPKDK** (tidak per titik), dengan formulir yang sama dengan PONED yang sudah dibuat dari berkas unggahan Zali
   (partograf, catatan persalinan, kala IV, bayi baru lahir, SHK, Keterangan Lahir, KF1). **Sudah dibuat**, lihat
   `catatan-pustu.md` bagian Persalinan di titik layanan.
5. Klaim JKN non-kapitasi khusus pasien BPJS: tahap 1 ANC, PNC, KB (`catatan-klaim-jkn.md`).

## Perlu konfirmasi

1. Daftar tindakan (bukan obat) dalam pelimpahan wewenang, bila ada. Daftar obat sudah diberikan Zali (`catatan-pustu.md`).
