# Catatan Klaim JKN Non-Kapitasi Rawat Jalan (tahap 1)

Dasar: PRD 8B.C (otomasi berkas klaim non-kapitasi di luar rawat inap) dan permintaan Zali (Desember 2026): format klaim
ANC, PNC, dan lainnya, khusus pasien BPJS, untuk Puskesmas dan Pustu/UPKDK. **Regulasi klaim (PMK 3/2023 dan aturan
BPJS) belum ada di repo referensi**; Zali akan mengunggahnya saat sinyal stabil. Sampai saat itu aplikasi tidak
menentukan kelayakan klaim dan tidak menebak tarif.

## Yang ada

- **Formulir di Kunjungan Sehat** (Puskesmas dan Pustu):
  - **ANC terpadu**: kunjungan K1–K6, usia kehamilan, tinggi fundus, denyut jantung janin, presentasi, Tablet Tambah
    Darah, status imunisasi T, kesimpulan (3 rekomendasi Pedoman Kerja Pustu hlm. 45), dan 10 butir layanan ANC
    (`data/kia/anc.csv`, dari Pedoman Kerja Pustu 2024 hlm. 40–52). K1 yang dicatat di Pustu menampilkan pengingat
    rujuk ke dokter Puskesmas.
  - **Nifas (PNC)**: KF1–KF4, lokhia, dan butir layanan nifas Buku KIA hlm. 117 (`data/poned/nifas.csv`, sama dengan
    nifas di PONED).
  - **KB**: metode, jenis kunjungan (peserta baru, kunjungan ulang, ganti cara), pasca salin/keguguran, dan
    **persetujuan tindakan wajib** untuk Implan, IUD, MOW, MOP (kunjungan tidak dapat diselesaikan tanpa centang ini).
- **Daftar kerja klaim** `/rme/klaim` (Admin Puskesmas dan Kapus, izin `klaim.jkn`): layanan ANC, PNC, dan KB peserta
  BPJS bulan terpilih dari pemeriksaan yang sudah selesai, di gedung dan di Pustu. Tiap baris diperiksa kelengkapan
  datanya (kepesertaan aktif, nomor kartu, tanda tangan sah, isian wajib per jenis). Tidak memuat diagnosis.
- **Lembar rekap per jenis** `/rme/klaim/cetak?jenis=ANC|PNC|KB` (HTML cetak): daftar peserta, nomor kartu, tanggal,
  rincian, tempat, petugas, daftar berkas pendukung, kuitansi kolektif, SPTJM, dan kolom tanda tangan. Tercatat
  `EXPORT_DATA klaim JKN non-kapitasi`.
- Klaim **persalinan dan rawat inap** tetap di `/rme/ranap/{id}/klaim` (`catatan-rawat-inap.md`).

## Postman

- Koleksi **"26. Use Case - Modul Klaim (BPJS-K)"** ada di repo referensi. Isinya alur klaim **rumah sakit (FKRTL)**:
  Coverage (kepesertaan), CoverageEligibilityResponse (**SEP**), Account, ChargeItem (billing), dan Invoice
  (**DRG/INA-CBG**, Apotek Online, Lupis), dengan contoh rawat jalan, IGD, dan rawat inap RS.
- **Tidak ada alur klaim non-kapitasi FKTP** (ANC, PNC, KB, persalinan di Puskesmas). Klaim non-kapitasi FKTP berjalan
  lewat **PCare/aplikasi klaim BPJS**, bukan SATUSEHAT. Data klinisnya tetap dikirim ke SATUSEHAT lewat use case 06 ANC,
  08 PNC, dan 13/14 sesuai layanan.
- Bila nanti diperlukan, pemetaan ke SATUSEHAT: Coverage (nomor kartu JKN) dan Account/ChargeItem per layanan.

## Belum dibuat

- Tarif dan syarat klaim per jenis (menunggu regulasi), nilai klaim, kuitansi kolektif terisi, dan status kirim/terbayar.
- Jenis klaim lain PRD 8B.C: pra-rujukan kebidanan/neonatal, Prolanis dan skrining sekunder, ambulans rujukan.
- PDF resmi ber-QR (Typst) untuk lembar rekap.
- Persalinan di Pustu/UPKDK (lihat `catatan-pustu-pedoman.md`).

## Perlu konfirmasi

1. Regulasi klaim non-kapitasi yang berlaku (PMK 3/2023 dan perubahannya, juknis BPJS): jenis layanan yang dapat
   diklaim, tarif, batas jumlah kunjungan (mis. ANC dan PNC per kehamilan), dan berkas wajib.
2. Metode KB yang termasuk non-kapitasi (mis. pemasangan/pencabutan IUD dan implan, suntik).
3. Siapa yang menyusun dan mengirim klaim di Puskesmas (sekarang Admin Puskesmas dan Kapus).
