# Data klinis contoh

- `template-soap-contoh.csv` dan `paket-resep-contoh.csv`: **CONTOH untuk menguji layar**. Disusun oleh agen AI dari pengetahuan umum,
  **belum ditinjau dokter** dan bukan pedoman klinis. Isi sebenarnya harus ditetapkan dokter Puskesmas/Dinkes dengan
  format kolom yang sama (kolom `edukasi` berisi pilihan dipisah titik koma).
- Obat memakai kode KFA template (92xxxxxxx) sesuai matriks peresepan SATUSEHAT (peresepan 92, pengeluaran 93).
- Dosis di berkas ini hanya contoh dewasa.
- `frasa-cepat.csv`: pilihan frasa umum (chip) dan teks "normal" untuk temuan fisik. Petugas tinggal klik; teks tetap bisa diubah atau diganti
  sepenuhnya. Frasa bukan diagnosis dan bukan saran klinis. Kolom: `kolom` (nama isian), `label`, `teks`, `jenis` (`frasa` atau `normal`).
- `template-soap-contoh.csv` kini dirangkum dari KMK 1186/2022 dan, untuk hipertensi dan DM tipe 2, KMK 1936/2022 yang menggantikan bagiannya (kolom `sumber` memuat halaman). Tetap CONTOH sampai ditinjau dokter.

- `vaksin-program.csv`: daftar vaksin program imunisasi nasional untuk pilihan pada Kunjungan Sehat. Kolom `kode`
  adalah kode internal aplikasi, **bukan** kode KFA/CVX. Pemetaan KFA dan CVX (AGENTS 8B.G.2, 10.3) disimpan di tabel
  terminologi berversi yang dikelola A-Dinkes dan menyusul bersama bridging SATUSEHAT.

- `ambang-ckg.csv`: ambang klasifikasi hasil Cek Kesehatan Gratis dewasa dan lansia menurut KMK HK.01.07/MENKES/84/2026
  (Juknis CKG), Tabel 5.3–5.5. Nilai `min`/`max` dalam **persepuluhan** satuan (IMT 18,5 = 185; TD 130 mmHg = 1300;
  GDS 140 mg/dL = 1400; Hb 12,0 g/dL = 120; lingkar perut 90 cm = 900) agar klasifikasi memakai bilangan bulat.
  Kolom `versi` dinaikkan bila juknis berubah. Tekanan darah memakai kategori tertinggi dari sistolik dan diastolik
  ("dan/atau"). GDS dinilai dari pemeriksaan ulang bila pemeriksaan pertama ≥140 mg/dL. GDP (gula darah puasa, usia
  40 tahun ke atas) dinilai tersendiri. Seluruh angka dicocokkan dengan versi Word juknis (tabel terbaca utuh).
  Obesitas II ditulis "IMT > 30" di juknis; IMT tepat 30,0 dimasukkan ke Obesitas II agar tidak ada celah dengan Obesitas I (25–29,9).
  `tindak_lanjut` adalah ringkasan; keputusan klinis tetap pada dokter.

- `skilas.csv`, `aks.csv`, `aks-kategori.csv`: Skrining Lansia Sederhana (SKILAS, 6 domain kapasitas intrinsik) dan
  Skrining Aktivitas Kehidupan Sehari-hari (AKS, skor 0–20) dari Buku Kesehatan Lanjut Usia Kemenkes 2025 halaman 15–16
  (`rme-kapuas-referensi/juknis/buku-pasien/`), dipakai pada CKG lansia (KMK 84/2026 Bab II.E.4). Kalimat pertanyaan
  SKILAS diringkas tanpa mengubah maksud; `positif_jika` adalah jawaban yang menandai penurunan kapasitas. Kategori AKS:
  20 mandiri, 12–19 ringan, 9–11 sedang, 5–8 berat, 0–4 total.

