# Hasil membaca playbook yang tersisa dan pemeriksaan seluruh repo referensi

Disusun dari pembacaan `rme-kapuas-referensi` (teks playbook, berkas `.md` terminologi, 34 koleksi Postman, `variabel-resource`,
`repo-terkait`). Bahan acuan, bukan keputusan. Hal yang belum pasti ditulis "perlu konfirmasi".

## 1. Temuan terpenting: banyak yang dicari ternyata sudah ada

| Sumber di referensi | Isi yang ternyata ada | Dipakai untuk |
|---|---|---|
| `satusehat/postman/*.json` (34 koleksi resmi) | Daftar lengkap variabel per use case (nama request = nama variabel) dan contoh payload FHIR berkode (LOINC, SNOMED, kode Kemenkes) | Kode keadaan gigi yang hilang dari lampiran Gigi, hasil TCM TB (lampiran TB Tabel 11 hilang), daftar variabel HIV, UBM, rabies, SMPK, data kelahiran, rujukan, TTE, geriatri, mata, telinga, anthrax |
| `satusehat/terminologi/*.md` | Versi teks bersih lampiran: ANC (termasuk Tabel 3 "Pemetaan Perubahan Kode"), Imunisasi, MCU, Rujukan (4 lampiran), Resume Medis Rawat Jalan, matriks peresepan, LOINC | Kode ANC tambahan, kode rujukan |
| `satusehat/terminologi/lampiran-standar-terminologi-satusehat-v12.0.md` | 541 KB daftar kode per elemen FHIR (Organization, Location, Encounter, Procedure, dan seterusnya) | Acuan kode umum saat bridging |
| `satusehat/interoperabilitas/variabel-resource/*.csv` | Variabel resource Resume Medis Rawat Jalan, IGD, Rawat Inap | Perbandingan variabel |
| `repo-terkait/web-kesehatan-lansia/` | Aturan skor geriatri yang pasti (IMT, tensi, GDS, SKILAS, Barthel, IADL Lawton, SARC-CalF, RAPUH, Mini-Cog, AD8, GDS-4, MNA-SF, SPPB) | Klaster 3 Lansia |
| `repo-terkait/pkp-puskesmas/` | Katalog indikator resmi PKP 2026 (Klaster 1 sampai 5) | Kode indikator PWS dan jembatan e-PKP |

Tiga PDF playbook (Zoonosis GHPR/Rabies, UBM, HIV) hanya menyimpan halaman pengantar (3 sampai 4 halaman); isi tabel variabelnya tidak
tersimpan. Variabelnya tetap dapat dibaca dari koleksi Postman masing-masing. Playbook Modul HIV v1.0 (`playbook-modul-hiv-v1-0`) tersimpan
lengkap (sekitar 12.000 baris teks).

## 2. Koreksi atas laporan saya sebelumnya

- ANC Tabel 3 ("Pemetaan Perubahan Kode") **ada** di `anc-lampiran-terminologi.md`. Saya sebelumnya menulis "tidak tersimpan di PDF" karena hanya
  membaca PDF. Tabel itu memuat kode SNOMED terbaru untuk variabel ANC (kepala terhadap PAP, presentasi, jumlah janin, letak janin).
  Belum saya salin ke CSV.
- Hasil TCM TB: kode **ada** di contoh payload Postman TB. Sudah disalin ke `tb-tcm-satusehat.csv` (lihat bagian 4).
- Empat kode keadaan gigi (anomali, gigi non-vital, sisa akar, karies): **ada** di contoh payload Postman Gigi. Sudah disalin (bagian 4).
- Lampiran Gigi nomor 4 dan 5 memang tetap tidak ada kodenya di PDF. Enam singkatan kondisi gigi (sou, une, pre, non, cfr, mis) dan `frm`
  belum punya kode: tidak muncul di contoh Postman, jadi tidak boleh ditebak.

## 3. Kesenjangan menurut playbook

Status aplikasi: **ada** (tercatat), **sebagian**, **belum**.

