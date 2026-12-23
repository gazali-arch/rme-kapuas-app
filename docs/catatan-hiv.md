# Catatan Konseling dan Tes HIV serta IMS

Sumber:
- Playbook SATUSEHAT Modul HIV v1.0 (repo referensi `satusehat/interoperabilitas/playbook-modul-hiv-v1-0.pdf`). Dipakai Lampiran 3–10 dan tabel kesimpulan hasil R1, R2, R3 (halaman 58–59).
- Postman SATUSEHAT 36, Use Case HIV, untuk kode hasil rapid, sifilis, dan kesimpulan.

## Letak di aplikasi

Bagian **Konseling dan tes HIV serta IMS** ada di layar pemeriksaan, sesudah bagian TB. Bagian ini terbuka otomatis bila sudah ada isian HIV. Isian disimpan sebagai bagian `hiv` dengan awalan `hiv_`.

| Bagian | Isian |
| --- | --- |
| Kajian faktor risiko dan tanda klinis | Alasan pemeriksaan, status hamil dan trimester (perempuan), kelompok populasi, 6 faktor risiko (ya/tidak), keluhan IMS, penyakit terkait, tanda klinis IMS, pemeriksaan fisik |
| Pemeriksaan penunjang (rapid) | Jenis pemeriksaan (rapid diagnostik atau combo HIV dan sifilis), spesimen, R1, R1 ulang (bila R1 invalid), R2, R1 ulang konfirmasi (bila R2 non reaktif), R3, sifilis rapid/TPHA, RPR, titer RPR, VDRL |

## Kesimpulan otomatis

Kesimpulan mengikuti tabel playbook:

| R1 | R2 | R3 / R1 ulang | Kesimpulan |
| --- | --- | --- | --- |
| Reaktif | Reaktif | R3 reaktif | Positif |
| Reaktif | Reaktif | R3 non reaktif | Inkonklusif |
| Reaktif | Non reaktif | R1 ulang reaktif | Inkonklusif |
| Reaktif | Non reaktif | R1 ulang non reaktif | Negatif |
| Non reaktif | – | – | Negatif |

R1 invalid diulang, dan hasil ulangnya menggantikan R1 (skenario Postman "R1 Invalid + R1 Non Reaktif"). Kesimpulan dibiarkan kosong bila:
- hasil belum lengkap;
- R2 atau R3 invalid, karena kasus ini tidak ada di tabel dan ditetapkan petugas.

## Perilaku

- **Galat di bawah kolom:**
  - kelompok populasi yang tidak berlaku untuk jenis kelamin pasien (catatan Lampiran 4: laki-laki bukan ibu hamil atau WPS; perempuan bukan LSL atau waria);
  - laki-laki berstatus hamil;
  - trimester tanpa status hamil;
  - tes lanjutan yang tidak sesuai alur (misalnya R2 sesudah R1 non reaktif);
  - titer RPR bukan bentuk 1:n.
- **Peringatan lunak saat Selesaikan pemeriksaan** (hanya bila bagian HIV diisi):
  - kelompok populasi atau status hamil belum diisi;
  - jenis pemeriksaan belum dipilih;
  - hasil belum dapat disimpulkan;
  - kesimpulan positif: konseling pasca tes langsung dan rujuk ke layanan PDP;
  - kesimpulan inkonklusif: tes ulang sesuai PNPK HIV.

## Data sensitif

Akses bagian HIV dibatasi: hanya dokter pemeriksa kunjungan atau petugas Poli TB (lihat `docs/catatan-akses-hiv.md`).

Isian `hiv_*` hanya dibaca layar pemeriksaan, yang hanya terbuka untuk peran pemeriksa. Isian ini tidak dibaca oleh:
- rekam medis ringkas;
- layar dan daftar kader Posyandu;
- portal pasien;
- verifikasi QR publik;
- Surat Rujukan;
- pengingat WhatsApp.

Uji `cmd/server/hiv_test.go` memastikan rekam medis ringkas tidak memuat hasil HIV.

## Perlu konfirmasi

- **Belum dibuat:**
  - pemeriksaan PCR DNA/EID dan viral load (dikerjakan laboratorium rujukan);
  - episode perawatan HIV (EpisodeOfCare) dan nomor surveilans dari SATUSEHAT;
  - layanan PDP/ARV;
  - pelaporan SIHA;
  - daftar pasien HIV.
- **Daftar pasien HIV, bila nanti dibuat, perlu keputusan siapa yang boleh membuka.** Usulan: konselor atau pengelola program dengan audit setiap akses, seperti daftar TB. Ekspor SPM HIV wajib memakai penyamaran (AGENTS 3.2).
- **Pilihan "Tidak ada" dan "Lainnya"** pada keluhan dan tanda klinis tidak dibuat karena tidak berkode. Keduanya cukup dikosongkan.
- **Hubungan dengan isian status HIV di bagian TB (`tb_hiv`).** Keduanya belum disatukan.
- **Isian tes HIV pada ANC.** Saat ini ANC hanya mencatat status "dilakukan". Perlu keputusan apakah ANC memakai bagian ini.
