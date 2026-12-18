# Audit prototipe dan koleksi Postman SATUSEHAT (18 Desember 2026)

Dibuat atas permintaan Zali: memeriksa apakah semua prototipe sudah dibuat, menu dan submenu mana yang belum selesai, dan
use case Postman mana yang dapat dimasukkan ke aplikasi. Sumber: `internal/modules/workspace/catalog.go` (katalog ruang
kerja), `menu.go`, rute server, data `data/`, dan 34 koleksi di `rme-kapuas-referensi/satusehat/postman/`.

## 1. Status prototipe menurut katalog ruang kerja

Katalog memuat 41 modul: 31 berstatus prototipe, 10 rencana. Dua status rencana sebenarnya sudah dikerjakan dan diperbarui
bersama dokumen ini (Layanan Desa Offline-first, Daftar Tindak Lanjut PWS; dan menu baru ditambahkan untuk layar yang belum
tercatat). Yang masih benar-benar belum ada:

| Ruang kerja | Modul belum ada | Catatan |
|---|---|---|
| Pustu / UPKDK | Konfirmasi Laporan Desa (tgl 1 sampai 3), Impor Excel Pustu | Impor Excel sudah ada di e-Posyandu, belum di Pustu |
| e-Posyandu | Timbangan Bluetooth | Hanya mengisi formulir; tidak berjalan di Safari iOS |
| GFK | Integrasi SSL-SMILE | Fase 2 |
| Labkesda | Integrasi alat (LIS) | Tidak pernah dibuat; kartu rencana saja |
| A-Dinkes | Konfigurasi Bridging tingkat kabupaten (Dukcapil) | Kredensial Puskesmas sudah ada di Admin Puskesmas |
| Portal publik | Kiosk Antrean Mandiri, Portal Pasien KIA dan Lansia | Fase 1B |

Selain katalog, ketentuan AGENTS yang belum ada di kode:

| Ketentuan | Status |
|---|---|
| Ekspor bukti validasi SPM dengan penyamaran HIV, ODGJ, TB dan `pseudonym_id` (AGENTS 3.2, `EXPORT_SPM_EVIDENCE`) | Belum ada |
| WhatsApp Outbox (hasil, pengingat; fase 2) | Belum ada |
| Passkey (WebAuthn), Trusted Device | Belum ada |
| Odontogram pada Poli Gigi | Tahap 1 selesai: rekam medis gigi, odontogram berbentuk tabel singkatan, D/M/F (lihat `catatan-poli-gigi.md`) |
| Klien PCare dan SISRUTE, tombol uji koneksinya | Belum ada (SATUSEHAT sudah) |
| Pengiriman SATUSEHAT rawat jalan, IGD, farmasi, lab, ANC dan lainnya | Hanya rancangan (`rancangan-satusehat-rawat-jalan.md`); pengirim Rawat Inap sudah ada |
| Mesin PWS lengkap (target berversi, kuadran, tren, snapshot) | Hanya PWS desa sederhana |
| Agen tepi (`cmd/edge-agent`, SQLite) | Ditunda (tahap C mode tanpa sinyal) |
| PDF hasil Labkesda ber-QR | Belum ada (SBBK dan hasil lab Puskesmas sudah) |
| Kader menandai rumah | Hanya rancangan |
| Kolom tingkat katalog lab | Ditunda; semua 21 pemeriksaan katalog adalah tingkat 1 |

## 2. Koleksi Postman: cakupan di aplikasi dan usulan

Penilaian "ada" berarti sudah ada layar dan data di prototipe; belum tentu sudah mengirim ke SATUSEHAT.
Prioritas hanya usulan; urutan akhir ditentukan Zali bersama Dinkes. Bahan yang dibutuhkan adalah dokumen resmi program
(petunjuk teknis Kemenkes) yang belum ada di repositori referensi, sehingga isi klinisnya tidak dikarang.