- `antropometri-anak-2020.csv`: Standar Antropometri Anak, lampiran Permenkes 2/2020 (16 tabel, 1.190 baris; salinan
  `rme-kapuas-referensi/master-data/antropometri/`, lihat README di sana untuk cara ekstraksi dan satu koreksi manual).
  Dibaca paket `internal/antropometri`. Nilai dibandingkan dalam persepuluhan. Batas kategori mengikuti bunyi lampiran:
  sisi bawah memakai "<" (mis. "-3 SD sd <-2 SD"), sisi atas memakai ">" (mis. "> +1 SD sd +2 SD"). Panjang/tinggi
  untuk BB/PB dan BB/TB dibulatkan ke 0,5 cm terdekat. Umur 24 bulan memakai tabel 24–60 bulan. Koreksi cara ukur
  0,7 cm: di bawah 24 bulan diukur berdiri ditambah, mulai 24 bulan diukur telentang dikurangi.
- `status-gizi-anak.csv`: kategori status gizi per kelompok indeks (zona SD -3, -2, 0 = -2 s.d. +1 SD, 1, 2, 3) dan
  ringkasan tindak lanjut KMK 84/2026 Tabel 5.2. Kelompok `imt_u_balita` (0–60 bulan) dan `imt_u_anak` (61 bulan ke atas).
  Pada balita, IMT/U hanya dinilai bila BB/U atau BB/PB/BB/TB menunjukkan risiko berat badan lebih (sesuai Tabel 5.2).
  Kategori "Tinggi" (> +3 SD PB/U atau TB/U) tidak ditandai abnormal; catatan lampiran menyarankan rujukan Sp.A bila
  diduga gangguan endokrin.
- `ckg-balita.csv`: pemeriksaan pilihan CKG balita dan anak prasekolah (lingkar kepala dengan grafik Buku KIA, TDD,
  telinga, mata, gigi, TB, kusta, skabies, frambusia, status imunisasi) dengan rentang umur (tahun) dan tindak lanjut
  dari Tabel 5.2. `wajib=tidak` untuk status imunisasi karena diisi orang tua di SATUSEHAT Mobile atau Chatbot WA.
- `ambang-ckg.csv` baris `kpsp`, `hb_anak`, `gds_anak`: KPSP dalam persepuluhan jumlah jawaban Ya (9–10 sesuai umur,
  7–8 meragukan, 6 atau kurang kemungkinan penyimpangan; Buku Bagan SDIDTK), Hb anak normal ≥11 g/dL, GDS anak
  (Tabel 5.2). M-CHAT-R/F tidak dimuat karena memerlukan lisensi pemegang hak cipta (Robins, Fein, & Barton).

- `lab-pemeriksaan.csv`: pemeriksaan laboratorium yang dapat dipesan. Nilai rujukan dan batas kritis dalam
  persepuluhan satuan, masih **CONTOH** yang perlu ditetapkan laboratorium sesuai alat dan reagen. Kolom `tarif`
  menunjuk kode di `data/tarif/tarif-puskesmas.csv` untuk usulan Kasir. Kolom `poct` menandai pemeriksaan yang dikerjakan
  Pustu (Pedoman Kerja Pustu 2024 hlm. 346), `sensitif` menahan hasil dari verifikasi QR publik, dan `abnormal` menandai
  pilihan hasil kualitatif yang bermakna abnormal. Kode LOINC kosong bila belum ada di referensi.

