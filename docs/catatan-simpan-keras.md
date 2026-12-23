# Catatan penguatan simpan bagian formulir

Menindaklanjuti temuan penguji dan peninjau atas PR #252 dan #255. Berlaku untuk `POST /rme/poli/{vid}/simpan/{bagian}`.

- **Isian terlalu panjang tidak dibuang diam-diam.** Isian tunggal lebih dari 4000 karakter dulu dibuang dan nilai lama tertimpa kosong. Sekarang seluruh kiriman ditolak (422) dengan pesan "isian ... terlalu panjang", baik dari tombol Simpan maupun simpan otomatis. Nilai lama tetap.
- **Jenis isi.** Hanya `application/x-www-form-urlencoded` yang diterima (semua formulir bagian dan simpan otomatis memakainya). Jenis lain, termasuk JSON dan multipart, dulu menghasilkan formulir kosong yang mengosongkan bagian; sekarang dijawab 415. Untuk simpan otomatis, jawabannya JSON supaya klien JS menampilkan pesan yang benar.
- **Batas.** Kiriman paling besar 1 MiB (`http.MaxBytesReader`), lebih dari itu dijawab 413. Batas 4000 dihitung per karakter (bukan byte) dan berlaku untuk tiap nilai, termasuk nilai ganda.
- **Galat tampil di kotak centang.** `static/js/app.js` (`tandaiErr`) menaruh galat sekali di bawah kelompok kotak centang, bukan di tiap kotak, dan menghapusnya saat sudah benar. Belum diuji di peramban (Playwright belum tersedia); hanya diperiksa sintaksnya.
- **Peringatan saat selesai.** Isian GHPR atau Indera yang tersimpan dengan galat (lewat simpan otomatis) memunculkan peringatan lunak "ada isian yang belum benar". Peringatan tidak memblokir.

Tes: `cmd/server/simpan_keras_test.go`.
