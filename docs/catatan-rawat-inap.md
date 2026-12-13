# Catatan Rawat Inap (PRD 4.C) — tahap 1

Prototipe layar Rawat Inap di `/rme/ranap` (paket `internal/modules/ranap`). Rujukan: PRD 4.C (enam tab), berkas rekam
medis rawat inap Puskesmas Lamunti (RM 0–14, RK 1–2, Asesmen Awal, Petunjuk Teknis Pengisian), dan koleksi Postman
SATUSEHAT "02 Rawat Inap" di repositori referensi. Hal yang masih perlu keputusan ditandai **Perlu konfirmasi**.

## Cakupan tahap 1

| Tab | Isi | Formulir Lamunti |
|---|---|---|
| 1. Masuk dan persetujuan | Terima pasien dari kunjungan dengan rencana tindak lanjut "Rujuk ke rawat inap" (Surat Perintah Rawat), tempat tidur, DPJP, indikasi, tanda kasus kebidanan. Persetujuan dirawat, orientasi 3P, sentralisasi obat. Pernyataan penolakan dirawat/tindakan/minum obat dan pulang atas permintaan sendiri. Serah terima SBAR. Pindah tempat tidur dan ganti DPJP (tercatat di riwayat). | RM 1, 2, 3, 3a, 4, 5, 10 |
| 2. Asesmen dan risiko | Asesmen awal medis, pengkajian keperawatan B1–B6, PQRST, skrining gizi, perencanaan pulang. Penilaian Morse, VIP, Norton, skala nyeri dengan skor dan kategori otomatis. | RM 6, 11, 11a–c, 13a, Asesmen Awal |
| 3. Observasi dan EWS | TTV, SpO₂, oksigen, kesadaran, nyeri, intake/output; skor dan zona EWS otomatis. | RM 8 |
| 4. CPPT dan obat | CPPT per profesi (SOAP + instruksi). Instruksi lisan PO/VO wajib diverifikasi dokter dengan PIN (jejak `REMOTE_SIGNOFF`). Lembar pemberian obat dengan kode MAR. | RM 7, 9, 9ab |
| 5. Persalinan | Hanya tampil bila kasus kebidanan; isinya **menyusul** (partograf, BBL, SHK, SKL). | — |
| 6. Pulang | Cara pulang, kondisi, diagnosis pulang ICD-10, resume, rencana kontrol, tanda tangan PIN. Setelah itu seluruh catatan terkunci (memori dan trigger database). | RM 13 |

Formulir yang dihapus sesuai PRD 4.C (khusus rumah sakit): observasi transfusi darah, checklist perioperatif/OK/ICU,
clinical pathway NIC/NOC. Penilaian ISK, ILO, dan indeks Katz (RM 11d–f) belum dibuat.

## Data berversi (`data/ranap/`)

- `instrumen.csv`, `kategori.csv`, `ews-pita.csv`: butir, skor, kategori, dan pita EWS. Server menolak mulai bila kategori
  bercelah/tumpang tindih atau pita EWS tidak bersambung.
- `pilihan.csv`: cara pulang, profesi PPA, cara instruksi, kode MAR, orientasi 3P, hubungan, jenis pernyataan, oksigen.
- `asesmen.csv`: isian asesmen awal per bagian.
- `tempat-tidur.csv`: **CONTOH** 8 tempat tidur per Puskesmas Rawat Inap (Umum 4, Anak 2, Bersalin 2, kelas 3). Jumlah dan
  kelas sebenarnya belum ada; nanti dikelola Admin Puskesmas. **Perlu konfirmasi** daftar tempat tidur tiap Puskesmas.

## Koreksi atas formulir contoh (sesuai PRD 4.C)

- **Morse:** nilai baku 25/15/0-15-30/20/0-10-20/0-15, kategori 0–24 tidak berisiko, 25–44 rendah, ≥45 tinggi. Lembar
  Lamunti memakai 20/25 dan batas >51.
- **VIP:** skor 0–5 berurutan (lembar Lamunti melompati skor 4).
- **Dekubitus:** Skala Norton 5 butir, skor 4–1, berisiko bila total ≤14.
- **Nyeri:** skala 0–10.
- **Humpty Dumpty (risiko jatuh anak):** tidak ada di berkas Lamunti sehingga belum dibuat. **Perlu konfirmasi** apakah
  dipakai untuk pasien anak.

