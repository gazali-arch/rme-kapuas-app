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
  (sampai 100 putaran, sejak migrasi 00068); bila gagal, kegagalan dicatat di log (`bersihkan percobaan_gagal`) satu kali per jam dan dicoba lagi jam berikutnya. `rme_app` mendapat `EXECUTE` lewat `GRANT EXECUTE ON ALL FUNCTIONS` dari `rme_terapkan_hak()` dan GRANT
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
- Yang masih di memori: captcha (hitungan perlu captcha kini bersama, tetapi captcha dibuat di memori instance yang
  melayani: pengguna yang pindah instance mendapat captcha baru lewat halaman masuk), kunci TOTP calon yang sedang dipasang
  (`TOTP.calon`, lihat di bawah), dan batas akses per menit pada verifikasi QR publik (tingkat 2, lihat di bawah).
  Pemakaian ulang kode TOTP, batas PIN dokumen, login prototipe, dan kegagalan verifikasi QR kini di PostgreSQL.
- Jalur PostgreSQL hanya teruji di CI (`TestPostgresPercobaanGagal`, dilewati tanpa `DATABASE_URL_UJI`); tes PG memakai
  peran pemilik, sehingga hak `rme_app` hanya diperiksa oleh `db/tests-peran/peran_app.sql`.

## PIN verifikasi dokumen publik (migrasi 00066)

`dokumen.Pemeriksa` (cek QR publik, tanpa login) kini memakai `auth.Limiter` dengan jenis `pin_dokumen`, kunci = kode
verifikasi. `Pemeriksa.PakaiPenyimpanPercobaan` memasangnya ke `PgPercobaan` di `main.go` bila ada database. Migrasi 00066
menambah `pin_dokumen` pada CHECK jenis. Perubahan perilaku kecil: jendela blokir kini diperpanjang pada setiap PIN salah
(sebelumnya tiap kegagalan kedaluwarsa sendiri-sendiri setelah 15 menit), seperti pembatas lain.

## Klaim kode TOTP, pembatas login prototipe, dan pembatas verifikasi QR (migrasi 00068)

Migrasi 00068 menambah tiga jenis pada CHECK `percobaan_gagal`; tabel, fungsi pembersih, dan hak `rme_app` tidak berubah.

| Jenis | Kunci (di-HMAC) | Jendela | Fungsi |
|---|---|---|---|
| `totp_pakai` | ID akun + kode 6 digit | 2 menit | klaim kode TOTP sekali pakai |
| `demo_ip` | IP klien | 15 menit, 5 gagal | login portal prototipe |
| `verifikasi_gagal` | IP klien | 15 menit tetap, 30 gagal | kode tidak ditemukan dan PIN salah pada verifikasi QR |

**Klaim kode TOTP (`TOTP.klaimKode`).** Menggantikan `TOTP.terpakai` yang menyimpan satu kode terakhir per akun dan punya
celah balapan (baca, validasi, lalu tulis, tanpa kunci di antaranya). Klaim = `Catat` (UPSERT satu baris, atomik):
jumlah 1 berarti pemakai pertama, 2 atau lebih berarti kode dipakai ulang. Dua permintaan serentak (juga dari dua
instance) menghasilkan tepat satu pemenang. Dipakai oleh `VerifikasiTOTP` (login), `KonfirmasiDaftarTOTP` (kode yang
dipakai memasang tidak bisa dipakai login), dan `KonfirmasiUlang`. Kode salah tidak pernah diklaim; kode pemulihan tetap
atomik di penyimpan akun. Jendela 2 menit lebih panjang dari masa berlaku satu kode (pustaka menerima periode ini dan
satu ke kiri dan kanan, 90 detik); tes menjaga hubungan itu. Pakai ulang di dalam jendela memperpanjang jendela
(sama di PostgreSQL dan di memori). Baris yang jendelanya sudah lewat mulai lagi dari 1 walau belum dibersihkan: kode yang
sama yang muncul lagi jauh kemudian diterima. **Gagal-tertutup:** bila klaim tidak dapat ditulis, kode benar pun ditolak
dengan `ErrTOTPSementara` (HTTP 503 di halaman TOTP, "Kode belum dapat diperiksa karena gangguan sementara"); jejak
`FAILED_LOGIN totp klaim kode gagal`. Satu jatah percobaan tetap terpakai (sama dengan kegagalan infrastruktur lain).
Pakai ulang tercatat `FAILED_LOGIN totp kode dipakai ulang` (kode tidak pernah masuk jejak). Tanpa database (uji unit)
klaim memakai peta di memori yang atomik.

