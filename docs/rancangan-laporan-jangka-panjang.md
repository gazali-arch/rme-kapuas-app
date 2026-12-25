# Rancangan laporan lebih dari 90 hari dan tahunan

Status: usulan, menunggu keputusan Zali. Tidak ada kode dalam dokumen ini.

## Masalah

Laporan dihitung dari kunjungan dan diagnosis di memori (`loket.JendelaMuat`, 90 hari). Akibatnya:

- Hanya tiga bulan terakhir yang bisa dihitung ulang.
- Laporan tahunan (Formulir 1, Formulir 20, LB-1 tahunan) tidak bisa dihitung.
- Bulan yang lebih lama hanya bisa dilihat sebagai total per baris dari snapshot tutup buku (`tutup_buku.isi`,
  jsonb), tanpa rincian umur dan jenis kelamin, dan hanya untuk Formulir 11.

Kebutuhan: Formulir 11 per bulan dan per tahun, Formulir 14 tahunan, tren bulanan, dan pembanding antar tahun, semua
dengan angka yang sama dengan layar bulanan.

Fakta dari repositori yang mempengaruhi opsi:

- Kunjungan ada di tabel `encounters`, dipartisi per `visited_at`. Diagnosis masih di dalam jsonb pemeriksaan
  (`00004_pemeriksaan.sql`, komentar: "dipecah ke tabel sendiri saat laporan dibangun").
- Mesin hitung tunggal ada di `internal/reporting` (AGENTS 2 dan 11.1). Aturan kasus baru atau lama, blok Z, kelompok
  umur, dan LAINNYA ada di sana.
- AGENTS 11.2: hasil ringkasan disimpan di tabel ringkasan yang diisi worker terjadwal berbungkus `recover()`, memakai
  logika `aggregation.go` yang sama. Tabel itu turunan, bukan sumber data kedua. Angka resmi hanya dibaca dari snapshot
  tutup buku.
- Snapshot tutup buku bersifat tetap (trigger menolak ubah dan hapus). Addendum dihitung sebagai selisih dengan snapshot.

## Opsi A: tabel ringkasan, diisi worker dari mesin agregasi yang sama

Tabel ringkasan per Puskesmas dan periode (harian atau bulanan) menyimpan hasil agregasi Formulir 11 dan 13: baris
(kode), kelompok umur, jenis kelamin, kasus baru dan lama. Worker menghitung ulang bulan berjalan dan bulan lalu secara
berkala dengan kode `internal/reporting` yang sama, dan mengisi bulan yang sudah lewat satu kali setelah tutup buku.
Layar membaca tabel untuk bulan di luar jendela memori dan untuk laporan tahunan (jumlah dua belas bulan).

Kelebihan:

- Sesuai AGENTS 11.2 dan 2: satu mesin hitung, tabel hanya turunan.
- Pembacaan murah dan cepat untuk tahunan. Tidak ada beban tambahan pada tabel kunjungan.
- Data bulan lama punya rincian umur dan jenis kelamin, jadi xlsx lengkap bisa disusun.
- Bisa dipakai ulang oleh PWS dan dasbor.

Risiko:

- Turunan bisa tertinggal dari sumber. Perlu tanda waktu hitung dan hitung ulang terjadwal.
- Perubahan aturan (daftar penyakit berversi, definisi baru atau lama) membuat ringkasan lama kedaluwarsa. Perlu kolom
  versi daftar dan prosedur hitung ulang.
- Pengisian awal (backfill) bergantung pada data lama di basis data. Kunjungan yang tidak pernah dimuat ke memori harus
  dibaca dari DB, jadi mesin harus bisa menerima kunjungan dari dua sumber, atau worker harus berjalan tepat waktu
  sejak sekarang.
- Perlu migrasi baru, query sqlc, dan tes. Perubahan di `db/migrations` memerlukan persetujuan karena di luar lingkup
  PR ini.

Perkiraan: 6–9 hari kerja. Rinciannya: skema dan migrasi 1 hari, antarmuka sumber kunjungan untuk mesin 1–2 hari,
worker dan hitung ulang 2 hari, layar baca dan tahunan 2 hari, tes dan backfill 1–2 hari.

## Opsi B: query SQL langsung, tabel diagnosis terpisah dari jsonb

Pecah diagnosis dari jsonb ke tabel `encounter_diagnoses` (kunjungan, kode ICD, status baru atau lama, urutan). Laporan
bulan lama dan tahunan dihitung dengan SQL langsung pada rentang tanggal (partition pruning, AGENTS 11.1).

Kelebihan:

- Tidak ada data turunan yang bisa tertinggal. Selalu mutakhir.
- Tabel diagnosis berguna juga untuk SATUSEHAT dan analitik lain (ini rencana yang sudah tertulis di migrasi 00004).

Risiko:

- Logika hitung berpindah dari `internal/reporting` ke SQL, atau ada dua mesin (Go untuk bulan berjalan, SQL untuk
  lama). Ini bertentangan dengan AGENTS 2 (mesin tunggal) dan membuka peluang angka layar bulanan berbeda dengan
  tahunan. Aturan kasus lama menurut episode dan aturan umur pada tanggal kunjungan sulit dan mudah salah di SQL.