- `tindakan.csv`: tindakan medis yang dapat dicatat terstruktur di layar pemeriksaan. Kolom `icd9cm` untuk
  `Procedure.code` SATUSEHAT, `kptl` diambil dari pemetaan resmi *Mapping kode ICD 9 CM - KPTL v3.0* (Kemenkes,
  Agustus 2026; `rme-kapuas-referensi/master-data/terminologi/kptl/`), `tarif` menunjuk kode tarif Perda Kab. Kapuas
  No. 1/2024. Huruf `x` pada kode KPTL adalah posisi modifier yang tidak ditentukan, sesuai berkas resmi. Baris dengan
  `kptl` kosong belum punya padanan yang tepat di pemetaan resmi (alasannya di `keterangan`) dan perlu dikonfirmasi
  ke tim terminologi SATUSEHAT. Daftar ini awal (34 tindakan umum Puskesmas) dan dapat ditambah lewat code review.
  Bila pemetaan resmi ICD-9-CM ke KPTL menunjuk tindakan lain (mis. 97.71 ke "Lepas implant intrauterin", 38.93 ke
  PICC), kolom `kptl` diambil langsung dari daftar KPTL v2.0 untuk tindakan yang sama, dan sumbernya ditulis di
  `keterangan`. Diagnosis KB memakai ICD-10 WHO kelompok Z30 (mis. Z30.1 pemasangan AKDR, Z30.4 pengawasan obat
  kontrasepsi, Z30.5 pengawasan AKDR, Z30.8 manajemen kontrasepsi lain), bukan ICD-10-CM Amerika (Z30.013, Z30.42, dst.).
- `mtbs-klasifikasi.csv`: 66 klasifikasi per bagian MTBS/MTBM dari Bagan MTBS 2022 (`rme-kapuas-referensi/juknis/mtbs/bagan-mtbs-2022.pdf`). Kolom: `versi`, `domain` (kode di `mtbs-domain.csv`), `kode`, `nama`, `halaman` (halaman cetak bagan). Hanya nama klasifikasi; warna, kriteria, dan tindakan belum dimasukkan.
- `ptm-skrining.csv`: 16 butir skrining paket layanan dewasa dan lansia di Pustu (Pedoman Kerja Pustu 2024 hlm. 218, 223, 226, 230). Kolom: `versi`, `kode`, `label`, `jenis` (`ukur` = dihitung dari pengukuran, `catat` = hasil dicatat petugas), `halaman`, `sumber`.
- `kunjungan-rumah.csv`: pilihan isian kunjungan rumah khusus nakes Pustu (Pedoman Kerja Pustu 2024 hlm. 375–380). Kolom: `versi`, `jenis` (`alasan`, `kelompok`, `kegiatan`, `hasil`, `tindak`), `kode`, `teks`, `halaman`, `sumber`.

## skdr-aturan.csv
Aturan peringatan wabah SKDR per kode penyakit Formulir 17 (W2), dari Pedoman SKDR 2023 Lampiran 3 (hlm. 82-86). Jenis `naik`: kasus
minggu ini minimal `ambang` kali minggu lalu; jenis `kasus`: minimal `ambang` kasus minggu ini. Pembanding adalah minggu sebelumnya
(keputusan Zali, Desember 2026). Seluruh baris `diverifikasi=belum`: peringatannya tampil dengan tanda "Aturan usulan" sampai petugas
surveilans Dinkes memeriksa. Penyakit yang kriterianya bukan hitungan sederhana (G jaundis klaster, Q antraks, R, S, T, U, V, W, Y, Z,
AC) belum diisi dan perlu aturan dari Dinkes. Syarat tambahan jenis `naik`: minimal `ambang` kasus pada minggu ini (perlu konfirmasi).

- `gigi-kondisi.csv`: daftar singkatan odontogram dari Panduan Rekam Medis Kedokteran Gigi (Kemenkes dan PDGI, 2015) hlm. 17-19; kolom `halaman` adalah nomor halaman cetak. `rct` dan `fis` dikelompokkan sebagai restorasi dan `pon` sebagai protesa menurut urutan panduan.

