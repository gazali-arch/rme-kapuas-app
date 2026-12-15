# Catatan UGD, Rawat Inap, dan PONED (PRD 4.C)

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

## Halaman Layanan 24 Jam dan triase UGD (PR A)

Halaman `/rme/igd` ("UGD, Rawat Inap, dan PONED") hanya untuk Puskesmas Rawat Inap, dengan tab UGD, Rawat Inap (papan
tempat tidur, sebelumnya `/rme/ranap`), dan PONED. Ringkasan di atas: pasien UGD aktif per warna triase, belum ditriase,
tempat tidur terisi, EWS perlu tindakan, dan instruksi lisan belum diverifikasi.

- **Antrean UGD:** kunjungan poli UGD 24 jam terakhir; urutan merah, belum ditriase, kuning, hijau, hitam; yang selesai
  di bawah. Lama menunggu dihitung dari daftar Loket sampai triase pertama.
- **Triase** (Postman "03 IGD" bagian 03): sarana transportasi kedatangan, surat pengantar rujukan dan asalnya, kondisi
  tiba, keluhan utama, ABCDE, kategori warna merah/kuning/hijau/hitam (sesuai Puskesmas dan RS di Kab. Kapuas, keputusan
  Zali 13 Des 2026). Triase ulang menambah riwayat; terkunci setelah pemeriksaan UGD selesai. Pilihan di
  `data/igd/triase.csv`.
- **Isian cepat** di `data/igd/frasa.csv` (**CONTOH**, belum ditinjau tenaga kesehatan). Tombol "Isi yang kosong dengan
  temuan normal" memakai frasa pertama tiap huruf ABCDE.
- **Pemeriksaan UGD** tetap memakai formulir pemeriksaan Rawat Jalan (anamnesis, fisik, SOAP, diagnosis, resep,
  tindakan, rencana tindak lanjut). Formulir itu menautkan kembali ke triase dan antrean UGD.
- **Kategori warna tidak dihitung otomatis dari ABCDE**: petugas memilih sendiri, karena belum ada pedoman tertulis
  pemetaan temuan ke warna dari Puskesmas/Dinkes. **Perlu konfirmasi** bila ingin saran warna otomatis.
- **Kode SATUSEHAT:** Postman hanya memberi contoh warna merah (SNOMED 371240000), transportasi mobil (71783008), dan
  meninggal saat tiba (63238001). Kode warna lain, transportasi lain (termasuk perahu/klotok), dan kondisi tiba lain
  dibiarkan kosong. Postman memakai CTAS (LOINC 75910-0) untuk "kondisi pasien tiba"; pilihan kita berupa uraian kondisi.
  **Perlu konfirmasi** pemetaan saat integrasi SATUSEHAT.
- Antrean poli UGD di layar Rawat Jalan tetap ada untuk sementara, dengan tautan ke halaman UGD.

## Bagian lipat, isian cepat, dan isian otomatis (PR B)

- **Bagian lipat:** setiap tab rawat inap dibagi menjadi bagian yang dapat dilipat, dengan pintasan bagian, penanda
  kelengkapan (hijau lengkap, kuning belum), pilihan "Satu bagian / Semua terbuka", dan tombol "Lanjut ke ...". Asesmen
  disimpan per bagian.
- **Isian cepat (CONTOH):** `data/ranap/frasa.csv`, tombol frasa di bawah kolom asesmen, CPPT, serah terima, pernyataan,
  obat, dan resume pulang.
- **Isian awal otomatis:** kolom `sumber` di `data/ranap/asesmen.csv` mengisi asesmen yang masih kosong dari pemeriksaan
  UGD/Poli asal (keluhan, riwayat, alergi, fisik, BB/TB, psikologis, prognosis, tindakan, edukasi), triase (keluhan,
  ABCDE ke B1–B3), dan diagnosis masuk. Kolom bertanda "isian awal" dan baru tersimpan setelah petugas menekan simpan.
- **Isian dari catatan (tombol bergaris putus):** TTV terakhir untuk CPPT O dan kondisi pulang, diagnosis masuk untuk CPPT
  A, ringkasan SBAR untuk serah terima, dan "Susun dari catatan" untuk resume pulang (indikasi, diagnosis, obat,
  tindakan, observasi terakhir). Observasi baru dan penilaian ulang terisi dari nilai terakhir.
