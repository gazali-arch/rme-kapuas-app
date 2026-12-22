# Catatan consent dan SATUSEHAT

> **BELUM DIVERIFIKASI dari dokumen resmi.** Isi di bawah adalah informasi yang diterima pemilik dari grup Telegram
> SATUSEHAT. Permenkes 24/2022 tidak ada di repositori referensi, dan situs kemkes.go.id serta jdih.kemkes.go.id tidak dapat
> dibuka dari sandbox. Jangan dipakai sebagai dasar hukum sebelum dicocokkan dengan teks resmi.

## Ringkasan informasi

1. Pengiriman data RME ke SATUSEHAT adalah kewajiban fasyankes (Permenkes 24/2022 Pasal 21) dan tidak memerlukan consent pasien.
2. Membuka RME lintas fasyankes lewat SATUSEHAT RME Viewer (SSRME) memerlukan consent pasien. Consent dikelola pasien sendiri di
   SATUSEHAT Mobile (kode akses).
3. Fasyankes tidak perlu melakukan POST Consent ke SATUSEHAT untuk keperluan SSRME.
4. Gawat darurat memiliki mekanisme khusus (rincian belum diketahui).

## Rujukan (belum dibuka dari sandbox)

- https://jdih.kemkes.go.id/common/dokumen/2022permenkes024.pdf
- https://www.kemkes.go.id/id/kemenkes-luncurkan-satusehat-rme-rekam-medis-pasien-terintegrasi-secara-nasional

## Dampak pada aplikasi

- Bila informasi (1) benar, antrean outbox SATUSEHAT tidak perlu gerbang consent sebelum mengirim.
- Rekam medis lintas Puskesmas **di dalam aplikasi ini** bukan SSRME dan tetap diatur PRD ("terbuka hanya atas consent saat
  kunjungan aktif"). **Perlu keputusan pemilik** apakah aturan itu tetap dipertahankan.
- Pengiriman diagnosis sensitif (HIV, TB, jiwa) **masih perlu konfirmasi Dinkes** apakah ada aturan khusus.