| Playbook | Variabel penting menurut playbook atau Postman | Status di aplikasi | Catatan dan sumber |
|---|---|---|---|
| INC | Usia kehamilan, G/P/A, kala I sampai IV, APGAR 1/5/10 menit (5 komponen), berat dan panjang lahir, lokasi lahir, IMD, diagnosis ICD-10 | **Ada** (`data/poned/catatan-persalinan.csv`, 66 butir; `bayi.csv`) | Kode APGAR dan kala belum dipetakan; lampiran INC (`teks/lampiran-inc.txt`) |
| PNC | Tekanan darah, nadi, suhu, napas, perdarahan dan jumlahnya, kondisi perineum, infeksi luka, payudara, kontraksi uterus, warna dan bau lokhia, produksi ASI, BAK, BAB, konseling, rujukan | **Sebagian**: `nifas.csv` berisi 13 butir daftar tilik, belum angka dan pilihan terstruktur (suhu, nadi, napas, warna lokhia, bau, BAK, BAB, produksi ASI) | Variabel lengkap di `playbook-postnatal-care-pnc.txt` Tabel 2 (49 variabel) dan Postman 08 |
| Neonatus | Jam lahir, anak ke, usia gestasi, MTBM, BB/PB/LK lahir, HB0, vitamin K, tali pusat, salep mata, IMD, APGAR, golongan darah, rhesus, resusitasi, kanguru, pemeriksaan fisik per organ (kulit, kepala, mata, mulut, perut, punggung, anus, genital), SHK, ASI eksklusif, kelas ibu balita | **Sebagian** (`neonatal.csv`, `bayi.csv`) | Postman 09 (98 request) |
| SHK | Fasyankes asal sampel, tanggal ambil dan kirim sampel, jenis sampel, kelayakan sampel, kelainan bawaan, bayi sakit, obat bayi, obat anti-tiroid ibu, transfusi ibu, urutan kirim, hasil TSH dan FT4 (awal dan konfirmasi), diagnosis hipotiroid kongenital | **Sebagian**: status sampel (diambil, dikirim) pada catatan persalinan dan batas umur sampel 48 sampai 72 jam; belum data sampel, riwayat bayi dan ibu, hasil TSH dan FT4 | `playbook-skrining-hipotiroid-kongenital-shk.txt` (53 variabel), Postman 10; terkait rujukan spesimen ke lab rujukan |
| Data Kelahiran | Berat, panjang, lokasi, penolong, jam lahir, anak ke, golongan darah, tanggal lapor, dokumen (buku nikah, surat keterangan lahir, surat kuasa), tugas akta lahir | **Sebagian**: `bayi.csv` bagian `skl` (nama bayi, nama dan NIK ayah, pekerjaan, saksi) | `data-kelahiran-integrasi.md`, Postman 49; bridging ke Dukcapil belum ada |
| Kematian Maternal dan Perinatal (MPDN) | Umur dan tanggal meninggal, masa kematian ibu, dugaan sebab (ICD-MM atau ICD-PM), tempat meninggal, G/P/A, jenis kematian anak, maserasi, kelainan bawaan, berat lahir, cara persalinan | **Belum** (hanya data rekap formulir laporan) | ICD-MM dan ICD-PM ada di `master-data/terminologi/icd/`; Postman 11 |
| SMPK (sertifikat medis penyebab kematian) | Cara mati, DOA, penyebab langsung (a) sampai (d), kondisi lain berkontribusi, kehamilan berkontribusi, operasi 4 minggu terakhir, dasar diagnosis, autopsi, penyebab eksternal | **Belum** | Postman 48 (52 request), `playbook-sertifikat-medis-penyebab-kematian-smpk.txt` (218 baris); perlu keputusan siapa penanda tangan |
| Rujukan Pasien | Jenis rujukan (6 kode), transportasi (6), rencana rawat (5), kelompok layanan, kondisi tiba, NRS/BPS/NIPS, GCS, pemeriksaan fisik per organ, lab, radiologi | **Sebagian**: surat rujukan sudah ada di modul dokumen (`internal/modules/dokumen/rujukan.go`); variabel terstruktur menurut playbook dan SISRUTE belum | `rujukan-lampiran-terminologi.md` memuat kodenya (belum disalin); Postman 30 (111 request) |
| Rujukan Spesimen | Sudah dipakai Labkesda | **Ada** | Tidak diulang |
| Farmasi | Resep non-racik, racikan DTD dan non-DTD, tetes mata, pengkajian resep, dispensing, jumlah kebutuhan dan tersedia | **Ada** (apotek) | Kode resep di `peresepan-matriks-skenario-resep-dispense.md` |
| TTE | Consent umum, persetujuan tindakan, anestesi, aborsi, DNR, pulang APS, layanan jenazah, resume medis, e-resep, SPRI, Provenance, Task | **Belum** | Postman 51 (81 request); tanda tangan pemeriksa sekarang memakai PIN, bukan TTE tersertifikasi |
| HIV | Status hamil, kelompok populasi, faktor risiko, tanda IMS, tes serologis R1 sampai R3, EID, viral load, TPHA, RPR, VDRL | **Belum** (sengaja ditahan: data sensitif) | Postman 36 (123 request), `playbook-modul-hiv-v1-0.txt`; aturan AGENTS: tidak ke portal pasien dan publik |
| UBM (berhenti merokok) | Usia dan lama merokok, jenis rokok, jumlah batang, Fagerstrom, Penn-State, kadar CO napas, kotinin urin, kesiapan dan motivasi, rencana tanggal, terapi, program intensif (CarePlan, Goal), efek putus zat | **Belum**; hanya butir skrining "berhenti merokok" di PTM | Postman 43 (145 request) |
| Zoonosis GHPR/Rabies | Hewan penggigit, penyebab, cuci luka, riwayat gigitan dan VAR, skrining luka wajah dan tangan, SAR, VAR hari 0, 7, 21 sampai 28, rawat inap | **Belum** (hanya pelaporan formulir rekap) | Postman 46 (44 request); jadwal VAR perlu dari juknis rabies, bukan dikarang |
| Anthrax | Eskar, ascites, limfadenopati aksila, edema skrotum, LCS, faktor risiko | **Belum** (prioritas rendah) | Postman 47 |
| PKPR luar gedung | Status gizi (IMT/U), tekanan darah, tajam penglihatan, buta warna, tes berbisik, kebugaran 1000 m dan 1600 m, gigi dan mulut, SDQ (emosional, perilaku, hiperaktivitas, teman sebaya, prososial), risiko napza, Hb dan TTD, merokok | **Sebagian** lewat CKG Sekolah (`ckg-sekolah.csv`); belum bentuk PKPR | Postman 16 (64 request); `playbook-pelayanan-kesehatan-peduli-remaja-pkpr-luar-gedung.txt` |
| Tumbuh Kembang | Berat, tinggi, LiLA, lingkar kepala, kenaikan BB adekuat, SDIDTK, ASI eksklusif, MPASI, gangguan tumbuh kembang | **Sebagian** (CKG balita, `ckg-balita.csv`) | Postman 15; juknis SDIDTK ada di `juknis/sdidtk/` |
| Geriatri | MiniCog, CDT, AMT, AD8-INA, SPPB, MNA-SF, GDS-4, Barthel, IADL, RAPUH, SARC-CalF, visus, pendengaran | **Sebagian** (SKILAS dan AKS saja) | Aturan skor sudah ada di `repo-terkait/web-kesehatan-lansia/medical-scoring.ts` (perlu keputusan: instrumen depresi GDS-4 atau GDS-15, lihat `repo-terkait/RINGKASAN-TEMUAN.md`) |
| Registrasi Mata dan Telinga | Visus, tenometri, refleks fundus, kacamata; ambang dengar, tipe gangguan dengar, riwayat NICU | **Belum** | Postman 31 dan 32 |
| MCU | Variabel pemeriksaan kesehatan berkala | **Belum** | `mcu-lampiran-terminologi.md`, `mcu-riwayat-perubahan.md`, `playbook-medical-check-up-mcu.txt` (290 baris) |
| Klaim BPJS dan swasta | Variabel klaim | **Sebagian** (`klaimjkn`) | Postman 26 (610 request); VCLAIM masih perlu akun |

