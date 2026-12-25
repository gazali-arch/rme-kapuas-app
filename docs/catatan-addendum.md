# Catatan: Addendum rekam medis rawat jalan

Status: perbaikan pemblokir uji coba (branch `feat/p1-addendum-rekam-medis`). Rujukan: AGENTS.md 3.3 dan 7.4, PMK 24/2022,
`docs/catatan-jejak-tanpa-isi.md`, `docs/catatan-akses-hiv.md`.

## Masalah

Pemeriksaan rawat jalan yang diselesaikan dengan PIN terkunci (`pemeriksaan_kunci`, migrasi 00004; `rajal.ErrTerkunci`).
Pesan lama menyebut addendum "belum tersedia di prototipe", jadi kesalahan input setelah tanda tangan tidak dapat dikoreksi.

## Yang dibuat

- **Tabel `medical_record_amendments`** (migrasi `00042_addendum_rekam_medis.sql`), append-only. Kolom: `id`, `encounter_id`,
  `visited_at` (salinan waktu kunjungan untuk filter tanggal, pola `hasil_lab` 00014; tanpa foreign key karena `encounters`
  berpartisi), `facility_id`, `pasien_id`, `dibuat_oleh` (user_id), `nama`, `peran`, `waktu`, `alasan` (1–500 karakter),
  `isi` (1–4000), `bagian` (kosong atau `anamnesis`, `diagnosis`, `resep`, `rencana`, `lain`), `ttd_metode`, `ttd_sidik`,
  `token_formulir`. Batas panjang dan daftar bagian dijaga juga oleh CHECK database. Trigger menolak UPDATE, DELETE
  (`tolak_hapus`), dan TRUNCATE. Indeks mengikuti kueri: `medical_record_amendments_pasien_id_visited_at` (arsip pasien),
  `medical_record_amendments_visited_at` (muat awal), dan indeks unik `addendum_token_unik (encounter_id, token_formulir)`.
