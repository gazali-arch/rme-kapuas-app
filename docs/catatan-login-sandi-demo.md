# Catatan: kata sandi demo di halaman masuk staging

Keputusan Zali (butir 30): halaman masuk staging menampilkan kata sandi demo dan PIN hanya bila diaktifkan secara eksplisit. Staging dengan data nyata dilarang.

## Perilaku

| Lingkungan | `APP_TAMPIL_SANDI_DEMO` | Halaman `/login/*` |
|---|---|---|
| production | apa pun | tidak pernah menampilkan akun contoh, sandi, atau PIN |
| staging | kosong atau selain `ya` (bawaan) | tidak menampilkan akun contoh, sandi, atau PIN |
| staging | `ya` | menampilkan akun contoh, kata sandi, dan PIN tanda tangan |

- Nilai yang mengaktifkan hanya `ya` (huruf kecil). `true`, `1`, dan `YA` dianggap mati.
- Akun contoh tetap dibuat di server staging dan `APP_DEMO_PASSWORD` tidak berubah. Yang diatur hanya tampilan di halaman masuk.

## Mengaktifkan di staging

Tambahkan di `.env` staging, lalu mulai ulang layanan:

```
APP_ENV=staging
APP_TAMPIL_SANDI_DEMO=ya
```

Aktifkan hanya untuk demo atau uji tertutup. Matikan (kosongkan) setelah selesai.

## Peringatan

Staging tidak boleh memuat data nyata (pasien, pegawai, atau akun sungguhan). Kata sandi dan PIN contoh berlaku untuk semua akun contoh, termasuk `dinkes1`, sehingga siapa pun yang membuka halaman masuk dapat memakainya selama flag menyala.

## Kode

- `internal/config/config.go`: field `TampilSandiDemo`, metode `TampilkanSandiDemo()` (staging dan flag).
- `internal/modules/publicportal/handlers.go`: `loginPage` mengisi data demo hanya bila `TampilkanSandiDemo()`.
- Tes: `cmd/server/login_sandi_demo_test.go`. `testServer` dan penyiap server staging lain di `cmd/server` menyetel `TampilSandiDemo = true`.