## 4. Yang sudah dikerjakan dari temuan ini (cabang `feat/isi-celah-dari-postman`)

- `gigi-kondisi.csv`: kode anomali (OV000091), gigi non-vital (OV000092), sisa akar (OV000093), karies (SNOMED 80967001), diambil dari contoh payload
  Postman Gigi (observasi "Tooth finding" 278544002). Kolom `lampiran_satusehat` bertulis "Postman Gigi". Sumbernya contoh, bukan lampiran; perlu
  dicocokkan bila lampiran Gigi nomor 4 dan 5 tersedia.
- `tb-tcm-satusehat.csv`: lima pilihan hasil TCM di layar TB, dengan urutan Observation yang dikirim (deteksi MTB LOINC 88874-3, lalu mutasi rpoB 89372-7 dan
  interpretasi rifampisin X099770, X099771, X099772). Pilihan layar "Tidak ada hasil, error, atau invalid" menggabungkan tiga keadaan yang di SATUSEHAT
  berbeda kode (LA15841-2, error, OD000001), jadi tidak dipetakan; perlu keputusan apakah layar dipecah.

## 5. Usulan urutan berikutnya (perlu persetujuan Zali)

1. PNC dan Neonatus: ubah daftar tilik menjadi isian terstruktur (nilai dan pilihan sesuai playbook), karena Klaster 2 KIA dan target PWS bergantung padanya.
2. Salin kode rujukan (`rujukan-lampiran-terminologi.md`) dan kode ANC Tabel 3 ke CSV, sama seperti padanan yang sudah ada.
3. Tentukan sikap untuk modul yang belum ada: UBM, rabies, SMPK, MPDN, HIV, mata dan telinga. Semuanya butuh keputusan program atau Dinkes lebih dulu
   (siapa pencatat, data sensitif, dan juknis program), bukan hanya variabel.
4. Tunggu akun sandbox SATUSEHAT sebelum menyusun payload; koleksi Postman di atas bisa dipakai menguji begitu akun ada.

## 6. Hal yang perlu konfirmasi

- Contoh payload Postman belum diverifikasi terhadap versi terbaru di workspace Kemenkes (lihat `satusehat/postman/README.md`).
- Tanggal sunting pada beberapa lampiran tertulis November 2026 (mungkin salah ketik di sumber).
- Playbook Zoonosis, UBM, dan HIV (PDF pendek) perlu disimpan ulang dari situs SATUSEHAT dengan tab "Modul" terbuka bila ingin tabel variabel resminya.
