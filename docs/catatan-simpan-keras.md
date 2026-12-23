# Catatan penguatan simpan bagian formulir

Menindaklanjuti temuan penguji dan peninjau atas PR #252 dan #255. Berlaku untuk `POST /rme/poli/{vid}/simpan/{bagian}`.

- **Isian terlalu panjang tidak dibuang diam-diam.** Isian tunggal lebih dari 4000 karakter dulu dibuang dan nilai lama tertimpa kosong. Sekarang seluruh kiriman ditolak (422) dengan pesan "isian ... terlalu panjang", baik dari tombol Simpan maupun simpan otomatis. Nilai lama tetap.
- **Jenis isi.** Hanya `application/x-www-form-urlencoded` dan `multipart/form-data` diterima. Jenis lain (mis. JSON) dulu menghasilkan formulir kosong yang mengosongkan bagian; sekarang dijawab 415.
- **Batas badan.** Kiriman paling besar 1 MiB (`http.MaxBytesReader`), lebih dari itu dijawab 400.
- **Galat tampil di kotak centang.** `static/js/app.js` (`tandaiErr`) menaruh galat sekali di bawah kelompok kotak centang, bukan di tiap kotak, dan menghapusnya saat sudah benar. Belum diuji di peramban (Playwright belum tersedia); hanya diperiksa sintaksnya.
- **Peringatan saat selesai.** Isian GHPR atau Indera yang tersimpan dengan galat (lewat simpan otomatis) memunculkan peringatan lunak "ada isian yang belum benar". Peringatan tidak memblokir.

Tes: `cmd/server/simpan_keras_test.go`.