- Migrasi data besar: memecah jsonb semua pemeriksaan lama, dengan kode sensitif (HIV, TB) yang punya aturan akses
  sendiri.
- Beban baca pada tabel transaksi saat jam layanan, terutama untuk lingkup kabupaten.
- Angka resmi tetap harus dari snapshot, sehingga SQL hanya melayani bulan yang belum dikunci atau tampilan analitik.

Perkiraan: 10–15 hari kerja bila mesin tetap satu (hitung di Go dari baris yang dibaca), lebih lama bila logika
dipindah ke SQL dan harus dibuktikan sama dengan mesin Go (tes kesetaraan).

## Opsi C: perbesar jendela memori

Naikkan `loket.JendelaMuat` dari 90 hari menjadi 400 hari (atau lebih), lalu naikkan `JendelaBulan` menjadi 12–13.

Kelebihan:

- Perubahan terkecil: konstanta dan pemilih. Laporan tahunan untuk tahun berjalan menjadi mungkin.
- Tidak ada skema atau data turunan baru.

Risiko:

- Memori dan waktu mulai naik kira-kira 4,4 kali lipat terhadap 90 hari (400/90), untuk 26 Puskesmas dalam satu proses.
  Tanpa pengukuran, ini tebakan. Yang berlipat bukan hanya kunjungan tetapi juga pemeriksaan dan diagnosis per kunjungan.
- Tidak menyelesaikan tahun-sebelumnya dan pembanding antar tahun. Hanya menunda masalah.
- Laporan tahunan dihitung ulang dari awal tiap permintaan di dalam proses, memakai CPU saat jam layanan.
- Restart membaca ulang lebih banyak data dari DB, sehingga lama pemulihan naik.

Perkiraan: 1–2 hari untuk perubahan, ditambah 2–3 hari untuk pengukuran memori dan waktu mulai dengan data sebesar
produksi. Sebagai langkah sementara saja.

## Perbandingan

| | A: tabel ringkasan | B: SQL langsung | C: jendela memori |
|---|---|---|---|
| Sesuai AGENTS 2 dan 11.2 | Ya | Sebagian (risiko dua mesin) | Ya |
| Laporan tahunan | Ya | Ya | Hanya tahun berjalan, sampai batas jendela |
| Rincian umur dan jenis kelamin bulan lama | Ya | Ya | Ya, dalam jendela |
| Beban saat layanan | Rendah | Sedang sampai tinggi | Memori tinggi, CPU sedang |
| Risiko angka berbeda dengan layar bulanan | Rendah (mesin sama) | Sedang sampai tinggi | Tidak ada |
| Perlu migrasi `db/migrations` | Ya, tabel baru | Ya, tabel dan pemecahan data | Tidak |
| Perkiraan | 6–9 hari | 10–15 hari atau lebih | 1–2 hari plus pengukuran |

## Usulan

Opsi A sebagai jalur utama, dengan dua langkah:

1. Sekarang (selesai di PR ini): snapshot tutup buku menampilkan angka resmi Formulir 11 sampai 24 bulan, dan bulan
   tanpa data menampilkan empty state, bukan 0.
2. Berikutnya: tabel ringkasan bulanan Formulir 11 dan 13 (A), diisi worker dengan `internal/reporting`. Mulai dari
   Formulir 11 per bulan, lalu tahunan dengan menjumlahkan bulan. Formulir 1 dan 20 yang berupa isian tetap dikerjakan
   di formulir isian, dengan sebagian kolom diambil dari ringkasan.

Opsi C hanya bila Zali ingin laporan tahunan tahun berjalan segera, dan hanya setelah ada pengukuran memori. Opsi B
ditunda sampai pemecahan diagnosis dibutuhkan alasan lain (SATUSEHAT atau analitik); jangan dipakai sebagai satu-satunya
sumber angka laporan.

## Butir keputusan untuk Zali

1. Pilih jalur: A (usulan), A setelah C sementara, atau lainnya.
2. Bila A: apakah ringkasan harian dibutuhkan, atau cukup bulanan? Usulan: bulanan, karena laporan resmi bulanan.
3. Bila A: izinkan migrasi baru di `db/migrations` (tabel ringkasan dengan kolom versi daftar penyakit).
4. Bulan lama yang tidak punya snapshot (Puskesmas yang baru berjalan, atau bulan sebelum tutup buku ada): terima
   "belum tersedia", atau lakukan backfill dari data lama di DB? Backfill hanya mungkin bila kunjungan lama ada di DB.
5. Laporan tahunan: angka tahunan dari jumlah snapshot bulanan resmi, atau dari hitung ulang? Usulan: jumlah ringkasan
   bulanan, dengan penanda bila ada bulan yang belum tersedia, bukan tahunan yang tampak lengkap padahal kurang.
6. Lingkup kabupaten untuk bulan lama: tampilkan hanya bila semua Puskesmas punya data bulan itu.
