# Catatan: target audit FAILED_LOGIN

Temuan audit keamanan R1 (rendah). Berkas: `internal/platform/auth/service.go` (`targetGagal`, `sidikTakDikenal`).

## Masalah
Target `FAILED_LOGIN` memuat teks yang diketik di kolom username. Kata sandi yang salah ketik di kolom itu tersimpan
permanen di `audit_logs` (tidak dapat diubah atau dihapus).

## Perubahan
- Identitas dikenal (username, NIP, atau email yang cocok dengan akun): target = username akun (sudah publik di sistem).
- Identitas tidak dikenal, atau penyimpanan akun gagal dibaca: target = `username-tidak-dikenal <8 heksa>`.
- Berlaku untuk tiga cabang di `Masuk`: gagal kredensial, `captcha `, dan `diblokir ` (awalan tetap, lalu target di atas).
- Sidik: SHA-256 dari `"failed-login/v1|" + huruf kecil, tanpa spasi tepi`, diambil 4 byte (8 heksa).
- Tidak diubah: pesan ke pengguna (`ErrKredensial`/`ErrDiblokir`/`ErrCaptcha`), kunci dan ambang limiter (5x per IP+username
  kanonik, 30x per IP), ambang Captcha, `FAILED_LOGIN` di `totp.go` (memakai username sesi yang sudah terautentikasi).
- Entri lama di `audit_logs` tidak disentuh.

## Pilihan sidik
Tidak ada kunci di konfigurasi yang layak: satu-satunya kunci, `APP_TOTP_KEY`, khusus TOTP, opsional, dan memakainya
untuk tujuan lain melanggar pemisahan kunci. Kunci baru dilarang. Maka dipakai SHA-256 dengan awalan pemisah domain.
Pemotongan 32 bit disengaja: sidik tanpa kunci rentan ditebak offline, tetapi dengan 32 bit banyak teks menghasilkan
sidik yang sama sehingga tebakan tidak dapat dipastikan. Konsekuensinya, korelasi punya kemungkinan tabrakan kecil
(sekitar 1 per 4,3 miliar pasang; tidak berarti pada volume puskesmas).

## Dampak dan risiko
- Login adalah jalur kritis. `targetGagal` menambah satu panggilan `Users.Cari` pada jalur gagal dan diblokir/captcha
  (pada jalur gagal sandi kedua, satu kueri tambahan ke database untuk `PgUsers`). Tidak ada perubahan pada keputusan lolos/gagal.
- Pengurangan informasi forensik: untuk nama tak dikenal, admin tidak lagi melihat nama yang dicoba (mis. serangan
  tebak nama). Hanya korelasi lewat sidik.
- Pembaca `FAILED_LOGIN` (halaman jejak, panel kesehatan, tes) menyaring menurut kolom `action`, bukan `target`.
- Entri lama tetap memuat teks mentah; tidak dapat dibersihkan tanpa mengubah tabel append-only.

## Tes
`internal/platform/auth/failed_login_test.go` dan `cmd/server/failed_login_test.go`. Tes lama
(`auth_test.go` `-|FAILED_LOGIN|dokter1`) tetap lolos tanpa diubah karena kasus dikenal mencatat username yang sama.
