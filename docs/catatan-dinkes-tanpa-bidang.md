# Catatan: akun Dinkes tanpa bidang ditolak (butir 24, audit F-03)

## Keputusan
Akun peran `dinkes_bidang` yang belum punya bidang (`Penugasan.Bidang` kosong; bidang ditetapkan Tim IT lewat
`akun bidang`) ditolak di semua rute `/dinkes` dan laporan Puskesmas (`/rme/laporan`, `/rme/dasbor`).
Sebelumnya bidang kosong hanya ditolak pada aksi ubah tertentu; semua GET lolos dan laporan lintas Puskesmas terbuka.

## Penempatan: middleware `auth.Wajib`
Pemeriksaan ada di `internal/platform/auth/middleware.go`, tepat setelah pemeriksaan izin dan sebelum handler dipanggil.
Alasan: satu titik menjangkau `/dinkes` (dibungkus `Wajib` kedua) dan `/rme/laporan` tanpa mengubah modul `dinkes`,
modul laporan, `izin.go`, atau `main.go` (PR lain sedang mengubah aturan laporan di sana). Rute baru di bawah
awalan beraturan izin otomatis ikut terlindungi.

Aturan: `butuh != "" && TanpaBidang(sess) && !jalurUmum(path)` menghasilkan 403 dengan pesan
"Akun Anda belum memiliki ruang lingkup bidang. Hubungi Tim IT Dinkes." dan catatan audit `DENIED`
(aksi, jalur, dan keterangan "bidang Dinkes belum ditetapkan"). Permintaan `X-Autosave`/`X-Fragment` dijawab JSON 403.

Tetap terbuka: jalur tanpa izin (`/rme/sandi`, TOTP, `/rme/sesi`, notifikasi), `/rme/peran`, `/rme/pengaturan/...`,
`/rme/keluar`, sehingga akun masih bisa mengganti sandi dan keluar. Halaman 403 memuat tautan ganti kata sandi dan keluar.

## Akun uji
Akun contoh baru `dinkes0` (peran `dinkes_bidang`, tanpa bidang) di `auth.DemoUsers`; akun lain tidak diubah.
Akun contoh dibuat bila `APP_DEMO_PASSWORD` terisi (staging dan uji); bila terisi di produksi, `SalinAkunContoh` juga membuatnya di Postgres. `dinkes0` ditolak di semua rute sehingga risikonya rendah, dan tidak tampil di layar login. Server yang dimulai ulang mengosongkan lagi bidang akun contoh (`TugaskanDiSemuaPuskesmas` menimpa bidang); itu perilaku akun contoh sebelumnya.

Urutan merge: bidang yang baru ditetapkan Tim IT baru berlaku setelah sesi akun berakhir. PR `fix/sesi-bidang-umur` mencabut sesi saat bidang berubah.

## Tes
`cmd/server/dinkes_tanpa_bidang_test.go`: `dinkes0` 403 di `/dinkes`, `/dinkes/tutup-buku`, `/dinkes/sinkron`,
`/dinkes/sistem`, `/dinkes/konfigurasi`, `/dinkes/peringatan`, `/dinkes/brankas`, `/rme/laporan`, `/rme/dasbor`;
200 di `/rme/sandi` dan `/rme/pengaturan/...`; keluar tidak ditolak. `dinkes1`, `dinkes2`, `admindinkes1` tetap 200.
