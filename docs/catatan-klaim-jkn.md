# Catatan Klaim JKN Non-Kapitasi Rawat Jalan (tahap 1)

Dasar: PRD 8B.C (otomasi berkas klaim non-kapitasi di luar rawat inap) dan permintaan Zali (Desember 2026): format klaim
ANC, PNC, dan lainnya, khusus pasien BPJS, untuk Puskesmas dan Pustu/UPKDK. Regulasi sudah diunggah ke repo referensi
(`regulasi/bpjs/`): daftar berkas mengikuti **Perbadan BPJS Kesehatan 7/2018 (BN 1712/2018) Pasal 12–13**. Aplikasi tetap
tidak menentukan kelayakan klaim dan tidak menebak tarif.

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
- **Berkas klaim menurut Perbadan 7/2018** (dicetak pada lembar rekap):
  - Administrasi umum (Pasal 12): formulir pengajuan klaim (FPK) ditandatangani pimpinan FKTP, rekapitulasi pelayanan,
    kuitansi asli bermaterai, surat tanggung jawab mutlak bermaterai, dan bukti pelayanan yang ditandatangani peserta
    atau anggota keluarga.
  - ANC dan PNC (Pasal 13 huruf b): salinan lembar pelayanan Buku KIA, atau kartu ibu/keterangan pelayanan pengganti yang
    ditandatangani ibu dan petugas bila tidak punya Buku KIA.
  - KB (Pasal 13 huruf d): salinan buku peserta KB, dan salinan surat persetujuan tindakan untuk Implan, IUD, MOP/vasektomi.
    Aplikasi mewajibkan persetujuan juga untuk MOW (lebih ketat dari regulasi).
- **Lembar rekap per jenis** `/rme/klaim/cetak?jenis=ANC|PNC|KB` (HTML cetak): daftar peserta, nomor kartu, tanggal,
  rincian, tempat, petugas, kelengkapan administrasi umum, berkas pendukung per jenis, dan kolom tanda tangan. Tercatat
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

## Aturan klaim FKTP non-kapitasi yang sudah terbaca (Perbadan 7/2018, Pasal 3 dan 12–16)

Belum semuanya ada di aplikasi. Yang sudah: ANC, PNC, KB (daftar kerja dan lembar rekap), serta persalinan di Rawat Inap
(`/rme/ranap/{id}/klaim`). Yang diatur tetapi **belum dibuat** di aplikasi:

| Jenis klaim | Berkas pendukung menurut regulasi |
|---|---|
| Persalinan pervaginam normal, tindakan emergensi dasar PONED, tindakan pasca persalinan (Pasal 14 huruf b) | Salinan Buku KIA atau kartu ibu pengganti; salinan partograf bertanda tangan penolong (atau keterangan lain); surat keterangan kelahiran; keterangan tindakan emergensi dasar/pasca persalinan |
| Pra-rujukan komplikasi kebidanan dan neonatal (Pasal 13 huruf b butir 3) | Buku KIA/kartu ibu; surat keterangan rujukan berisi kondisi medis, tindakan, dan terapi dari dokter yang merujuk |
| Ambulans rujukan (Pasal 13 huruf a) | Surat pengantar rujukan; bukti ambulans (identitas pasien, tanggal dan jam berangkat dan tiba, faskes perujuk dan tujuan); tanda tangan dan stempel kedua faskes; bukti bayar kapal bila ada |
| Skrining IVA/pap smear dan gula darah, terapi krio, penunjang PRB (Pasal 15) | Rekap tagihan dan salinan hasil pemeriksaan; skrining gula darah juga hasil skrining riwayat kesehatan dari sistem BPJS; krio juga hasil IVA positif; PRB juga lembar permintaan lab dokter |
| Obat PRB (Pasal 16) | Lembar resep dan salinan hasil penunjang sesuai restriksi Fornas |
| Rawat inap tingkat pertama (Pasal 14 huruf a) | Surat perintah rawat inap dan ringkasan rekam medis (sudah di Rawat Inap) |
| Protesa gigi (Pasal 13 huruf c) | Surat keterangan medis, resep protesa, bukti legalisasi dari sistem BPJS |

## Belum dibuat

- Tarif per jenis klaim, nilai klaim, kuitansi kolektif terisi, dan status kirim/terbayar. Tabel tarif FKTP di Permenkes
  3/2023 belum terbaca (halaman awal berupa gambar), dan `14-Panduan-Praktis-Administrasi-Klaim...` adalah pindaian tanpa
  teks, jadi perlu OCR di komputer sendiri lalu unggah hasil teksnya.
- Jenis klaim di tabel atas yang belum ada, dan skrining sekunder/Prolanis menurut Perbadan BPJS 3/2024 (belum dibaca).
- PDF resmi ber-QR (Typst) untuk lembar rekap.

## Jawaban Zali (Desember 2026)

- Perbadan 7/2018 masih berlaku; ada peraturan tambahan yang akan diunggah, lalu daftar berkas dicocokkan ulang.
- Aturan meterai: tidak perlu dipikirkan dulu; daftar berkas tetap, petugas menempel dokumen terpisah bila perlu.
- Klaim persalinan dari Pustu memakai format yang sama dengan Puskesmas.

## Perlu konfirmasi

1. Perbadan 7/2018 masih berlaku atau sudah diganti aturan BPJS yang lebih baru (judulnya menyebut mencabut aturan
   sebelumnya, tetapi penggantinya belum dicek).
2. Batas meterai: regulasi hanya menyebut kuitansi asli bermaterai, sedangkan PRD 8B.C dan klaim rawat inap memakai batas
   nilai Rp5.000.000. Pastikan aturan meterai yang dipakai di Puskesmas.
3. Batas jumlah kunjungan ANC dan PNC per kehamilan dan metode KB non-kapitasi (belum ditemukan di Perbadan 7/2018).
4. Siapa yang menyusun dan mengirim klaim di Puskesmas (sekarang Admin Puskesmas dan Kapus).
5. Klaim persalinan dari Pustu memakai format yang sama dengan Puskesmas atau tidak.
