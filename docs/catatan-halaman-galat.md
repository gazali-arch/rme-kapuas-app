# Catatan: halaman galat 404/405 dan pesan PIN kosong

## A. 404/405 bawaan ServeMux
- `cmd/server/halaman_galat.go`: `galatRamah(mux, rend)` membungkus mux di `newHandler`, di dalam `authSvc.Wajib`,
  jadi pengguna belum masuk tetap dialihkan ke login lebih dulu.
- Hanya permintaan **tanpa pola cocok** (`mux.Handler` mengembalikan pola kosong) yang diperiksa. Respons 404 yang
  ditulis handler sendiri tidak pernah disentuh.
- Status tetap 404/405; header `Allow` untuk 405 dipertahankan.
- Dilewati: `HX-Request`, `X-Fragment`, `X-Autosave`, `Accept` berisi `json`, awalan `/static/` dan `/api/`.
- Template: `templates/pages/galat.html` (ikon, satu kalimat, satu tombol). Tombol menuju halaman awal peran bila
  ada sesi, selain itu ke `/`. `notfound.html` portal publik tidak diubah.

## B. PIN kosong
- `auth.ErrPINKosong` membungkus `ErrPINSalah`, dikembalikan `CekPIN` sebelum memeriksa hash dan tidak dihitung
  sebagai percobaan salah. `rajal.pesanTTD` menampilkan "Isi PIN tanda tangan.".
- Modul lain (lab, labkesda, ranap, manajemen) memakai `ErrPINSalah` lewat `errors.Is`, jadi PIN kosong di sana
  tetap berbunyi "tidak sesuai". Ubah daftar pesannya bila ingin seragam.
