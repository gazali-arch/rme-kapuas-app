# Kode pasang TOTP dari Tim IT

Keputusan Zali (butir 29): pemasangan TOTP pertama dan pemasangan ulang setelah reset memakai kode sekali pakai dari
Tim IT, bukan hanya kata sandi sementara. Temuan audit F-13: pemegang kata sandi sementara dapat mengikat
autentikator miliknya sendiri, sehingga tidak ada bukti bahwa pemasang adalah pemilik akun.

## Ringkasan

- Tim IT menerbitkan kode 8 digit dengan `akun totp-kode -u <nama.pengguna>`.
- Kode berlaku 24 jam (`auth.MasaBerlakuKodePasang`) dan hanya bisa dipakai sekali.
- Di halaman `/rme/totp`, petugas wajib memasukkan kode itu **sebelum** rahasia dan QR dibuat dan ditampilkan.
- Kode disimpan sebagai hash di tabel `totp_kode_pasang` (migrasi `00050_totp_kode_pasang.sql`). Kode asli hanya muncul
  satu kali di terminal Tim IT.

## Alur untuk Tim IT

Perintah dijalankan di tempat yang sama dengan perintah `akun` lain. Selain `DATABASE_URL`, perintah yang menerbitkan
kode butuh `APP_TOTP_KEY` yang sama dengan server (lihat "Pengamanan hash" di bawah).

| Situasi | Perintah | Hasil |
|---|---|---|
| Akun baru dengan peran wajib TOTP (kapus, admin_puskesmas, gfk, dinkes_bidang, superadmin_it) | `akun tambah -u ... -nama ... -peran ... -puskesmas ...` | Mencetak kata sandi sementara **dan** kode pasang |
| HP hilang atau autentikator perlu dipasang ulang | `akun reset-totp -u <nama.pengguna>` | Mencabut autentikator dan kode pemulihan lama, mengakhiri sesi, lalu mencetak kode pasang |
| Kode hilang, kedaluwarsa, atau terblokir | `akun totp-kode -u <nama.pengguna>` | Menerbitkan kode baru; kode aktif sebelumnya otomatis tidak berlaku |
| Akun lama yang wajib TOTP tetapi belum pernah memasang | `akun totp-kode -u <nama.pengguna>` | Sama |
| Akun yang sudah ada diberi peran wajib TOTP | `akun peran -u ... -peran ... -puskesmas ...` | Menambah peran; bila akun belum punya autentikator aktif, juga mencetak kode pasang. Bila akun sudah punya autentikator, tidak ada kode |

Contoh keluaran (nilai di bawah hanya contoh bentuk, bukan kode sungguhan):

```
$ akun reset-totp -u kapus.mantangai
Aplikasi autentikator kapus.mantangai dicabut. Petugas memasang ulang saat masuk berikutnya.
Kode pasang TOTP kapus.mantangai: NNNN NNNN
Berlaku sampai 05-05-2026 08:00 WIB dan hanya bisa dipakai sekali. Sampaikan terpisah dari kata sandi (tatap muka atau telepon).
```

Aturan penyampaian:

1. Sampaikan kode lewat kanal **berbeda** dari kata sandi sementara. Usulan: kata sandi diserahkan tatap muka atau lewat
   kanal yang sudah ada, kode dibacakan lewat telepon (atau sebaliknya). Bila keduanya lewat kanal yang sama, kode tidak
   menambah bukti kepemilikan.
2. Jangan menuliskan kode di tiket, chat grup, atau surel.
3. Petugas boleh mengetik kode dengan spasi atau tanda hubung (`1234 5678`, `1234-5678`).

## Yang terjadi di sisi petugas

1. Masuk dengan nama pengguna dan kata sandi. Akun wajib TOTP yang belum memasang diarahkan ke `/rme/totp`.
2. Halaman meminta kode pemasangan. Respons tidak memuat rahasia, QR, atau kunci apa pun pada tahap ini.
3. Kode benar: kode ditandai terpakai (satu `UPDATE ... WHERE dipakai_at IS NULL AND kedaluwarsa_at > sekarang`; hanya
   satu permintaan serentak yang berhasil) dan sesi berpindah ke tahap `daftar_totp_kode`. Halaman memuat ulang dan
   menampilkan QR dan rahasia.
4. Petugas memindai QR, mengetik 6 angka dari autentikator, lalu menerima kode pemulihan seperti sebelumnya.
5. Penanda tahap hanya berlaku untuk sesi itu. Bila sesi berakhir sebelum pendaftaran selesai (tutup peramban, sesi
   habis, keluar), sesi baru meminta kode pasang lagi dan kode lama sudah terpakai: Tim IT harus menerbitkan kode baru.
   Kode mentah tidak disimpan di sesi.

