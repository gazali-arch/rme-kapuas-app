# Hitungan percobaan gagal di PostgreSQL

Sebelumnya semua pembatas (gagal masuk per pengguna dan IP, per IP, salah PIN tanda tangan, kode TOTP salah, kode pasang
salah) hanya di memori proses: hilang saat restart dan tidak dibagi antar instance (temuan audit; PRD v4.0 meminta
PostgreSQL-first untuk hitungan gagal login/TOTP).

## Perubahan

- Migrasi `00065_percobaan_gagal.sql`: tabel `percobaan_gagal(jenis, kunci_hash, jumlah, sampai, diubah_at)`, kunci utama
  `(jenis, kunci_hash)`. `kunci_hash` adalah SHA-256 dari jenis dan kunci; IP, nama pengguna, dan ID akun tidak tersimpan.
- `auth.Limiter.PakaiPenyimpan(jenis, penyimpan)` memindahkan hitungan ke `PenyimpanPercobaan`. `auth.PgPercobaan`
  mengimplementasikannya; `Service.PakaiPenyimpanPercobaan` dan `TOTP.PakaiPenyimpanPercobaan` memasangnya, dipanggil
  `cmd/server/main.go` hanya bila ada `DATABASE_URL`. Tanpa database, hitungan tetap di memori (uji unit, dev lokal).
- Semantik sama dengan pembatas memori: 5 gagal memblokir sampai akhir jendela 15 menit; jendela diperpanjang pada setiap
  kegagalan; jendela yang lewat dimulai lagi dari 1. Penambahan atomik (`INSERT ... ON CONFLICT DO UPDATE`), jadi
  permintaan serentak dan beberapa instance tidak melewati batas.
- **Gagal-tertutup:** bila database tidak terbaca, kunci dianggap terblokir (`Terblokir` benar, `Jumlah` memicu captcha,
  `Gagal` mengembalikan batas). Login sandi juga butuh database, jadi tidak ada ketersediaan tambahan yang hilang.
- Reset setelah berhasil memakai UPDATE (hitungan 0, jendela ditutup), bukan DELETE.
- Pembersihan: baris yang jendelanya lewat lebih dari sehari dihapus paling sering sekali per jam per proses, dari jalur
  `Catat`. Ini butuh `DELETE` untuk `rme_app`, yang diberikan `GRANT` eksplisit di migrasi 00065.

## Batas dan risiko

- **`rme_terapkan_hak()`** (migrasi 00041) mencabut semua hak lalu memberi DELETE hanya ke `sesi` dan `user_recovery_codes`.
  Fungsi itu dijalankan sekali oleh 00041 dan tidak dipanggil di tempat lain; bila dijalankan ulang manual, DELETE pada
  `percobaan_gagal` tercabut: pembersihan gagal (tercatat di log `bersihkan percobaan_gagal`) dan tabel membesar. Setelah
  menjalankannya, ulangi `GRANT DELETE ON percobaan_gagal TO rme_app`. `db/tests-peran/peran_app.sql` memeriksa hak ini di CI.
- Kecepatan: satu kueri database per percobaan gagal dan per pemeriksaan blokir pada jalur masuk. Beban kecil dibanding
  hash Argon2id, tetapi belum diukur pada PostgreSQL produksi.
- Yang masih di memori: pencegahan pemakaian ulang kode TOTP yang sama (`TOTP.terpakai`), captcha, dan batas PIN
  verifikasi dokumen publik (`dokumen.Pemeriksa`), serta pembatas portal publik. Belum diubah.
- Jalur PostgreSQL hanya teruji di CI (`TestPostgresPercobaanGagal`, dilewati tanpa `DATABASE_URL_UJI`).
