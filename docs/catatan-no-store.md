# Catatan Cache-Control no-store

Temuan audit S7: halaman petugas berisi data pasien (layar periksa, rekam medis, laporan) dikirim tanpa `Cache-Control`, sehingga tombol Kembali atau cache peramban di PC bersama dapat menampilkannya lagi setelah keluar.

`web.SecurityHeaders` kini memasang `Cache-Control: no-store` untuk semua jalur kecuali `/static/`, `/public/`, `/robots.txt`, dan `/favicon.ico`. Handler yang memasang `Cache-Control` sendiri tetap menang karena header diset lebih dulu (mis. `sw.js` memakai `no-cache`; unduhan laporan dan dokumen sudah `no-store`). Pengecualian `/public/` berlaku untuk seluruh jalur itu: handler baru di sana yang memuat data perorangan harus memasang `no-store` sendiri.

Dampak: setelah menekan Kembali, peramban memuat ulang halaman dari server, bukan dari cache. Isian yang belum disimpan pada formulir tanpa simpan otomatis tidak dipulihkan oleh peramban.

Tes: `internal/platform/web/no_store_test.go`.
