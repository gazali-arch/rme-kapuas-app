# Catatan validasi saat simpan bagian formulir

Berlaku untuk bagian GHPR, Indera (registrasi mata dan telinga), dan HIV pada layar pemeriksaan (`POST /rme/poli/{vid}/simpan/{bagian}`).

## Aturan
- **Jenis kunjungan.** Bagian `hiv`, `ghpr`, dan `indera` hanya untuk kunjungan sakit. Kiriman ke bagian ini pada Kunjungan Sehat atau CKG ditolak dengan status 422 dan tidak disimpan. Layar Sehat dan CKG memang tidak memuat formulirnya, jadi penolakan hanya menutup kiriman langsung.
- **Galat per isian (GHPR dan Indera).** Isian yang dikirim diperiksa dengan `ValidasiGHPR` dan `ValidasiIndera` sebelum disimpan. Bila ada galat, seluruh bagian tidak disimpan, status 422, dan pesan menyebut tiap isian yang salah. Simpan otomatis (header `X-Autosave: 1`) menerima galat per isian pada kolom `err` di JSON, jadi isian di browser tidak hilang.
- **Peringatan lunak tidak memblokir.** Isian yang belum lengkap (misalnya kategori luka kosong) tetap boleh disimpan. Peringatannya muncul saat pemeriksaan diselesaikan.
- **HIV.** Hanya pemeriksaan jenis kunjungan. Validasi isian HIV saat simpan belum ditambahkan.

## Perubahan perilaku
Sebelumnya isian yang salah tetap tersimpan dan galatnya ditampilkan di bawah kolom. Sekarang isian yang salah tidak tersimpan sampai diperbaiki. Pasien yang sama bisa disimpan ulang setelah perbaikan.

Kode: `internal/modules/rajal/validasi_simpan.go`. Tes: `validasi_simpan_test.go`, `cmd/server/ghpr_test.go`, `indera_test.go`, `uji_celah_test.go`.
