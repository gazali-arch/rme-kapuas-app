# Catatan consent dan SATUSEHAT

Sumber:
- Permenkes 24 Tahun 2022 tentang Rekam Medis (repo referensi `regulasi/permenkes-24-tahun-2022-rekam-medis.pdf`, teks di `regulasi/teks/`). Pasal di bawah sudah dicocokkan dengan teksnya.
- Klarifikasi tim SATUSEHAT di grup Telegram, diteruskan Zali (Desember 2026). Bagian yang berasal dari sini ditandai **(Telegram)**.

## Yang tertulis di Permenkes 24/2022

| Pasal | Isi (diringkas) | Dampak pada aplikasi |
| --- | --- | --- |
| 21 | RME yang disimpan fasyankes harus terhubung/terinteroperabilitas dengan platform interoperabilitas yang dikelola Kemenkes (SATUSEHAT). | Pengiriman ke SATUSEHAT adalah kewajiban. Pasal ini tidak menyebut syarat persetujuan pasien, jadi outbox tidak perlu gerbang consent. |
| 32 | Isi rekam medis wajib dijaga kerahasiaannya oleh semua pihak, termasuk nakes, pimpinan, petugas pembiayaan, dan mahasiswa, walaupun pasien sudah meninggal. | Dasar pembatasan peran (kasir, kader, GFK) dan audit akses. |
| 33 | Pembukaan isi rekam medis bisa atas persetujuan pasien atau tanpa persetujuan. Permintaan dibuat tertulis atau elektronik, dan pembukaan **terbatas sesuai kebutuhan**. | Rekam medis lintas Puskesmas perlu alasan atau persetujuan yang tercatat, dan hanya membuka yang dibutuhkan. |
| 34 | Pembukaan atas persetujuan pasien untuk pengobatan, permintaan pasien, atau administrasi/asuransi. Bila pasien tidak cakap, persetujuan oleh keluarga terdekat (suami/istri, anak dewasa, orang tua, saudara kandung) atau ahli waris. Persetujuan untuk administrasi/asuransi diambil tertulis atau elektronik saat registrasi. | Persetujuan untuk klaim JKN dapat diambil di loket saat registrasi. |
| 35–37 | Pembukaan tanpa persetujuan hanya untuk penegakan hukum, etik/disiplin, audit medis, KLB/wabah/bencana, pendidikan dan penelitian, atau ancaman keselamatan. Identitas pasien tidak dibuka, kecuali untuk KLB dan ancaman keselamatan. Perlu persetujuan Menteri, kecuali atas perintah pengadilan. | Ekspor untuk audit dan penelitian harus tanpa identitas (sejalan dengan penyamaran ekspor SPM). |
| Ketentuan penyimpanan | RME disimpan paling singkat **25 tahun** sejak kunjungan terakhir. | Sesuai AGENTS 3.3. Cadangan perlu salinan jangka panjang (keputusan Zali). |
| Ketentuan peralihan | Fasyankes wajib menyesuaikan paling lambat 31 Desember 2023. Permenkes 269/2008 dicabut. | — |

## Yang berasal dari klarifikasi SATUSEHAT (Telegram)

Bagian ini belum ada dokumen resminya di repo referensi. Laman kemkes.go.id tidak dapat dibuka dari sandbox (403).
1. Melihat RME lintas fasyankes lewat **SATUSEHAT RME Viewer (SSRME)** memerlukan persetujuan pasien. Persetujuan itu diberikan pasien sendiri di aplikasi SATUSEHAT Mobile, termasuk lewat kode akses. Ini sejalan dengan Pasal 33–34.
2. Fasyankes tidak perlu mengirim resource `Consent` ke SATUSEHAT untuk keperluan SSRME.
3. Untuk gawat darurat ada mekanisme akses khusus. Rinciannya belum diketahui.

Rujukan resmi yang disebut: https://jdih.kemkes.go.id/common/dokumen/2022permenkes024.pdf dan
https://www.kemkes.go.id/id/kemenkes-luncurkan-satusehat-rme-rekam-medis-pasien-terintegrasi-secara-nasional

## Dampak dan keputusan yang menunggu

- **Outbox SATUSEHAT**: tidak perlu gerbang consent (Pasal 21). Tidak ada perubahan kode.
- **Rekam medis lintas Puskesmas di aplikasi ini** bukan SSRME. Saat ini rekam medis terbuka dengan alasan tertulis yang diaudit. PRD menyebut "terbuka hanya atas consent pasien saat kunjungan aktif". Pasal 33–34 membolehkan pembukaan untuk pengobatan atas persetujuan pasien. **Keputusan Zali**:
  - mencatat persetujuan pasien (atau keluarga terdekat bila tidak cakap) saat membuka;
  - atau tetap cukup alasan, dengan pengecualian gawat darurat.
- **Diagnosis sensitif (HIV, TB, jiwa) ke SATUSEHAT**: Permenkes 24/2022 tidak mengaturnya secara khusus. Tetap perlu konfirmasi Dinkes atau program (SIHA, SITB).
- **Persetujuan administrasi/asuransi (Pasal 34 ayat 7)** belum ada di loket. Usulan: kotak centang persetujuan saat registrasi pasien JKN.
