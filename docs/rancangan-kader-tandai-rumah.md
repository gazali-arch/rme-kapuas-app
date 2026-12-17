# Rancangan: kader menandai rumah pasien (draf untuk ditinjau)

Status: rancangan, belum ada kode. Usulan Zali (Desember 2026), pagar disetujui Zali. Butir hukum di bawah adalah pemahaman
umum, belum diperiksa bagian hukum Dinkes; nomor pasal sengaja tidak dikutip dan wajib dicek sebelum kode ditulis.

## Tujuan

Kader Posyandu menandai lokasi rumah sasaran dengan memasukkan NIK. Sistem mengaitkan NIK itu dengan kondisi yang sudah tercatat
di RME (mis. hipertensi, diabetes) dan menampilkan peta bagi petugas Puskesmas yang berwenang, tanpa kader mengetahui kondisinya.

## Pagar yang disetujui

| Kelompok | Penandaan oleh kader | Peta rumah |
|---|---|---|
| Hipertensi, DM, lansia, ibu hamil, balita (program PTM, KIA, lansia, gizi) | Boleh | Hanya petugas Puskesmas berwenang |
| TB, HIV, jiwa berat, dan penyakit sensitif lain | Tidak boleh oleh kader | Tidak ada titik rumah; Dinkes hanya angka agregat |

Dasar di aplikasi: AGENTS 11.7 (kader hanya melihat nama, alamat, kode tindakan generik; indikator TB, HIV, ODGJ tidak dipilah
sampai level Posyandu) dan AGENTS 3.2 (kader tidak melihat riwayat obat atau diagnosis sensitif).

## Yang dilihat tiap peran

- **Kader**: memasukkan NIK, mengambil titik GPS rumah (atas persetujuan), memilih kunjungan "pemantauan rutin". Layar hanya
  menampilkan nama, alamat, dan kode tindakan generik (mis. "kunjungan pemantauan"). Tidak ada nama penyakit, program, atau
  hasil pemeriksaan.
- **Petugas Puskesmas berwenang** (pemegang program, kapus): peta titik rumah per kondisi di wilayah Puskesmasnya sendiri.
- **Dinkes**: hanya agregat per desa dengan penyamaran angka kecil (di bawah ambang yang ditetapkan, tampil "kurang dari N").
  Tidak ada titik rumah, tidak ada NIK.

## Alur

1. Pasien sudah terdaftar di RME dengan NIK. Persetujuan penandaan rumah dicatat petugas (tanda tangan elektronik atau
   persetujuan tertulis), tidak diambil kader.
2. Kader memasukkan NIK. Server memeriksa tiga hal: pasien ada, wilayah binaan kader cocok, kondisinya termasuk kelompok yang
   boleh. Ketiganya gagal dengan **satu pesan yang sama** ("NIK tidak dapat ditandai lewat kader. Hubungi petugas Puskesmas") agar
   kader tidak bisa menebak ada tidaknya pasien atau kondisinya.
3. Bila lolos, kader mengambil titik GPS dan menyimpan. Server menyimpan tanda, titik, kader, waktu, dan rujukan persetujuan.
4. RME menambahkan titik ke peta petugas. Kondisi diturunkan oleh server dari data klinis, tidak disalin ke tabel tanda, sehingga
   tidak pernah terkirim ke perangkat kader.

## Data (usulan)

Tabel `penanda_rumah`: `id`, `facility_id`, `patient_id`, `desa_kode`, `titik` (lintang, bujur), `kader_user_id`, `persetujuan_id`,
`dibuat_at`, `dicabut_at`. Tidak menyimpan diagnosis. Pencabutan memakai `dicabut_at` (tanpa hapus). Titik disimpan terenkripsi
atau dibatasi akses baca lewat view khusus.

## Syarat sebelum kode

1. Dasar pemrosesan dan persetujuan pasien (rumusan dari bagian hukum Dinkes).
2. Penilaian dampak pelindungan data (DPIA) untuk pemrosesan data kesehatan dan lokasi rumah.
3. Surat tugas kader dan pernyataan menjaga kerahasiaan.
4. Masa simpan dan prosedur pencabutan persetujuan (titik dihapus dari peta, jejak tetap).
5. Daftar kondisi yang dikecualikan ditetapkan Dinkes dan disimpan sebagai konfigurasi berversi, bukan di kode.
6. Pelatihan kader agar tidak membicarakan penandaan di depan tetangga. Kunjungan itu sendiri dapat membuka rahasia.

## Pengujian wajib

- Kader tidak pernah menerima diagnosis, kode program, atau kelompok kondisi pada respons mana pun (uji isi respons).
- NIK tidak ada, di luar wilayah, dan kelompok terlarang menghasilkan respons identik (isi dan kode status).
- Pembatasan laju pencarian NIK per kader.
- Peta Puskesmas hanya memuat titik wilayahnya sendiri; Dinkes tidak pernah menerima titik rumah.
- Penyamaran angka kecil pada agregat desa.
- Setiap penandaan, pembukaan peta, dan pencabutan tercatat di `audit_logs` dengan peran aktif.
- Titik rumah tidak masuk ekspor Excel atau PDF.

## Perlu konfirmasi Dinkes

1. Ambang penyamaran angka kecil.
2. Siapa pemegang program yang boleh melihat peta rumah di Puskesmas.
3. Bentuk persetujuan (tertulis atau elektronik) dan siapa yang mengambilnya.
4. Apakah kader memakai HP sendiri; bila ya, apakah titik GPS boleh tersimpan sementara di perangkat (mode tanpa sinyal).
