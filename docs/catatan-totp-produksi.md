# Catatan: produksi menolak start bila APP_TOTP bukan `wajib`

Keputusan butir 28 (F-06, B-01).

## Perilaku
- Di luar `APP_ENV=staging` (termasuk `APP_ENV` kosong, yang berarti `production`), `Config.Validasi()` menolak start bila `APP_TOTP` bukan persis `wajib`. Pembandingan peka huruf besar dan spasi: `Wajib `, `off`, `mati`, `true` semuanya ditolak.
- `APP_TOTP` kosong atau tidak diatur di produksi memakai bawaan `wajib` dan lolos.
- Pesan galat menyebut `APP_TOTP` dan nilai yang diizinkan, tanpa mencetak rahasia. Galat digabung dengan galat `APP_TOTP_KEY` dan `DATABASE_URL` bila ada.
- Staging tidak berubah: bawaan `mati`, `APP_TOTP=wajib` boleh, `APP_TOTP=mati` boleh.
- Sebab: `main.go` hanya membuat pengatur TOTP bila ada pool database dan `TOTPMode == "wajib"`. Dengan `mati`, TOTP padam bagi semua akun, termasuk `dinkes_bidang`, tanpa peringatan.

## Menjalankan
- Produksi: tidak perlu mengisi `APP_TOTP`. Wajib ada `APP_TOTP_KEY` dan `DATABASE_URL`.
- Lokal/staging tanpa TOTP: `APP_ENV=staging go run ./cmd/server` (bawaan `APP_TOTP=mati`). Untuk mencoba TOTP: `APP_ENV=staging APP_TOTP=wajib DATABASE_URL=... APP_TOTP_KEY=... go run ./cmd/server`.

## Dampak bagi deploy yang ada
**PERINGATAN untuk Zali: periksa sebelum merge.** Server produksi/uji-coba yang kini memakai `APP_TOTP=mati` akan GAGAL START setelah PR ini dirilis.
1. Periksa apakah server menyetel `APP_TOTP` lewat jalur selain compose bawaan (compose yang diubah tangan, `docker run -e`, unit systemd). Dengan compose bawaan, baris `APP_TOTP` di `deploy/.env` tidak diteruskan ke kontainer. Bila ada `APP_TOTP=mati`, hapus atau ubah menjadi `APP_TOTP=wajib`.
2. Periksa juga `deploy/compose.yml` di server (salinan yang diubah tangan) dan `docker inspect` kontainer `app` untuk variabel `APP_TOTP`.
3. Di repo, `deploy/compose.yml` tidak meneruskan `APP_TOTP` ke kontainer, jadi deploy lewat compose bawaan dan `deploy/pasang-server.sh` memakai bawaan `wajib` dan tidak rusak. Yang rusak hanya server yang menambahkan `APP_TOTP=mati` sendiri (mis. lewat `environment:` tambahan, `docker run -e`, atau unit systemd).
4. Akun yang belum mendaftar TOTP akan diminta mendaftar saat masuk pertama setelah TOTP aktif kembali.