- `ptm-interpretasi-satusehat.csv`: padanan interpretasi pengukuran PTM ke kode SATUSEHAT (SNOMED, HL7 v3 ObservationInterpretation,
  clinical-term Kemkes) dari Lampiran Terminologi Skrining PTM (disunting 19 November 2024), Tabel 1–12, 22, dan 25. Rentang
  memakai persepuluhan satuan dan **mengikuti lampiran SATUSEHAT, bukan ambang klinis layar** (`ambang-ckg.csv`). Keduanya
  berbeda untuk IMT (lampiran: normal 18,5–25, gemuk 25,1–27, obese ≥27,1) dan GDP di bawah 70 mg/dL (tidak ada kode). Berkas
  ini dipakai nanti pada bridging. Belum tercakup: tekanan darah (Tabel 4, rentang sistolik/diastolik gabungan, perlu konfirmasi
  aturan penentuan), Tabel 13–20 (asam urat dan lainnya, tidak tersimpan di PDF), Tabel 21 dan 23–24 (bukan rentang angka).

- `mtbs-padanan-satusehat.csv`: padanan klasifikasi MTBS (`mtbs-klasifikasi.csv`) ke kode SATUSEHAT dari Lampiran Terminologi
  Manajemen Terpadu Balita Sakit, Tabel 1–9. Kolom `kondisi` terisi bila satu klasifikasi punya beberapa kode (demam menurut
  endemisitas malaria, campak menurut lokasi komplikasi). Klasifikasi tanpa baris memang tidak ada di lampiran (gawat, batuk,
  anemia, infeksi, ikterus, berat badan dan ASI). `HIV_S_3` ("Mungkin bukan infeksi HIV") tidak dipetakan karena lampiran hanya
  memuat "Bukan infeksi HIV" untuk bayi muda; perlu konfirmasi.

- `gizi-interpretasi-satusehat.csv` dan `gizi-kode-satusehat.csv`: padanan asuhan gizi ke kode SATUSEHAT dari Lampiran Terminologi
  Gizi (disunting 19 November 2024). Berkas pertama memuat rentang angka (skor skrining risiko malnutrisi, LiLA balita dan ibu
  hamil, IMT dewasa, lingkar pinggang, berat badan menurut umur 0–5 tahun, IMT sebelum hamil) dengan kolom sama seperti
  `ptm-interpretasi-satusehat.csv`. Satuan nilai: skor bulat; kg/m2 dan cm persepuluhan; z-score dikali 100 (-3,01 = -301).
  Berkas kedua memuat pilihan berkode (riwayat penurunan berat badan, target kenaikan berat badan hamil, pitting edema, asupan saat
  sakit, 37 diagnosis gizi dengan kode IDNT, jenis diet, bentuk makanan, rute enteral, riwayat penyakit, gangguan konsumsi, tanda
  komplikasi balita, MP-ASI, kesadaran, formula gizi buruk, pemeriksaan gizi buruk). `teks_lampiran` disalin dari lampiran; kolom
  `kunci_app` menghubungkan target kenaikan berat badan hamil ke kategori di `kenaikan-bb-hamil.csv` (rentang kg dan IMT cocok).

- `tb-kode-satusehat.csv`: padanan pilihan bagian TB ke kode SATUSEHAT dari Lampiran Terminologi Tuberkulosis (disunting 8 September 2024),
  Tabel 1–10 dan 17–21 (169 kode: asal rujukan, riwayat pengobatan, kriteria terduga TB RO, jenis pemeriksaan, jenis contoh uji,
  hasil mikroskopis, paduan OAT dan 76 paduan pengobatan, tujuan perjanjian, hasil akhir pengobatan). Kolom `kunci_app` diisi hanya
  bila pilihan itu sama satu lawan satu dengan pilihan layar TB (`Opsi*TB` di `tb.go`); pemuat menolak kunci yang tidak ada di layar.
  Teks lampiran disalin apa adanya. Aplikasi hanya mencatat sementara pasien TB (pencatatan resmi di SITB); berkas ini tidak menetapkan
  klasifikasi atau paduan OAT.

