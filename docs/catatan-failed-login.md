# Catatan: target audit FAILED_LOGIN

Temuan audit keamanan R1 (rendah). Berkas: `internal/platform/auth/service.go` (`Masuk`, `targetGagal`).

## Masalah
Target `FAILED_LOGIN` memuat teks yang diketik di kolom username. Kata sandi yang salah ketik di kolom itu tersimpan
permanen di `audit_logs` (tidak dapat diubah atau dihapus).

## Perubahan
- Identitas dikenal (username, NIP, atau email yang cocok dengan akun): target = username akun (sudah publik di sistem).
- Identitas tidak dikenal, atau penyimpanan akun gagal dibaca: target = penanda tetap `username-tidak-dikenal` (tanpa sidik atau hash).
- Berlaku untuk tiga cabang di `Masuk`: gagal kredensial, `captcha `, dan `diblokir ` (awalan tetap, lalu target di atas).
- Tidak diubah: pesan ke pengguna (`ErrKredensial`/`ErrDiblokir`/`ErrCaptcha`), kunci dan ambang limiter (5x per IP+username
  kanonik, 30x per IP), ambang Captcha, `FAILED_LOGIN` di `totp.go` (memakai username sesi yang sudah terautentikasi).
- Entri lama di `audit_logs` tidak disentuh.

## Keputusan: tanpa sidik
Sidik 32 bit tanpa kunci sempat dipakai, tetapi dibuang. Untuk himpunan kandidat kecil (kata sandi umum, atau kata sandi
yang diduga penyerang), pembaca audit dapat menghitung sidik tiap kandidat lalu mencocokkannya, sehingga tebakan
terkonfirmasi. Pemotongan bit hanya menambah kemungkinan tabrakan, tidak menutup celah itu. Tanpa kunci khusus, hash apa
pun dari teks yang diketik membocorkan konfirmasi tebakan, dan kunci baru dilarang (`APP_TOTP_KEY` khusus TOTP).
Maka hanya penanda tetap yang dicatat.

Butir keputusan Zali: korelasi percobaan berulang dari teks yang sama untuk nama tak dikenal hilang. Opsi bila
korelasi diperlukan: HMAC-SHA-256 dengan kunci khusus audit di konfigurasi (kunci baru, perlu persetujuan dan
prosedur rotasi).

## Dampak dan risiko
- Login adalah jalur kritis. `Masuk` memanggil `Users.Cari` sekali di awal; hasilnya dipakai untuk kunci limiter
  (nama kanonik), verifikasi, dan target audit. Jumlah kueri lebih sedikit daripada sebelum PR (dulu hingga 3 panggilan Users.Cari per percobaan, kini 1) (jalur diblokir 1 `Cari`, jalur lain
  1 `Cari` per `Masuk`). Bila `Cari` error, `Masuk` mengembalikan galat yang sama tanpa audit (seperti sebelum PR) pada jalur
  yang sampai ke verifikasi; pada jalur diblokir/captcha target memakai penanda tetap. Perbedaan kecil: galat sementara
  yang dulu bisa pulih pada `Cari` kedua kini langsung gagal karena hanya ada satu panggilan. `PerluCaptcha` publik (dipakai
  handler portal publik setelah `Masuk`) tidak berubah dan tidak ditambah panggilannya.
- Pengurangan informasi forensik: untuk nama tak dikenal, admin tidak lagi melihat nama yang dicoba (mis. serangan
  tebak nama). Korelasi antar percobaan juga tidak ada (lihat keputusan di atas).
- Pembaca `FAILED_LOGIN` (halaman jejak, panel kesehatan, tes) menyaring menurut kolom `action`, bukan `target`.
- Entri lama tetap memuat teks mentah; tidak dapat dibersihkan tanpa mengubah tabel append-only.

## Tes
`internal/platform/auth/failed_login_test.go` dan `cmd/server/failed_login_test.go`. Tes lama
(`auth_test.go` `-|FAILED_LOGIN|dokter1`) tetap lolos tanpa diubah karena kasus dikenal mencatat username yang sama.