- **Data tambahan sesuai Postman Rawat Inap:** keluhan penyerta, riwayat pengobatan, pemeriksaan fisik head to toe,
  status psikologis, antropometri (BB/TB), rencana perawatan (tujuan perawatan, rencana rawat, instruksi medik dan
  keperawatan, rasional klinis, prognosis), tata laksana (tindakan, edukasi), kriteria pemulangan, Indeks Katz (RM 11f),
  dokter rawat bersama (variasi G), dan pindah kelas tercatat di riwayat (variasi C/H).
- **Indeks Katz:** grade A–G diberi skor 0–6 untuk kategori (A mandiri, B–F ketergantungan sebagian, G ketergantungan
  total). Lembar Lamunti menulis grade E dan F dengan kalimat sama; dipakai rumusan Katz baku (E: kecuali mandi,
  berpakaian, ke toilet, dan satu fungsi lain; F: ditambah berpindah). **Perlu konfirmasi.**
- **Belum dibuat:** variasi menunggu ketersediaan ruangan, titip rawat, dan pasien rawat inap yang dioperasi.

## PONED dan persalinan (PR C, Tab 5)

Tab Persalinan muncul bila pasien ditandai kasus kebidanan. Sumber: lembar partograf dan catatan persalinan (Panduan
Medik 3.1, diunggah Zali di `rme-kapuas-referensi/medik-3-1-partograf.pdf`), Buku KIA 2024 (hlm. 112–121: Keterangan
Lahir, riwayat proses melahirkan, ringkasan pelayanan nifas, pencatatan pelayanan anak), dan koleksi Postman SATUSEHAT
07 INC, 08 PNC, 09 Neonatus, 10 SHK, 49 Data Kelahiran. Data berversi di `data/poned/`.

- **Data persalinan dan catatan persalinan (butir 1–40):** gravida/partus/abortus, usia kehamilan, tempat, rujukan, kala I
  sampai III, laserasi, atonia, perdarahan, oksitosin, plasenta. Isian awal otomatis: nama penolong dari sesi, alamat
  tempat dari Puskesmas, lama kala III dari waktu kala III dan IV, "melewati garis waspada" dari partograf.
- **Partograf WHO (grafik SVG):** DJJ, air ketuban, molase, pembukaan serviks, penurunan kepala, kontraksi, oksitosin,
  obat dan cairan, nadi, tekanan darah, suhu, urin. Garis waspada dari pembukaan 4 cm (jam 0) ke 10 cm (jam 6), garis
  bertindak 4 jam di kanannya. Temuan pertama dengan pembukaan ≥ 4 cm menjadi jam awal fase aktif; bila pembukaan
  pertama lebih besar dari 4 cm, titik diletakkan di garis waspada pada cm itu. Peringatan muncul bila pembukaan
  melewati garis waspada atau bertindak, dan bila DJJ di luar 110–160 x/menit (batas dari panduan, `batas.csv`).
- **Partograf tidak dipakai pada kasus tertentu** (tinggi < 145 cm, perdarahan antepartum, pre-eklampsia, persalinan
  prematur, bekas sesar, kehamilan ganda, kelainan letak, gawat janin, dugaan panggul sempit, hidramnion, ketuban pecah
  dini, induksi; Panduan Medik 3.1). Aplikasi belum memeriksa ini; **perlu konfirmasi** apakah perlu peringatan otomatis.
- **Pemantauan kala IV:** TD, nadi, suhu, tinggi fundus, kontraksi, kandung kemih, perdarahan, dua jam.
- **Bayi baru lahir:** data lahir (Keterangan Lahir hlm. 112), APGAR menit 1, 5, 10 (skor otomatis; 0–3 asfiksia berat,
  4–6 sedang, 7–10 normal; **kategori adalah ketentuan umum, perlu konfirmasi**), perawatan esensial (IMD, vitamin K1,
  salep mata, HB0, tali pusat, resusitasi, kanguru, golongan darah, fisik), peringatan BBLR (< 2.500 g). Bayi lahir
  hidup otomatis terdaftar sebagai pasien baru "By. Ny. <nama ibu>" tanpa NIK (NIK menyusul dari Disdukcapil).