**`TOTP.calon` tetap di memori** (rahasia mentah yang tidak boleh masuk database tanpa enkripsi; hilang saat restart hanya
membuat pemasangan diulang). Entri yang lebih tua dari 30 menit dibuang saat pemasangan lain dimulai dan tidak dapat
dikonfirmasi lagi. Untuk multi-instance (Fase 2), calon perlu dienkripsi dan dipindah ke PostgreSQL.

**Alamat klien (`web.IPKlien`).** Satu fungsi untuk login, login prototipe, dan verifikasi QR. Tanpa `APP_TRUST_PROXY`
hanya `RemoteAddr`. Dengan `APP_TRUST_PROXY` (aplikasi hanya terjangkau lewat Caddy; compose tidak mempublikasikan port
aplikasi) dipakai entri paling kanan `X-Forwarded-For`, yaitu alamat yang dilihat Caddy; entri di kirinya buatan klien dan
diabaikan. Header kosong atau tidak valid memakai `RemoteAddr` dan mencatat satu peringatan di log (semua klien lalu berbagi
satu jatah). IPv4-mapped dinormalkan dan IPv6 dikelompokkan per /64. Bila kelak ada proxy kedua di depan Caddy (CDN), entri
paling kanan menjadi alamat proxy itu: tambahkan jumlah lompatan tepercaya sebelum mengaktifkannya.

**Verifikasi QR publik (`/public/verify-qr/{kode}` GET dan POST, `/public/cek-qr`).**

- *Tingkat 1, ketat, PostgreSQL* (`verifikasi_gagal`): kode tidak ditemukan (termasuk panjang salah) dan PIN salah, 30 per
  jendela tetap 15 menit per alamat (`Limiter.JendelaTetap`: jendela dihitung dari kegagalan pertama dan tidak diperpanjang
  kegagalan berikutnya, tidak seperti pembatas kredensial yang jendelanya bergeser); setelah itu 429 + `Retry-After` sisa
  jendela (paling lama 900 detik) untuk semua pemeriksaan dari alamat itu. Pembatas bergeser tidak dipakai karena kegagalan
  jarang (mis. satu salah ketik tiap beberapa menit dari banyak pengguna di balik satu NAT atau CGNAT seluler) akan
  menumpuk tanpa batas waktu dan akhirnya mengunci alamat bersama. Dokumen yang ditemukan
  tidak mengurangi jatah, sehingga instansi yang berbagi satu alamat publik (NAT kantor, Puskesmas, BPJS, Inspektorat)
  terkena hanya bila banyak kode salah dalam 15 menit. Batas 5 PIN salah per dokumen tetap berlaku. Gangguan registri
  (503) tidak dihitung. Galat membaca penyimpan tidak memblokir (`Limiter.BukaBilaGalat`): layanan verifikasinya sendiri
  gagal-tertutup dengan 503, jadi pengguna tidak melihat 429 yang menyesatkan.
