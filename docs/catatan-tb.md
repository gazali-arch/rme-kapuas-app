# TB: skrining dan pencatatan

Sumber: PNPK Tata Laksana Tuberkulosis 2019 (repo referensi `juknis/tb/`, hlm. cetak 14-24). Buku Saku TBC Anak 2024 dan Juknis TBC RO 2024 sebagian besar berupa gambar sehingga isinya belum dipakai.

## Yang dibuat (tahap 1)
Bagian "Skrining dan pencatatan TB" pada layar pemeriksaan (terbuka otomatis bila ada diagnosis ICD-10 A15-A19 atau bagian sudah diisi):
- Gejala utama (batuk 2 minggu atau lebih, berdahak, bercampur darah, nyeri dada, sesak) dan gejala lain; kontak serumah.
- Pemeriksaan bakteriologis (TCM, BTA, rujuk TCM, biakan), hasil TCM, hasil BTA, foto toraks (ringkas).
- Status HIV, klasifikasi kasus, tanda sudah dicatat di SITB.
- Peringatan lunak saat menyelesaikan pemeriksaan: bakteriologis belum dicatat, TCM rifampisin resistan (alur TB RO), TCM indeterminate (ulang TCM; bila sama beri OAT lini 1, biakan, uji kepekaan), status HIV belum dicatat (Standar 14), klasifikasi dan tanda SITB belum diisi.

## Peran RME dan SITB
Pencatatan resmi kasus TB ada di SITB (Sistem Informasi Tuberkulosis) yang dikelola pengelola program TB. RME hanya pencatat sementara pasien TB yang berkunjung ke Puskesmas. Bridging ke SITB direncanakan kemudian; belum ada spesifikasi API SITB di repo referensi.

**Daftar pasien TB** (`/rme/poli/tb`, tautan "Pasien TB" di antrean poli): kunjungan terduga atau pasien TB pada rentang tanggal (bawaan: bulan berjalan), lengkap dengan NIK, hasil TCM/BTA, status HIV, dan penanda SITB, supaya petugas dapat menyalin ke SITB. Data sensitif: hanya peran pemeriksa (dokter, dokter gigi, perawat, bidan, nakes Pustu di desanya), hanya Puskesmas sendiri, dan pembukaan daftar tercatat pada audit.

## Penyesuaian dengan Playbook SATUSEHAT Tuberkulosis (Desember 2026)
Playbook (repo referensi `satusehat/interoperabilitas/playbook-tuberkulosis.pdf`, disunting 15 Desember 2024) memakai identifier SITB pada contoh uji
(`http://sys-ids.kemkes.go.id/sitb/{org-id}`), sehingga jalur bridging ke SITB kemungkinan lewat SATUSEHAT. Variabel tambahan yang kini dicatat:
klasifikasi riwayat pengobatan, lokasi anatomis, riwayat DM, status kehamilan, kode unik TCM, uji tuberkulin, skoring TBC anak, imunisasi BCG,
tanggal edukasi tes HIV, panduan OAT dan tanggal mulai (ditetapkan dokter), hasil akhir pengobatan dan tanggalnya. Pilihan riwayat pengobatan dan hasil
akhir mengikuti PNPK TB 2019. Belum dicatat: kriteria terduga TB dan terduga RO (QuestionnaireResponse), hasil TCM XDR, LPA, biakan, uji kepekaan, PCR,
register laboratorium (nomor, dokter pengirim, tanggal), bentuk OAT, dan data dosis harian. Kode terminologi tiap variabel ada pada playbook dan
belum dipetakan.

## Sengaja tidak dibuat
- Dosis OAT, rejimen, TPT, dan skoring TB anak. Tabelnya bukan teks yang terbaca andal, dan harus ditetapkan dokter atau juknis resmi.
- Order TCM dan BTA ke laboratorium. Katalog lab aplikasi baru memuat pemeriksaan PoCT; TCM dan BTA perlu keputusan tingkat laboratorium dan alat di tiap Puskesmas.

## Perlu konfirmasi
1. Petugas pengelola TB Puskesmas (peran `koordinator_program`) saat ini hanya punya izin pengaturan, sehingga belum dapat membuka daftar pasien TB. Perlu keputusan Dinkes apakah izin itu diberikan, mengingat data TB sensitif.
2. Kunjungan kontrol pasien TB yang sedang berobat tetap memicu peringatan lunak bila diagnosis TB dipilih. Bila mengganggu, Dinkes dapat menetapkan syaratnya.
3. Spesifikasi bridging SITB (format data, otentikasi) dari pengelola program TB atau Kemenkes.
4. Alur mangkir, investigasi kontak, dan TPT belum ada.
5. TB anak dan TB RO: perlu berkas teks (OCR) agar dapat dipelajari.