- **Keterangan Lahir (SKL):** format Buku KIA hlm. 112; terbit dengan PIN penolong, bernomor `SKL/<kode Puskesmas>/<no
  rawat>-<urut bayi>/<tahun>`, dan data yang tercetak terkunci. Nomor ini nomor internal; **nomor resmi, penandatanganan
  BSrE, dan pengiriman SATUSEHAT–SIAK (Postman Data Kelahiran: ayah, pelapor, saksi, dokumen, Task Akta Lahir) belum
  dibuat.** Data pelapor dan dokumen pendukung (buku nikah, surat kuasa) belum ada.
- **Bukti pengambilan sampel SHK:** waktu, umur bayi, lokasi, urutan pengiriman, nomor spesimen, laboratorium, status,
  dan informasi pendukung rujukan sesuai Postman SHK 02A. Anjuran umur 48–72 jam (`batas.csv`, dari Permenkes 78/2014
  tentang Skrining Hipotiroid Kongenital; **perlu konfirmasi** angka ini terhadap pedoman SHK yang berlaku). Sampel DBS
  dikirim lewat rujukan spesimen; alur penerimaan di laboratorium rujukan dan tes konfirmasi TSH/FT4 belum dibuat.
- **Kunjungan nifas KF 1–4 dan Daftar periksa berkas persalinan:** butir layanan nifas dari Buku KIA hlm. 117.
  Daftar periksa (partograf, catatan, kala IV, bayi, SHK, SKL, KF1, resume) membantu menyiapkan berkas klaim
  non-kapitasi JKN (PMK 3/2023). **Paket klaim BPJS belum dibuat.** Koleksi Postman "26 Klaim BPJS-K" (kepesertaan,
  eligibilitas, akun, data klinis, billing, invoice) hanya dipetakan sebagai rencana.
- **Formulir 19 (Laporan Bulanan Data Kelahiran)** di `/rme/laporan/formulir-19`: satu baris per bayi lahir hidup (kolom
  sesuai instrumen PMK 31/2019: nama bayi, L/P, nama orangtua, NKK, alamat lengkap, tanggal dan jam lahir, umur kehamilan
  saat lahir, BB/TB, normal/dirujuk). Identitas lengkap hanya untuk peran dengan izin identitas pada lingkup Puskesmas
  (seperti Formulir 15); selain itu nama dan alamat disamarkan. **NKK belum dicatat** dan tampil "–". Kolom "Normal/dirujuk"
  adalah tafsiran sendiri: "Dirujuk" bila catatan rujuk persalinan ibu berawalan "Rujuk", selain itu "Normal" (lampiran tidak
  mendefinisikan kolom ini; Tabel 19 hanya mendefinisikan formulir bayi baru lahir). **Perlu konfirmasi.** Bayi lahir mati
  tidak dimasukkan (menunggu laporan kematian perinatal).
- **Belum dibuat:** laporan kohort ibu dan bayi, pengiriman SATUSEHAT INC/PNC/Neonatus (episode kehamilan,
  EpisodeOfCare), partograf cetak PDF, Z-score, pemantauan nifas di rumah oleh ibu, kematian maternal/perinatal, dan
  pencatatan ambulans selain pilihan transportasi rujukan.

## Paket klaim non-kapitasi JKN

Halaman `/rme/ranap/{id}/klaim` (dari resume pulang) untuk rawat inap (RITP) dan persalinan. Aplikasi menghitung daftar
periksa berkas dari data tercatat: Surat Perintah Rawat dan pemeriksaan asal, persetujuan, asesmen, observasi, CPPT,
instruksi lisan terverifikasi, MAR, resume bertanda tangan, penjamin BPJS pada kunjungan asal, dan kepesertaan JKN aktif;
untuk persalinan juga partograf, catatan persalinan, kala IV, bayi, bukti SHK, Keterangan Lahir, dan KF1. Berkas di luar
aplikasi (salinan SEP, kartu peserta, hasil penunjang, kuitansi kolektif, SPTJM) ditandai petugas.

- **Nilai klaim diisi petugas.** Tarif klaim JKN menurut PMK 3/2023 tidak ada di data aplikasi dan tidak ditebak.
- Rincian pembanding memakai tarif retribusi Perda Kab. Kapuas No. 1/2024 kelompok E (usulan: administrasi, kamar, gizi
  per hari, dan kamar bersalin per hari untuk kasus kebidanan). Nilai klaim di atas Rp5.000.000 diberi penanda kuitansi
  bermeterai (PRD 8B butir C).