- `neonatus-interpretasi-satusehat.csv` dan `status-gizi-anak-satusehat.csv`: padanan dari Lampiran Terminologi Neonatus (Tabel 1–4).
  Berkas pertama memuat rentang berat badan lahir (gram, bilangan bulat) dan z-score (dikali 100) untuk BB/U, PB/U atau TB/U, dan
  BB/PB atau BB/TB, berkolom sama dengan `ptm-interpretasi-satusehat.csv`. Berkas kedua menghubungkan kategori status gizi anak di
  `status-gizi-anak.csv` ke kode lampiran; pemuat menolak kategori atau kode yang tidak ada. IMT/U tidak ada di lampiran ini.

- `imunisasi-jenis-satusehat.csv` dan `kipi-gejala-satusehat.csv`: padanan dari Lampiran Terminologi Imunisasi SATUSEHAT. Berkas pertama memuat
  24 jenis imunisasi dengan kelompok CVX (Tabel 2; DPT-HB-Hib punya tiga kelompok dipisah `;`) dan nama CVX (Tabel 3, hanya lima jenis).
  Kolom `kode_app` menghubungkan jenis ke vaksin di `vaksin-program.csv` (pemuat menolak kode yang tidak ada). Kode KFA produk (Tabel 1)
  tidak disalin karena lampiran menyebutnya hanya contoh. Berkas kedua memuat 58 gejala KIPI (Lampiran 5).

- `anc-komplikasi-icd10.csv`: 59 kode ICD-10 komplikasi atau penyulit kehamilan dari Lampiran Terminologi ANC SATUSEHAT (disunting 1 November 2024),
  Tabel 2. Kolom `trimester` bernilai `1` atau `2-3` sesuai lampiran. Pemuat menolak kode yang tidak ada di `data/terminologi/icd10.csv`.

- `rujukan-kode-satusehat.csv`: 42 kode dari Lampiran Terminologi Rujukan SATUSEHAT (`rujukan-lampiran-terminologi.md`), Tabel 1–4: jenis permintaan rujukan (6),
  transportasi rujukan (6), kategori rencana rujukan (5), dan kelompok layanan (25). Kolom `kunci_app` (bentuk `isian=pilihan`) menghubungkan
  transportasi ke pilihan "Transportasi rujukan" pada catatan persalinan (`data/poned/catatan-persalinan.csv`); uji memeriksa kunci itu ada di sana.
- `anc-pemetaan-kode-v11.csv`: Lampiran Terminologi ANC Tabel 3 (pemetaan perubahan kode versi 1.0 ke 1.1): kepala terhadap PAP, presentasi, jumlah janin,
  letak janin, dan IMT sebelum hamil. Kirim kode versi 1.1 (SNOMED CT); kode versi 1.0 disimpan apa adanya hanya untuk membaca data lama.

- `nifas-neonatus-isian.csv`: isian terstruktur hasil pemeriksaan nifas (16 isian, kode `pnc_*`) dan neonatal (28 isian, kode `neo_*`) pada
  Kunjungan Sehat, mengikuti Playbook SATUSEHAT PNC (Tabel 2 dan 5) dan Neonatus beserta contoh payload Postman-nya (kolom `sumber`). Kolom
  `jenis`: `angka` (bilangan bulat, `min` dan `maks`), `desimal` (satu angka di belakang koma; `min` dan `maks` dalam persepuluhan),
  `pilihan` (daftar dipisah `;`), `tanggal` (`min` 0 = tidak boleh di masa depan, `maks` = batas hari ke belakang untuk pemeriksaan
  kewajaran), `jam` (JJ:MM), `teks` (`maks` = panjang maksimum). Rentang adalah pemeriksaan kewajaran penulisan, bukan ambang klinis.
  Daftar tilik layanan (`data/poned/nifas.csv`, `data/kia/neonatal.csv`) tetap dipakai untuk mencatat layanan yang diberikan dan untuk klaim.