- *Tingkat 2, longgar, memori* (`pembatasLaju`): 300 akses per menit per alamat, jendela tetap, 429 + `Retry-After` sisa
  jendela. Tabel dibatasi 20 ribu alamat; bila penuh setelah entri kedaluwarsa dibuang (sapuan paling sering sekali per
  detik), alamat baru memakai satu bucket bersama `__overflow__` dengan batas yang sama, jadi banjir alamat tetap terkendali
  tanpa menambah memori. Sengaja di memori (pengecualian dari aturan "tanpa store in-memory baru", disetujui pemilik):
  mengendalikan beban, bukan kebenaran data; menulis ke PostgreSQL pada tiap permintaan anonim justru membuka jalan banjir.
  Hilang saat restart (hanya mereset kuota) dan per instance. Efek samping yang perlu diketahui: pihak yang menguasai blok
  IPv6 besar (mis. /48 = 65 ribu blok /64) dapat mengisi tabel dalam satu menit; sesudahnya alamat baru (pengguna sah yang
  belum pernah terlihat dalam menit itu) berbagi satu jatah 300 akses per menit, jadi sebagian tertolak dengan 429 selama
  serangan. Alamat yang sudah dilacak tidak terpengaruh. Pencegahan banjir sebenarnya ada di tepi jaringan (Caddy atau
  penyedia), di luar cakupan ini.
  Pengecualian aturan "tanpa store in-memory baru" dicatat di `AGENTS.md` §1.
- Jawaban 429 tidak mengungkap ada tidaknya dokumen. Potongan HTMX `/public/cek-qr` tetap 200 agar htmx menukar isinya
  (pesan + `Retry-After`).
- Tabel `percobaan_gagal` tumbuh hanya oleh kegagalan (satu baris per alamat yang pernah salah), dibersihkan 24 jam setelah
  jendelanya lewat, hingga 100 ribu baris per jam. Pemindai dengan jutaan alamat berbeda tetap perlu penanganan di tepi
  (Caddy atau penyedia jaringan), di luar cakupan ini.

**Batas dan catatan lain (hasil tinjauan).**

- `Gagal` pada `VerifikasiTOTP` dicatat sebelum kode diperiksa (agar permintaan serentak tidak melewati batas), jadi kode yang
  dipakai ulang dan gangguan klaim (`ErrTOTPSementara`) ikut memakai satu jatah dari 5.
- `KonfirmasiDaftarTOTP` mengklaim kode sebelum `SimpanTOTP`; bila penyimpanan gagal, kode itu hangus dan pengguna menunggu
  kode berikutnya (klaim lebih dulu mencegah dua konfirmasi serentak saling menimpa kode pemulihan).
- Klaim memakai jam aplikasi (`sampai` dihitung proses yang menulis): selisih jam antar instance di atas sekitar 30 detik
  melemahkan jendela 2 menit. Jalankan NTP; aplikasi saat ini satu instance.
- Mengelompokkan IPv6 per /64 mengubah kunci pembatas login: hitungan yang sedang berjalan hilang saat deploy, dan satu /64
  berbagi satu jatah.
- Tiap permintaan verifikasi membaca PostgreSQL (registri dan pembatas) dan tiap kegagalan menulis; tingkat 2 membatasi laju
  per alamat tetapi banjir dari banyak alamat tetap membebani database. Pencegahan di tepi jaringan.
- Peringatan konfigurasi proxy hanya muncul bila `X-Forwarded-For` kosong atau tidak valid; kasus semua klien tampil sebagai
  satu alamat valid (mis. proxy userland Docker yang menimpa alamat asal) tidak terdeteksi.
- Sapuan memori `Limiter` baru berjalan di atas 50 ribu entri; saat PostgreSQL mati, kegagalan jatuh ke peta memori yang dapat
  tumbuh oleh banyak alamat /64.

**Login prototipe.** Cabang demo `loginSubmit` (`demo/demo`, "simulasi prototipe") hanya terjangkau bila `auth.Service`
tidak terpasang; server produksi selalu memasangnya, jadi cabang itu sebenarnya tak terjangkau di produksi. Meski begitu
cabang itu dan dasbor `/demo/{portal}` kini 404 kecuali di staging atau tanpa `DATABASE_URL` (`Handler.demoAktif`). Pembatas
lamanya (`publicportal.limiter`, peta tanpa pembersihan) diganti `auth.Limiter` (5 per 15 menit, jenis `demo_ip`) yang
tersimpan di PostgreSQL bila ada.

## Temuan: registri QR (diselesaikan di migrasi 00067)
Lihat `docs/catatan-registri-qr.md`.
