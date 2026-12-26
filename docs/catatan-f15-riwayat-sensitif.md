# Formulir 15: penyamaran berdasarkan riwayat pasien

Temuan agen keamanan setelah #331: `HitungF15` hanya menilai diagnosis kunjungan meninggal itu sendiri
(`Poli.Sensitif || DxSensitif(e.Dx)`). Pasien yang pernah berobat dengan F20.x, HIV, atau TB, lalu meninggal dengan
diagnosis lain (mis. J18.9), tampil lengkap (NIK, nama, alamat) bagi Kapus.

## Perubahan

- `HitungF15` kini juga menyamarkan baris bila pasiennya pernah punya kunjungan sensitif di Puskesmas mana pun
  (`Handler.riwayatSensitif`), sama seperti rekap kunjungan rumah (`tandaiRiwayatSensitif`). Baris sensitif memakai
  penyamaran yang sudah ada: 2-3 karakter awal NIK, nama, alamat, dan diagnosis diganti "Diagnosis sensitif".
- Penelusuran riwayat dipindah ke satu fungsi bersama (`riwayatSensitif`, `internal/modules/laporan/sensitif.go`) yang
  dipakai F15 dan rekap kunjungan rumah. Perilaku rekap kunjungan rumah tidak berubah.
- Peran klinis (`samarSensitif` salah) tetap melihat lengkap.

## Batas

- Hanya Formulir 15. Formulir 19 (kelahiran) memakai `pasienSensitif` yang sudah menelusuri riwayat pada unit lingkup;
  tidak diubah di sini.
- Penelusuran riwayat lintas Puskesmas dilakukan dengan penyimpanan memori; jalur PostgreSQL hanya terverifikasi lewat CI.
- Dampak angka: jumlah baris F15 tidak berubah, hanya isi kolom identitas dan diagnosis baris yang pasiennya punya
  riwayat sensitif.

## Tes

`internal/modules/laporan/f15_riwayat_test.go`: pasien dengan kunjungan F20.0 lalu meninggal dengan J18.9 tersamar bagi
peran non-klinis dan lengkap bagi peran klinis. Tes gagal tanpa perubahan di `formulir15.go`.
