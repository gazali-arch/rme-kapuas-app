# Catatan: daftar laporan mengikuti izin peran

## Masalah
PR #286 membuat peran Dinkes tidak memegang `auth.IzinLaporanOrang`, sehingga `/rme/laporan/formulir-15`,
`/formulir-19` (+`.xlsx`) dan `/kunjungan-rumah` menjawab 403. Halaman `/rme/laporan/pmk` dan `/klaster` disusun dari
`data/laporan/katalog.csv` dan tetap menampilkan tautan itu kepada Dinkes.

## Perubahan
- `laporan.PerluIzinOrang(href)` (katalog.go) adalah satu-satunya daftar rute per orang di modul laporan. Pencocokannya
  awalan polos, sama dengan aturan `IzinLaporanOrang` di `cmd/server/main.go`: `formulir-15.xlsx` dan `formulir-150`
  ikut, `formulir-1`, `formulir-11`, `formulir-14` dan `pws` tidak.
- Handler daftar menyalin subtema dan menandai `HanyaPuskesmas` untuk peran tanpa izin. Katalog bersama tidak berubah.
- Templat `laporan_katalog.html`: baris ditampilkan tanpa tautan dan tombol, dengan keterangan "Hanya untuk Puskesmas
  (daftar per orang)". Baris itu tidak dihitung pada "N dari M laporan sudah dapat dibuka".
- Kapus, Admin Puskesmas, dan PJ Klaster memegang izin, jadi daftarnya tidak berubah.

## Tautan lain ke rute ini
- `workspace/menu.go:66` (ubin Kunjungan rumah) sudah memakai `izin: auth.IzinLaporanOrang`; tidak perlu diubah.
- Tautan lain hanya ada di templat halaman laporan itu sendiri (form/unduhan), yang hanya terbuka bagi pemegang izin.
- Dasbor tidak menautkan ke rute tersebut.

## Risiko
Daftar rute di `rutePerOrang` dan aturan di `cmd/server/main.go` harus diubah bersama. Aturan baru di middleware
perlu ditambahkan ke `rutePerOrang` agar katalog tidak menampilkan tautan 403.