- Setelah semua butir lengkap dan PIN benar, berkas ditandai siap dan terkunci (tabel `klaim_ranap`; trigger menolak ubah
  dan hapus). Lembar ringkasan dan SPTJM dicetak dari HTML.
- **Belum dibuat:** PDF ber-QR (Typst), pengiriman ke P-Care atau aplikasi klaim, dan pemetaan Postman "26 Klaim BPJS-K"
  (Coverage, Account, ChargeItem, Invoice). Daftar periksa bukan penentu kelayakan klaim.
- **Perlu konfirmasi:** peran yang menyusun klaim (sekarang peran berizin periksa: dokter, perawat, bidan), butir berkas
  wajib per jenis klaim, dan tarif klaim yang dipakai.

## Antrean pengiriman SATUSEHAT (outbox)

Paket `internal/integrations/satusehat` dan layar `/rme/admin/bridging` (Admin Puskesmas dan Kapus). Handler klinis hanya
menaruh pekerjaan di antrean (tabel `outbox_jobs`, dipartisi bulanan menurut `created_at`); pekerja latar (satu tick per
menit, dibungkus `recover()`) yang memprosesnya. Sekarang yang masuk antrean adalah **Encounter rawat inap** ketika pasien
dipulangkan, dalam bentuk Bundle transaction (Encounter class IMP berstatus selesai, diagnosis pulang `DD` berurut,
durasi hari, kelas perawatan, disposisi pulang, riwayat status) sesuai koleksi Postman "02 Pelayanan - Rawat Inap".

- **Idempoten:** kunci `ranap:<id>:pulang`; kunci yang sama tidak membuat pekerjaan kedua. Payload deterministik.
- **Status:** MENUNGGU, MENUNGGU_KONFIGURASI (kredensial belum dipasang; tidak dihitung gagal), GAGAL_SEMENTARA (coba ulang
  dengan jeda 1, 2, 4, ... menit, maksimal 1 jam; tanpa mengganggu layar petugas), BERHASIL, dan DEAD_LETTER (setelah tiga
  penolakan data 4xx; Admin Puskesmas memperbaiki data lalu menekan "Kirim ulang"). Setiap pekerjaan menyimpan versi
  terminologi (`SATUSEHAT-terminologi-V12.0`).
- **Peringatan pra-kirim** (lokal, tidak memblokir): ID Organization Puskesmas belum dikonfigurasi, ID IHS pasien dan
  dokter belum tercatat, ID Location ruang/tempat tidur dan ServiceRequest Surat Perintah Rawat belum ada. Payload
  memakai NIK sebagai pengenal pasien sampai ID IHS tersedia.
- **Layar sinkronisasi tidak menampilkan isi payload** (identitas dan diagnosis pasien), hanya status, percobaan, galat,
  dan peringatan.
- **Belum dibuat:** pengirim HTTP ke SATUSEHAT (OAuth2, pencarian IHS lewat NIK, kredensial diisi Admin Puskesmas, AGENTS 14), pengiriman
  resource lain (Observation TTV, Procedure, MedicationRequest, INC/PNC/Neonatus/SHK/Data Kelahiran), badge
  notifikasi real-time (SSE), dan pengarsipan pekerjaan berhasil lebih dari 90 hari.
- **Partisi outbox:** pekerja housekeeping membuat partisi `outbox_jobs` bulan berjalan sampai 3 bulan ke depan bersama
  `encounters` dan `audit_logs`, dan menghitung partisi bulan depan yang belum ada untuk Panel Kesehatan Sistem.
- **Perlu konfirmasi:** ID Organization dan ID IHS dikelola siapa, serta kapan kredensial SATUSEHAT tersedia untuk uji.

## Menyusul

Tab 5 PONED/persalinan (INC/PNC, neonatus, SHK, Data Kelahiran SATUSEHAT, Formulir 19), surat keterangan dan resume dalam
PDF, paket klaim BPJS non-kapitasi, tautan e-MAR ke stok lemari obat rawat inap, retur obat, Humpty Dumpty, pengelolaan
tempat tidur oleh Admin, pengiriman SATUSEHAT lewat outbox, addendum setelah pulang.