- **Token formulir (anti kirim ganda).** Tiap kali layar periksa dirender, formulir addendum membawa nonce acak 128 bit
  (`token`, kolom tersembunyi). `INSERT ... ON CONFLICT (encounter_id, token_formulir) DO NOTHING`: kiriman ulang dengan
  token yang sama (klik ganda, atau menekan Simpan lagi setelah 503 padahal INSERT pertama sudah masuk) tidak menambah baris;
  yang dikembalikan adalah baris yang sudah ada, dijawab sukses (303), dan tidak menambah jejak audit. Setelah galat, formulir
  yang ditampilkan ulang memakai token yang sama, sehingga coba lagi aman. Kiriman tanpa token sah dijawab 422 ("Formulir sudah
  kedaluwarsa"). Token baru (formulir dibuka lagi) menghasilkan addendum baru, jadi menulis dua catatan yang sama dengan
  sengaja tetap bisa.
- **Tanda tangan.** PIN diperiksa dengan jalur yang sama dengan Selesaikan (`Handler.tandaTangan` → `PemeriksaPIN.CekPIN`);
  PIN tidak disimpan. Yang disimpan: `ttd_metode` (`PIN`) dan `ttd_sidik`, SHA-256 dari kunjungan, pasien, unit
  (`facility_id`), penulis (id, nama, peran), metode tanda tangan, waktu (mikrodetik, sama dengan presisi kolom), bagian,
  alasan, dan isi. `Addendum.Sah()` menghitung ulang sidik itu dan layar periksa serta Rekam Medis menandai addendum yang
  tidak cocok: "Sidik tidak cocok: isi addendum ini berbeda dari saat disimpan".
  **Batas sidik:** SHA-256 tanpa kunci hanya mendeteksi perubahan tidak sengaja atau perubahan sebagian kolom. Orang yang dapat
  menulis ke database (pemilik tabel dapat `DROP TRIGGER` atau `ALTER TABLE ... DISABLE TRIGGER`) dapat mengubah isi lalu
  menghitung ulang sidik, dan hasilnya tetap lolos `Sah()`. Sidik bukan perlindungan terhadap pemegang akses tulis database.
  Perlindungan itu berasal dari hak database (peran aplikasi bukan pemilik tabel dan tanpa hak `TRIGGER`) dan dari cadangan.
  HMAC berkunci (`APP_SECRET_KEY`) atau rantai sidik menjadi butir keputusan 5.
- **Penyimpan.** Antarmuka `rajal.PenyimpanAddendum` hanya punya `TambahAddendum` dan `MuatAddendum` (tidak ada ubah atau
  hapus). `rajal.Postgres` mengimplementasikannya; `Store.PakaiPenyimpan` memasangnya otomatis bila penyimpan yang diberikan
  mengimplementasikannya, jadi `cmd/server/main.go` tidak berubah. Tanpa database (staging), addendum disimpan di memori
  Store dan hilang saat restart, seperti pemeriksaan. Penulisan ke database dilakukan lebih dulu; memori baru berubah bila
  berhasil. `Store.mu` **tidak** dipegang selama INSERT (bisa lambat sampai batas waktu 5 detik): pemeriksaan di bawah kunci
  (pemeriksaan sudah selesai, hak atas data terbatas, token sudah ada), lepas kunci, INSERT, lalu kunci diambil lagi hanya untuk
  menambah ke memori berurutan ID. Pemeriksaan selesai terkunci permanen dan addendum append-only, jadi keadaan yang diperiksa
  tidak dapat berbalik di antara kedua langkah; hak HIV tidak dinilai ulang sesudah INSERT karena baris yang sudah tersimpan
  tidak dapat ditarik. Saat start, `PakaiPenyimpan` memuat pemeriksaan dan addendum lebih dulu dan baru memasang keduanya; bila
  muat addendum gagal, galat dikembalikan dan `main` menghentikan start ("sambungkan Rawat Jalan ke database"), sama dengan
  penyimpan modul lain, tanpa Store terpasang sebagian.
- **Alur.** `POST /rme/poli/{vid}/addendum` (formulir `alasan`, `bagian`, `isi`, `pin`), di bagian "Addendum" pada layar periksa
  yang terkunci. Awalan `/rme/poli/V-` sudah menuntut `IzinPeriksa` (403 bagi Loket, Kasir, Admin, dan sebagainya); `jaga`
  memberi 404 untuk kunjungan di unit lain atau di luar desa penugasan nakes Pustu.
- **Tampilan.** Addendum tampil di bawah pemeriksaan (layar periksa dan Rekam Medis Pasien, termasuk arsip database lewat
  `RiwayatLama`), berurutan waktu, dengan nama penulis, peran, waktu WIB, alasan, bagian, dan sidik pendek. Isi
  pemeriksaan asli dan tanda tangannya tidak berubah (diuji: `TandaTanganSah` tetap benar).
- **Pesan `ErrTerkunci`**: "…perubahan hanya lewat Addendum (tombol Addendum di bawah pemeriksaan)".
- **Audit.** `CREATE addendum` dengan target ID kunjungan (`V-…`). Alasan dan isi tidak masuk jejak. Penolakan 403 pada
  kunjungan terbatas dicatat `DENIED tambah addendum` (diredam seperti DENIED HIV lain).

## Galat

| Kondisi | Status | Pesan |
|---|---|---|
| Alasan atau isi kosong, terlalu panjang (dihitung dalam karakter/rune), memuat karakter kendali, pengatur arah teks (U+202A–U+202E, U+2066–U+2069), atau lebar nol (U+200B–U+200F, U+FEFF); bagian di luar daftar | 422 | per kolom, di bawah kolomnya |
| PIN kosong atau salah, belum ada, diblokir | 422 | pola `pesanTTD` yang sama dengan Selesaikan |
| Pemeriksaan belum selesai | 409 | "…ubah langsung di formulir" |
| Peran tanpa `IzinPeriksa` | 403 | dari middleware |
| Kunjungan HIV dan pengguna tak berhak (`bolehHIV`) | 403 | "Anda tidak berwenang menambah addendum pada kunjungan ini." |
| Kunjungan di unit lain atau tidak ada | 404 | "Kunjungan tidak ditemukan pada unit ini." |
| Kunjungan unit ini di luar jendela memori (lebih dari 90 hari, hanya di arsip database) | 422 | "Kunjungan lebih dari 90 hari: addendum belum didukung untuk kunjungan arsip." |
| Token formulir hilang atau rusak | 422 | "Formulir sudah kedaluwarsa. Periksa isiannya, lalu simpan lagi." |
| Penyimpanan gagal | 503 | "Addendum belum tersimpan karena gangguan. Coba lagi." |

## Kunjungan HIV

Bila kunjungan memuat data HIV (`KunjunganHIV`) dan pengguna tidak lolos `bolehHIV`, seluruh addendum ditolak (bukan hanya
bagian HIV), dengan pesan yang tidak menyebut HIV. Penilaian diulang di dalam kunci `Store` (`IzinHIV`), seperti penjagaan
diagnosis dan resep. Pengguna tak berhak juga tidak membaca isi addendum kunjungan itu, karena teks bebas dapat menyebut
data HIV: layar periksa dan Rekam Medis hanya menampilkan "Ada addendum pada kunjungan ini (terbatas)." Rekam Medis kunjungan
di Puskesmas lain selalu diperlakukan sebagai tak berhak, sama dengan diagnosis HIV.

## Batas yang diketahui

- Addendum untuk kunjungan arsip (lebih dari 90 hari) belum didukung; layar menjawab dengan pesan khusus. Pesan itu hanya
  muncul bila penyimpan arsip database terpasang dan kunjungan itu milik unit aktif. Kunjungan unit lain tetap "tidak ditemukan".
- Zero-width joiner (U+200D) ikut ditolak sesuai daftar; emoji urutan ZWJ (mis. keluarga) tidak dapat ditulis di addendum.
- CHECK database belum menolak karakter bidi/lebar nol (hanya aplikasi); penulis lain ke tabel tidak tersaring.
- Tombol dan formulir hanya ada di layar periksa kunjungan Sakit (`rajal_periksa.html`). Kunjungan **Sehat** dan **CKG**
  memakai templat lain; POST addendum untuk keduanya dijawab 422 "belum tersedia", dan pesan `ErrTerkunci` di layar itu
  belum menunjuk tombol. Perlu keputusan apakah templatnya ikut diubah (butir 3 di bawah).
- Teks bebas addendum pada kunjungan non-HIV tidak disaring dari penyebutan HIV; hanya aturan akses kunjungan yang berlaku.
- Addendum tidak dapat dikoreksi atau ditarik. Salah ketik di addendum dikoreksi dengan addendum berikutnya.
- Addendum belum masuk dokumen keluar (Surat Rujukan, SKL, resume): dokumen itu dibuat dari isi pemeriksaan asli.
- Uji Postgres (`TestPostgresAddendum`) dilewati tanpa `DATABASE_URL_UJI`; migrasi dan trigger belum dijalankan di
  database pada penulisan catatan ini.

## Butir keputusan Zali

1. **Laporan.** Addendum diperlakukan sebagai catatan, bukan pengubah diagnosis: LB-1, Formulir 11 dan 13, serta indikator
   lain tetap dihitung dari diagnosis pemeriksaan asli (`internal/modules/laporan` tidak diubah). Perlu keputusan:
   - Apakah addendum bagian `diagnosis` harus mengubah laporan **bulan berjalan** (mis. addendum membawa diagnosis
     terstruktur pengganti)? Bila ya, addendum perlu field diagnosis terstruktur (ICD-10), bukan teks bebas.
   - Bagaimana untuk **bulan yang sudah tutup buku** (snapshot terkunci, `tutupbuku.go`): tetap tidak berubah dan selisih
     tampil sebagai addendum pelaporan (pola "Addendum" Formulir 11 yang ada), atau koreksi menunggu pembukaan kunci oleh
     Dinkes.
2. **Peran penulis.** Saat ini semua pemegang `IzinPeriksa` pada unit yang sama (dokter, dokter gigi, perawat, bidan, nakes
   Pustu) boleh menambah addendum, sesuai aturan akses pemeriksaan. Apakah perawat dan bidan boleh mengoreksi bagian
   diagnosis dan resep, atau addendum bagian itu dibatasi untuk dokter?
3. **Kunjungan Sehat dan CKG.** Apakah formulir addendum ditambahkan juga ke layar Sehat dan CKG?
4. **Bukti baca.** Apakah pasien atau dokter pemeriksa asli perlu diberi tahu bila pemeriksaan yang ia tanda tangani
   mendapat addendum oleh orang lain?
5. **Sidik berkunci.** Apakah `ttd_sidik` diganti HMAC dengan `APP_SECRET_KEY` (atau dirantai dengan sidik addendum sebelumnya
   dan sidik pemeriksaan asli) agar pemegang akses tulis database tidak dapat menghitung ulang sidik? Biaya: rotasi kunci
   dan verifikasi ulang addendum lama.