Pesan galat netral untuk semua penolakan (salah, kedaluwarsa, sudah dipakai, tidak pernah diterbitkan):
"Kode pemasangan tidak berlaku. Hubungi Tim IT."

## Batas percobaan

- 5 kode salah per akun memblokir 15 menit (pesan: "Terlalu banyak percobaan. Coba lagi nanti.", HTTP 429).
  Selama blokir, kode yang benar pun ditolak.
- Hitungan memakai `Limiter` yang sama jenisnya dengan penguncian sandi dan TOTP, tetapi instance terpisah (`gagalKode`),
  dengan kunci ID akun. Login sandi tidak mereset hitungan, dan kode TOTP yang benar tidak mereset hitungan kode pasang.
- Jejak audit `FAILED_LOGIN` dengan target `totp kode pasang salah <username>` atau `totp kode pasang diblokir <username>`.
  Pemakaian berhasil: `USE totp kode pasang`. Penerbitan oleh Tim IT: `ISSUE totp kode pasang`. Kode yang diketik atau
  diterbitkan tidak pernah masuk jejak audit, log, sesi, atau pesan galat.
- Kolom `gagal_hitung` pada baris kode bertambah setiap kali kode salah dicoba selagi ada kode aktif. Nilainya
  informasi bagi Tim IT; tidak dipakai untuk memblokir.

## Ruang lingkup dan mode

| Kondisi | Perilaku |
|---|---|
| Produksi: `APP_TOTP=wajib` + PostgreSQL | Kode pasang **wajib** untuk pemasangan pertama dan setelah reset |
| Akun yang sudah punya TOTP aktif | Tidak terpengaruh: tahap `kode_totp` seperti biasa, tidak diminta kode pasang |
| Peran tanpa kewajiban TOTP | Tidak terpengaruh |
| Tanpa database (penyimpanan akun memori: staging, tes, demo) | Perilaku lama, tanpa kode pasang |
| `APP_TOTP=mati` (hanya staging) | TOTP tidak aktif sama sekali; tidak ada tahap dan tidak ada kode |

Kewajiban kode pasang ditentukan oleh penyimpanan akun: hanya `PgUsers` yang mengimplementasikan
`auth.PenyimpanKodePasang`. Penyimpanan memori tidak, sehingga tes dan demo yang ada tetap berjalan tanpa perubahan.
Konsekuensi: tidak ada saklar konfigurasi untuk mematikan kode pasang di produksi. Itu disengaja.

## Pengamanan hash

Ruang kode 8 digit hanya 10^8, jadi hash biasa bisa ditebak offline bila tabel bocor. Maka:

1. Bahan yang di-hash adalah `HMAC-SHA256(kunci turunan APP_TOTP_KEY, "<id akun>|<kode>")`. Kunci turunan memakai label
   `totp-kode-pasang/v1`, sehingga APP_TOTP_KEY tidak dipakai langsung untuk dua tujuan.
2. Hasilnya di-hash dengan `Argon2id` yang sama dengan kata sandi (`auth.Hasher`), diverifikasi dengan perbandingan
   waktu-tetap. Hash terikat ke akun dan ke kunci aplikasi.
3. Kode dibuat dari `crypto/rand` memakai `rand.Int` atas 10^8 (penolakan sampel, tanpa bias modulo).

Akibat: perintah `akun` yang menerbitkan kode harus punya `APP_TOTP_KEY` yang sama dengan server. Bila kunci server
diganti, kode yang belum dipakai tidak lagi cocok (terbitkan ulang). Kunci diperiksa sebelum database diubah, jadi
`akun tambah` dan `akun reset-totp` tidak berhenti separuh jalan karena kunci kosong.

## Tabel dan hak database

`totp_kode_pasang(id, user_id → users, kode_hash, dibuat_at, kedaluwarsa_at, dipakai_at, diterbitkan_oleh, gagal_hitung)`.
Indeks unik parsial `(user_id) WHERE dipakai_at IS NULL` menjamin satu kode aktif per akun. Kode baru menandai yang lama
dengan `dipakai_at` (artinya "selesai": terpakai atau dicabut; keduanya tidak dibedakan di kolom). Migrasi aditif;
`Down` menghapus tabel.

Hak `rme_app`: migrasi `00041_hak_peran_aplikasi.sql` memberi `SELECT, INSERT, UPDATE` pada tabel baru lewat
`ALTER DEFAULT PRIVILEGES` (dan `USAGE, SELECT` pada sequence), tanpa `DELETE`. Daftar tabel yang boleh `DELETE`
(`sesi`, `user_recovery_codes`) tidak diubah, jadi tabel ini tidak bisa dihapus barisnya oleh aplikasi. Migrasi 00050 juga
memberi `GRANT` eksplisit yang sama bila peran `rme_app` ada, agar tidak bergantung pada pemilik migrasi. Aplikasi hanya
butuh SELECT (cari kode aktif), UPDATE (tandai terpakai, hitung gagal), dan INSERT (penerbitan lewat `akun`).

