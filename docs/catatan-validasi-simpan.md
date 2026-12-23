# Catatan validasi saat simpan bagian formulir

Berlaku untuk bagian GHPR, Indera (registrasi mata dan telinga), dan HIV pada layar pemeriksaan (`POST /rme/poli/{vid}/simpan/{bagian}`).

## Aturan
- **Jenis kunjungan.** Bagian `hiv`, `ghpr`, dan `indera` hanya untuk kunjungan sakit. Kiriman ke bagian ini pada Kunjungan Sehat atau CKG ditolak dengan status 422 dan tidak disimpan, baik dari tombol Simpan maupun simpan otomatis. Layar Sehat dan CKG memang tidak memuat formulirnya, jadi penolakan hanya menutup kiriman langsung.
- **Galat per isian, tombol Simpan (GHPR dan Indera).** Isian yang salah menolak seluruh bagian (422) dan tidak disimpan. Halaman penolakan memuat ulang isian yang baru diketik, lengkap dengan galat di bawah kolomnya, sehingga petugas tidak mengetik ulang.
- **Simpan otomatis.** Isian setengah jadi tetap disimpan supaya isian benar lain tidak hilang. Galat per isian dikembalikan pada kolom `err` dan tampil di bawah kolom.
- **Terkunci.** Pemeriksaan yang sudah selesai tetap dijawab 409 (terkunci), bukan 422.
- **Peringatan lunak tidak memblokir.** Isian yang belum lengkap (misalnya kategori luka kosong) tetap boleh disimpan. Peringatannya muncul saat pemeriksaan diselesaikan.
- **HIV.** Hanya pemeriksaan jenis kunjungan. Validasi isian HIV saat simpan belum ditambahkan.

## Perubahan perilaku
Sebelumnya isian yang salah dari tombol Simpan tetap tersimpan dan galatnya ditampilkan di bawah kolom. Sekarang tombol Simpan menolaknya sampai diperbaiki. Simpan otomatis tidak berubah, kecuali galat per isian kini ikut ditampilkan.

Kode: `internal/modules/rajal/validasi_simpan.go`. Tes: `validasi_simpan_test.go`, `cmd/server/ghpr_test.go`, `indera_test.go`, `uji_celah_test.go`.