## EWS (lembar RM 8)

Skor dibaca dari warna legenda lembar RM 8: putih 0, hijau 1, kuning 2, oranye 3, merah 4. Parameter yang diberi skor:
laju napas, sistolik, nadi, kesadaran. Suhu dan SpO₂ dicatat tetapi tidak diberi skor karena lembar RM 8 tidak memberi
warna pada keduanya.

- Zona = zona tertinggi antara zona skor total dan zona satu parameter tertinggi.
- Skor total: 0 putih, 1–3 hijau, 4–5 kuning, 6–7 oranye, merah ">8" pada lembar. **Skor 8 dianggap merah** karena lembar
  tidak menyebut zona skor 8. **Perlu konfirmasi.**
- Peringatan (alert) mulai skor total 3 sesuai PRD 4.C; catatan lembar RM 8 menulis ">3". **Perlu konfirmasi.**
- Pita nadi 41–49 dan sistolik <60 pada lembar ditafsirkan masuk pita merah bersama nilai lebih rendah (nadi ≤49, sistolik
  ≤79). **Perlu konfirmasi** dengan pemilik lembar.
- Tingkat kesadaran urutan kelima tertulis "Tidak nyeri" pada lembar; dibaca sebagai "Tidak berespons" (AVPU).

## Formulir 10 bagian II (otomatis dari Rawat Inap)

Baris II.1–II.7 sebelumnya isian Puskesmas, kini dihitung dari modul Rawat Inap. Isian lama untuk baris ini (bila ada)
tidak lagi ditampilkan.

| Baris | Cara hitung |
|---|---|
| II.1 Penderita rawat inap | Pasien yang masuk pada bulan laporan. |
| II.2 Ibu hamil, melahirkan, nifas | Pasien masuk bulan itu yang ditandai kasus kebidanan saat diterima. |
| II.3 Anak <5 tahun | Pasien masuk bulan itu yang berumur <5 tahun pada tanggal masuk. |
| II.4 Cedera/kecelakaan | Pasien masuk bulan itu dengan diagnosis masuk atau pulang ICD-10 S00–T98. **Tafsiran sendiri, perlu konfirmasi** (lampiran tidak memberi daftar kode). |
| II.5 Penyakit tidak menular | Kelompok PTM yang sama dengan baris I.5 (hipertensi, DM, jantung koroner, stroke, PPOK, asma, kanker). |
| II.6 Keluar sembuh | Pasien pulang bulan itu dengan cara pulang "Sembuh". |
| II.7 Hari rawat | Jumlah lama dirawat pasien yang pulang bulan itu; lama dirawat = tanggal pulang − tanggal masuk, paling sedikit 1 hari. **Perlu konfirmasi** cara hitung hari rawat yang dipakai Dinkes. |

## Pemetaan SATUSEHAT (Postman 02 Rawat Inap) — belum dikirim

- Encounter `class` IMP, `participant` ATND = DPJP, `period` masuk–pulang, `length` hari rawat, `basedOn` ServiceRequest
  (Surat Perintah Rawat dari kunjungan asal).
- `location` tempat tidur dengan `period` dan ekstensi ServiceClass (kelas); pindah tempat tidur menambah location baru.
- `diagnosis` dengan use DD (discharge diagnosis) dan rank; keluhan utama sebagai CC; `statusHistory` dari riwayat.
- Variasi Postman yang sudah tercatat datanya: pindah tempat tidur, ganti DPJP. Variasi "menunggu ruang" belum.

## Menyusul

Tab 5 PONED/persalinan (INC/PNC, neonatus, SHK, Data Kelahiran SATUSEHAT, Formulir 19), surat keterangan dan resume dalam
PDF, paket klaim BPJS non-kapitasi, tautan e-MAR ke stok lemari obat rawat inap, retur obat, Humpty Dumpty, pengelolaan
tempat tidur oleh Admin, pengiriman SATUSEHAT lewat outbox, addendum setelah pulang.