| No | Koleksi | Req | Di aplikasi sekarang | Usulan |
|---|---|---|---|---|
| 01 | Pelayanan Rawat Jalan | 211 | SOAP, TTV, fisik 8 wilayah, lab, diagnosis, resep, RTL | Pengirim SATUSEHAT (rancangan siap) |
| 02 | Rawat Inap | 233 | Formulir rawat inap lengkap; pengirim Encounter dan diagnosis pulang | Lengkapi isi Bundle (observasi, obat) |
| 03 | IGD | 181 | Triase dan alur UGD | Pengirim SATUSEHAT IGD |
| 04 | Farmasi | 80 | Apotek, stok FEFO, etiket, LPLPO | Pengirim Medication; perlu tabel KFA POV atau POA |
| 06 | ANC | 121 | Butir ANC terpadu, PWS ANC | Pengirim ANC; status obstetri 13 variabel perlu dicek |
| 07 | INC | 86 | Partograf, catatan persalinan (PONED) | Pengirim INC ibu dan bayi |
| 08 | PNC | 58 | Butir nifas, KF | Pengirim PNC, penutupan episode nifas |
| 09 | Neonatus | 98 | Butir neonatal, KN | Pengirim neonatus |
| 10 | Skrining Hipotiroid Kongenital | 82 | Status spesimen SHK dan batas umur 48 sampai 72 jam di PONED | Alur SHK penuh: rujuk spesimen, terima, tes konfirmasi, sampel ditolak (fasyankes pemeriksa perlu dikonfirmasi) |
| 11 | Kematian Maternal dan Perinatal | 134 | Data kematian pada Formulir 15 | Formulir audit kematian ibu dan bayi (AMP, MPDN); sensitif |
| 12 | MTBS Prioritas | 107 | Bagan MTBS 66 klasifikasi, Poli Anak, Pustu | Pengirim; sudah selaras |
| 13 | Imunisasi | 35 | Vaksin program dan jadwal Buku KIA | Pengirim 3 lapis kode (AGENTS 8B.G) |
| 14 | Gizi | 132 | Antropometri dan status gizi anak, LILA | **Modul asesmen dan konseling gizi** (53 butir asesmen, 25 gizi bermasalah, intervensi); Poli Gizi belum ada |
| 15 | Tumbuh Kembang | 55 | CKG balita (butir perkembangan) | Modul SDIDTK (kuesioner tumbuh kembang); bahan: juknis SDIDTK di referensi |
| 16 | PKPR Luar Gedung | 64 | CKG sekolah | Pemeriksaan UKS (35 variabel) dan usia remaja (18) |
| 18 | Imunisasi Covid-19 | 23 | Tidak ada | Lewati (program Covid) |
| 19 | Skrining PTM | 186 | 16 butir skrining PTM Pustu dan Puskesmas | **Perluas skrining PTM** (137 variabel skrining: faktor risiko, hipertensi, DM, obesitas, kanker, PPOK, jiwa); butuh pedoman skrining PTM resmi |
| 24 | Gigi | 78 | Poli Gigi memakai formulir umum | **Poli Gigi lengkap + odontogram** (16 variabel odontogram) |
| 25 | Klaim Asuransi Swasta | 194 | Tidak ada | Lewati (bukan alur Puskesmas) |
| 26 | Klaim BPJS-K | 610 | Berkas klaim Perbadan 7/2018 (non kapitasi) | Lewati; modul klaim SATUSEHAT untuk rumah sakit (INA-CBG) |
| 30 | Rujukan Pasien | 178 | Surat rujukan PDF ber-QR, rujukan lab | Rujukan medis ke SATUSEHAT (44) dan data pendukung (108) |
| 31 | Registrasi Mata | 149 | Butir mata pada CKG | Registrasi skrining dan layanan mata (program kesehatan indera) |
| 32 | Registrasi Telinga | 245 | Butir telinga pada CKG | Registrasi skrining dan layanan telinga |
| 34 | Tuberkulosis | 343 | Poli TB hanya formulir umum; skrining gejala TB pada CKG | **Modul TB** (terduga, diagnosis, pengobatan, kontak; 178 variabel); data sensitif, penyamaran wajib |
| 36 | HIV | 123 | Hanya tes cepat HIV di katalog lab | Modul HIV dengan pagar ketat (sensitif; tidak sampai level Posyandu) |
| 42 | Geriatri | 122 | SKILAS dan AKS | Pencocokan variabel skrining geriatri |
| 43 | Upaya Berhenti Merokok | 145 | Skrining perilaku merokok saja | Klinik UBM: konseling awal, program intensif, lanjutan |
| 46 | GHPR dan Rabies | 44 | Hanya kode penyakit di Formulir 17 | Pencatatan gigitan hewan dan VAR (selaras kode SKDR P) |
| 47 | Antraks | 101 | Hanya kode penyakit | Rendah; lewati dulu |
| 48 | SMPK | 236 | Tidak ada | Sertifikat penyebab kematian (butuh keputusan dokter dan hukum) |
| 49 | Data Kelahiran | 48 | SKL PDF ber-QR | Pengirim kelahiran dan Task akta lahir (aturan AGENTS 8B.G) |
| 51 | TTE | 90 | Tanda tangan PIN dan sidik dokumen | Integrasi TTE nasional (BSrE): tahap lanjut |
| RME | SATUSEHAT RME | 3 | Tidak ada | Akses RME nasional berbasis persetujuan: tahap lanjut |
| VCLAIM | Rujukan Rumah Sakit | 14 | Tidak ada | Lewati (alur rumah sakit) |

## 3. Urutan usulan

1. Pengirim SATUSEHAT rawat jalan dan ANC, nifas, neonatus, imunisasi, kelahiran (alur resmi sudah jelas; butuh akun sandbox).
2. Poli Gigi dengan odontogram (modul klinis berdiri sendiri, tidak butuh data sensitif).
3. Modul Gizi, SDIDTK, dan perluasan skrining PTM (butuh pedoman resmi untuk isi klinis).
4. Modul TB, lalu HIV dengan pagar sensitif.
5. UBM, GHPR dan rabies, alur SHK, registrasi mata dan telinga, PKPR UKS.
6. AMP, MPDN, SMPK setelah keputusan dokter dan hukum.

## 4. Aturan yang berlaku untuk semua usulan

- Isi klinis (butir, ambang, edukasi) hanya dari dokumen resmi di referensi, ditulis ulang, diperiksa dokter Dinkes.
- Penyakit sensitif (TB, HIV, jiwa) mengikuti pagar `rancangan-kader-tandai-rumah.md` dan AGENTS 3.2 dan 11.7.
- Tidak ada kode terminologi di kode Go; tabel berversi di A-Dinkes (AGENTS 10.3).