## Risiko dan batasan

- **Kanal penyampaian**: keamanan bergantung pada Tim IT menyampaikan kode terpisah dari kata sandi sementara. Kode
  tidak membuktikan apa pun bila keduanya dikirim ke orang yang sama lewat kanal yang sama.
- **Hitungan percobaan di memori**: hilang saat server restart dan tidak dibagi antarinstance (sama seperti
  `docs/catatan-totp-batas-percobaan.md`, #289). Penyerang yang bisa memicu restart atau memakai banyak instance
  mendapat percobaan tambahan. Dengan 10^8 kemungkinan dan masa berlaku 24 jam, 5 percobaan per 15 menit memberi
  peluang tebakan sangat kecil, tetapi bukan nol.
- **Kode terpakai tapi pendaftaran tidak selesai**: petugas harus meminta kode baru. Ini disengaja (kode tidak ditahan di
  sesi) dan menambah satu langkah bagi Tim IT.
- **Jam**: kedaluwarsa dibandingkan dengan jam server aplikasi (waktu dikirim sebagai parameter ke SQL), bukan `now()`
  database. Selisih jam antar server tidak dipakai. Sebaliknya, `dibuat_at` dan `kedaluwarsa_at` dihitung dari jam host
  tempat perintah `akun` berjalan, bukan jam server aplikasi. Bila jam host Tim IT melenceng dari jam server, masa
  berlaku efektif bergeser sebesar selisih itu (kode bisa tampak kedaluwarsa lebih cepat atau lebih lambat). Jalankan
  `akun` di host yang jamnya disinkronkan (NTP).
- **Pemblokiran oleh pemegang sandi sementara (trade-off)**: hitungan salah dihitung per akun, bukan per pelaku. Orang
  yang hanya memegang kata sandi sementara dapat masuk lalu mengirim 5 kode salah berulang; akun terblokir 15 menit dan
  petugas sah yang punya kode benar ikut ditolak. Pilihan ini disengaja: menghitung per akun adalah yang menghalangi
  tebakan 10^8 kemungkinan. Pemulihan: tunggu 15 menit, atau Tim IT menerbitkan kode baru (`akun totp-kode`) dan
  menyampaikannya lewat kanal terpisah. Hitungan di memori hilang saat server restart, jadi restart juga membuka
  blokir. Kolom `gagal_hitung` hanya informasi untuk Tim IT dan tidak dipakai memblokir. Serangan ini terlihat di jejak
  audit sebagai deretan `FAILED_LOGIN totp kode pasang salah/diblokir <username>`.
- **Penerbitan serentak**: dua perintah `akun totp-kode` untuk akun yang sama pada saat yang sama dapat membuat salah
  satunya gagal (pelanggaran indeks unik parsial). Itu aman: tetap paling banyak satu kode aktif. Ulangi perintahnya.
  Kode yang dicetak oleh perintah yang sukses adalah kode yang berlaku.
- **`reset-totp` dan kegagalan penerbitan**: `reset-totp` memakai dua transaksi (reset, lalu penerbitan kode). Agar
  kegagalan di antaranya tidak meninggalkan kode lama yang masih berlaku, transaksi reset ikut mencabut kode pasang
  aktif lama (`auth.ResetTOTP`). Bila penerbitan kode baru gagal sesudahnya, akun tidak punya kode aktif dan pesan galat
  menyuruh menjalankan `akun totp-kode -u <nama.pengguna>`. Dipilih mencabut dalam transaksi reset (bukan menerbitkan
  lebih dulu) karena kode baru yang sudah dicetak lalu dicabut oleh reset akan menyesatkan Tim IT.
- **Penegakan saat start**: server menolak start bila TOTP aktif, ada database, dan penyimpanan akun bukan
  `auth.PenyimpanKodePasang` (`auth.PeriksaPenegakanKodePasang`). Tanpa database (memori) atau `APP_TOTP=mati`
  perilaku lama tetap.
- `reset-totp` selalu menerbitkan kode, termasuk untuk akun yang perannya tidak wajib TOTP (kode tidak akan diminta).

## Urutan rollout

Tabel `totp_kode_pasang` baru ada setelah migrasi `00050`, sehingga `akun totp-kode` gagal sebelum migrasi berjalan.
Urutan yang benar:

1. **Rilis dan migrasi berjalan.** Pastikan `00050_totp_kode_pasang` tercatat (layanan `migrasi` selesai) dan server baru
   hidup. Sejak saat ini akun wajib TOTP yang belum memasang autentikator tidak bisa memasang tanpa kode.
2. **Terbitkan kode** untuk tiap akun wajib TOTP yang belum memasang (daftar dengan kueri di bawah), satu per satu:
   `akun totp-kode -u <nama.pengguna>`. `APP_TOTP_KEY` harus sama dengan server.
3. **Sampaikan kode** lewat kanal terpisah dari kata sandi sementara (lihat aturan penyampaian).

Antara langkah 1 dan 2 petugas yang belum memasang melihat pesan "Kode pemasangan tidak berlaku. Hubungi Tim IT." dan
tidak dapat melanjutkan. Jadwalkan langkah 2 segera setelah langkah 1, di luar jam pelayanan bila mungkin.

### Mendaftar akun wajib TOTP yang belum memasang autentikator

Kueri hanya-baca ini dijalankan Tim IT dengan akun database yang boleh membaca (mis. `rme_cadangan` atau lewat `psql`
sebagai peran baca). Keluarannya tidak memuat rahasia TOTP, hash sandi, maupun kode: hanya nama pengguna, nama, dan
peran. Daftar peran wajib sama dengan `auth.PeranWajibTOTP`; ubah bila daftar itu berubah.

```sql
SELECT u.username, u.nama_lengkap,
       string_agg(DISTINCT ur.role_kode, ', ' ORDER BY ur.role_kode) AS peran_wajib_totp
  FROM users u
  JOIN user_roles ur ON ur.user_id = u.id AND ur.revoked_at IS NULL
 WHERE u.status = 'active'
   AND u.totp_secret IS NULL
   AND ur.role_kode IN ('kapus', 'admin_puskesmas', 'gfk', 'dinkes_bidang', 'superadmin_it')
 GROUP BY u.username, u.nama_lengkap
 ORDER BY u.username;
```

Pilihan kueri SQL dibanding subperintah `akun totp-belum`: tanpa kode baru yang perlu diuji dan dirilis, dan tidak
menambah jalur baca ke rahasia. Akun sistem (mis. akun Tim IT bawaan) bisa ikut muncul; periksa sebelum menerbitkan.

## Belum

- Layar pengelolaan di aplikasi untuk menerbitkan kode (sekarang hanya lewat `akun`).
- Hitungan percobaan yang tahan restart (butuh penyimpanan bersama; kolom `gagal_hitung` baru informasi).
- Penyampaian kode lewat kanal terpisah yang diotomatisasi (mis. pesan ke nomor terdaftar).
- Pembaruan `docs/catatan-totp-produksi.md` dan `README` operasional agar menyebut kebutuhan `APP_TOTP_KEY` pada perintah `akun`
  (di luar wilayah PR ini).

## Pengujian

- `internal/platform/auth/kodepasang_test.go`: sekali pakai, kedaluwarsa (24 jam kurang 1 detik, tepat 24 jam, lebih),
  kode baru menggantikan, 5 salah memblokir termasuk untuk kode benar, 10 goroutine serentak tepat satu menang (`-race`),
  kode tidak bocor ke log, jejak, galat, sesi, atau hash, perilaku lama tanpa database dan dengan TOTP mati, akun ber-TOTP.
- `internal/platform/auth/kodepasang_pg_test.go`: migrasi, penggantian kode, kedaluwarsa, dan atomisitas pada PostgreSQL.
  Dilewati tanpa `DATABASE_URL_UJI`.
- `internal/modules/pengaturan/totp_kode_test.go`: tanpa kode tidak ada QR dan rahasia di respons; kode benar menampilkan
  QR dan pendaftaran selesai; blokir 429; akun ber-TOTP tidak diminta kode; penyimpanan memori tetap perilaku lama.
- `cmd/akun/main_test.go`: perintah penerbit (termasuk `akun peran` dengan peran wajib TOTP) menolak tanpa
  `APP_TOTP_KEY`; keputusan menerbitkan kode setelah `akun peran` (`perluKodeSetelahPeran`). Cabang penerbitan sesudah
  koneksi database hanya tertutup lewat uji PostgreSQL (belum ada uji CLI penuh).
- `internal/platform/auth/kodepasang_test.go`: `TestPeriksaPenegakanKodePasang` (tolak start bila fail-open),
  `TestKodePasangBaruMenggantikanYangLama` (kode lama ditolak setelah kode baru terbit).
- `cmd/server/postgres_test.go` (`TestPostgresTOTPKapus`): alur lengkap pada PostgreSQL dengan kode pasang.
