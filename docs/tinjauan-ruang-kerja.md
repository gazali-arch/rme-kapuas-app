# Tinjauan kelengkapan Labkesmas/Labkesda, GFK, dan A-Dinkes (Desember 2026)

Tinjauan baca-saja terhadap kode, PRD, AGENTS, dan catatan. Butir "Perlu Zali" memerlukan berkas atau keputusan; butir
lain dapat dikerjakan tanpa data baru.

## Labkesda dan Labkesmas (KMK 1801/2024)

| Prioritas | Kekurangan | Perlu Zali? |
|---|---|---|
| Tinggi | Katalog `lab-pemeriksaan.csv` belum punya kolom `tingkat` (AGENTS 13.2) sehingga pemeriksaan tingkat 2 tidak dapat dikunci "hanya dirujuk" di Puskesmas | Struktur: tidak. Isi tiap baris dari teks KMK 1801 Tabel 2 |
| Tinggi | Isi katalog baru 21 pemeriksaan (RDT dan PoCT); belum ada hematologi lengkap, urinalisis, BTA, kimia darah, dan pemeriksaan tingkat 2 | Nilai rujukan, LOINC, dan tarif perlu keputusan |
| Sedang | Tes HTTP handler Labkesda (403 analis Puskesmas di Labkesda dan sebaliknya, validasi PIN); saat ini hanya tes Postgres | Tidak |
| Sedang | Audit `VIEW` pada daftar dan detail spesimen (A-Dinkes sudah mencatat) | Tidak |
| Sedang | PDF hasil Labkesda ber-QR (pola `hasil_lab.typ`) | Tidak |
| Sedang | Sampel lingkungan dan vektor (Sanitarian Kit), ambang baku mutu | Format formulir dan ambang dari Zali |
| Rendah | Peran PJ Laboratorium, notifikasi hasil kritis ke dokter, LIS, fungsi 6–8 | Keputusan |

Catatan: `catatan-labkesmas.md` masih menulis "7 pemeriksaan" padahal katalog sekarang 21; perlu disinkronkan saat katalog
dilengkapi. Umpan hasil lab positif ke A-Dinkes (surveilans berbasis lab) belum ada.

## GFK dan logistik

| Prioritas | Kekurangan | Perlu Zali? |
|---|---|---|
| Tinggi | Daftar obat dan stok awal GFK masih contoh (dari paket resep contoh); LPLPO dan SBBK baru bermakna dengan data asli | Daftar obat dan stok awal dari Dinkes |
| Sedang | SBBK hanya lembar cetak HTML; belum PDF ber-QR (Typst) | Tidak |
| Sedang | Koreksi atau pembatalan SBBK dan konfirmasi terima Puskesmas (tabel SBBK append-only) | Aturan bisnis |
| Sedang | Radar kritis dan kedaluwarsa 26 Puskesmas di GFK dan A-Dinkes (data ada di `apotek/peringatan.go`, belum diagregasi) | Tidak |
| Sedang | Audit `VIEW` untuk halaman GFK | Tidak |
| Sedang | SBBK langsung ke Pustu (PRD) versus lewat Apotek Puskesmas (kode); alur Kirim dan Setujui LPLPO | Keputusan |
| Rendah | SSL-SMILE (fase 2), e-Katalog (tidak ada di PRD atau AGENTS; konfirmasi apakah diperlukan) | Spesifikasi atau konfirmasi |

## A-Dinkes

| Prioritas | Kekurangan | Perlu Zali? |
|---|---|---|
| Tinggi | Pembatasan IP atau VPN untuk `/dinkes` (PRD); sekarang hanya TOTP | Daftar IP kantor atau VPN |
| Sedang | Tombol Kirim Ulang dan badge DLQ real-time di A-Dinkes (AGENTS 9.3); Kirim Ulang ditunda atas keputusan Zali | Keputusan Kirim Ulang |
| Sedang | Peran `superadmin_it` belum punya izin untuk menonaktifkan kredensial yang bocor (AGENTS 14.3) | Keputusan peran |
| Sedang | Radar kritis dan kedaluwarsa GFK dan 26 Puskesmas | Tidak |
| Sedang | Modul sasaran dan P1 belum memakai konfigurasi berversi (CBR, pengali) | Nilai dan SK Dinkes |
| Sedang | Ambang SKDR, 11 indikator SPM lain dan stunting, bank pertanyaan SMD, daftar indikator PWS | Nilai ambang, daftar indikator, sumber data |
| Rendah | Akun peninjau Inspektorat atau BPK, cakupan Admin A-Dinkes | Keputusan |
| Rendah | Tes untuk brankas, konfigurasi, dan buka kunci di folder `dinkes` | Tidak |

Status kredensial 26 Puskesmas (terisi atau kosong, tanpa isi rahasia) sudah tampil di layar Sinkron A-Dinkes.

## Lintas ruang kerja

Tidak ada umpan dari Labkesda ke A-Dinkes (surveilans lab) maupun dari GFK ke A-Dinkes (stok); keduanya dijanjikan PRD.
