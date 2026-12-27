# Hitungan percobaan gagal di PostgreSQL

Sebelumnya semua pembatas (gagal masuk per pengguna dan IP, per IP, salah PIN tanda tangan, kode TOTP salah, kode pasang
salah) hanya di memori proses: hilang saat restart dan tidak dibagi antar instance (temuan audit; PRD v4.0 meminta
PostgreSQL-first untuk hitungan gagal login/TOTP).

## Perubahan

- Migrasi `00065_percobaan_gagal.sql`: tabel `percobaan_gagal(jenis, kunci_hash, jumlah, sampai, diubah_at)`, kunci utama
  `(jenis, kunci_hash)`. `kunci_hash` adalah HMAC-SHA256 (produksi; SHA-256 polos di staging) dari jenis dan kunci; IP, nama pengguna, dan ID akun tidak tersimpan.
- `auth.Limiter.PakaiPenyimpan(jenis, penyimpan)` memindahkan hitungan ke `PenyimpanPercobaan`. `auth.PgPercobaan`
  mengimplementasikannya; `Service.PakaiPenyimpanPercobaan` dan `TOTP.PakaiPenyimpanPercobaan` memasangnya, dipanggil
  `cmd/server/main.go` hanya bila ada `DATABASE_URL`. Tanpa database, hitungan tetap di memori (uji unit, dev lokal).
- Semantik sama dengan pembatas memori: 5 gagal memblokir sampai akhir jendela 15 menit; jendela diperpanjang pada setiap
  kegagalan; jendela yang lewat dimulai lagi dari 1. Penambahan atomik (`INSERT ... ON CONFLICT DO UPDATE`), jadi
  permintaan serentak dan beberapa instance tidak melewati batas.
- **Gagal-tertutup saat membaca:** bila database tidak terbaca, kunci dianggap terblokir (`Terblokir` benar, `Jumlah`
  memicu captcha). Login sandi juga butuh database, jadi tidak ada ketersediaan tambahan yang hilang.
- **Saat menulis gagal** (mis. replika hanya-baca atau timeout), kegagalan tetap dihitung di memori proses sebagai cadangan:
  hitungan terus naik dan kunci terblokir setelah 5 kegagalan di proses itu; `Reset` juga mengosongkan hitungan memori. `Jumlah`
  mengambil yang terbesar antara penyimpan dan memori (bukan jumlah keduanya). Bila sebagian kegagalan tertulis dan sisanya
  tidak, kunci terblokir begitu salah satu hitungan mencapai 5 (bisa lebih dari 5 kegagalan total sebelum terkunci).
- Reset setelah berhasil memakai UPDATE (hitungan 0, jendela ditutup), bukan DELETE.
- **Kunci tabel:** `HMAC-SHA256` dengan kunci turunan dari `APP_TOTP_KEY` bila TOTP wajib (produksi); tanpa kunci (staging)
  SHA-256 polos. SHA-256 polos dapat dibalik untuk IPv4 atau daftar nama pengguna oleh pemegang akses tabel; HMAC tidak.
  Mengganti `APP_TOTP_KEY` mengosongkan hitungan yang sedang berjalan.
- **Pembersihan** lewat fungsi `percobaan_gagal_bersihkan` (SECURITY DEFINER, pola partisi audit di 00041), bukan DELETE
  langsung: `rme_terapkan_hak()` mencabut DELETE dari semua tabel selain daftar tetapnya dan dijalankan ulang oleh CI
  (out-of-order) dan pemasangan server lama. Fungsi hanya menghapus baris yang jendelanya lewat lebih dari satu jam,
  paling banyak 1000 baris per panggilan, dan menolak argumen NULL. `rme_app` tetap memegang UPDATE (perlu untuk Reset dan
  penambahan), jadi aplikasi yang diretas masih dapat mengosongkan hitungan aktif; fungsi hanya menghindari hak DELETE langsung. Aplikasi memanggilnya di latar belakang paling sering sekali per jam per proses
  (sampai 20 putaran); bila gagal, kegagalan dicatat di log (`bersihkan percobaan_gagal`) satu kali per jam dan dicoba lagi jam berikutnya. `rme_app` mendapat `EXECUTE` lewat `GRANT EXECUTE ON ALL FUNCTIONS` dari `rme_terapkan_hak()` dan GRANT
  eksplisit di 00065. `db/tests-peran/peran_app.sql` memeriksa: SELECT/INSERT/UPDATE ada, DELETE/TRUNCATE tidak, EXECUTE ada.

## Batas dan risiko

- **Jam:** `sampai` memakai jam instance yang menulis (tanpa `GREATEST`). Selisih jam antar instance menggeser blokir
  sebesar selisihnya; jalankan NTP.
- **Pertumbuhan tabel:** satu IPv4 dapat menambah sampai kira-kira 2.900 baris `masuk_user` per hari (batas `masuk_ip`
  30 gagal per 15 menit); IPv6 atau IP berganti tidak terbatas. Baris dibersihkan sehari setelah jendelanya lewat. Versi
  memori sebelumnya juga tidak memangkas peta, jadi ini bukan regresi.
- **Beban:** `Masuk` melakukan sampai 3 baca sebelum Argon2id, 2 tulis saat gagal atau 1 UPDATE saat berhasil, plus 1 baca
  lewat `PerluCaptcha`. Beban kecil dibanding Argon2id tetapi belum diukur di PostgreSQL produksi. Setiap `Gagal` mengubah
  kolom berindeks `sampai`.
- Yang masih di memori: pencegahan pemakaian ulang kode TOTP yang sama (`TOTP.terpakai`), captcha (hitungan perlu captcha
  kini bersama, tetapi captcha dibuat di memori instance yang melayani: pengguna yang pindah instance mendapat captcha baru
  lewat halaman masuk), batas PIN verifikasi dokumen publik (`dokumen.Pemeriksa`), dan pembatas portal publik.
- Jalur PostgreSQL hanya teruji di CI (`TestPostgresPercobaanGagal`, dilewati tanpa `DATABASE_URL_UJI`); tes PG memakai
  peran pemilik, sehingga hak `rme_app` hanya diperiksa oleh `db/tests-peran/peran_app.sql`.

## PIN verifikasi dokumen publik (migrasi 00066)

`dokumen.Pemeriksa` (cek QR publik, tanpa login) kini memakai `auth.Limiter` dengan jenis `pin_dokumen`, kunci = kode
verifikasi. `Pemeriksa.PakaiPenyimpanPercobaan` memasangnya ke `PgPercobaan` di `main.go` bila ada database. Migrasi 00066
menambah `pin_dokumen` pada CHECK jenis. Perubahan perilaku kecil: jendela blokir kini diperpanjang pada setiap PIN salah
(sebelumnya tiap kegagalan kedaluwarsa sendiri-sendiri setelah 15 menit), seperti pembatas lain.

## Temuan: registri QR tidak punya tabel sendiri
`Pemeriksa.temukan` tidak membaca registri. Ia mencocokkan kode (HMAC) dengan dokumen yang ada di penyimpan memori
(`ranap`, `lab`, `rajal`, `apotek`, `loket`, surat sakit). Dokumen yang sudah keluar dari memori (mis. rekam medis rajal
lama di luar jendela 90 hari, yang hanya ada di `rajal.Postgres` sebagai arsip) tidak ditemukan saat QR dipindai. Menyimpan
registri permanen berarti menyimpan ringkasan publik dokumen (nomor, faskes, penandatangan, status, nama tersamar) dan
mungkin rincian setelah PIN; itu keputusan data sensitif (butir keputusan baru), belum dikerjakan.
