# Catatan: luapan pada `Persepuluhan`

## Masalah
`antropometri.Persepuluhan` dan salinannya `rajal.Persepuluhan` (ckg.go) memakai `strconv.Atoi` lalu `b*10 + p`.
Akibatnya:
- `922337203685477581` lolos `Atoi`, tetapi `b*10` meluap int64 menjadi nilai negatif dengan `ok=true`, sehingga
  lolos pemeriksaan maksimum (`n > Maks`) di pemanggil.
- `Atoi` menerima tanda: `+31,5` lolos; `1.-5` (tanda di pecahan) lolos dan mengurangi hasil; `-0` lolos.
- Hasil besar juga bisa meluap di pemanggil lanjutan (mis. `imtPersepuluhan`: `bb*1_000_000`).

## Perbaikan (di sumber)
- `antropometri.Persepuluhan` ditulis ulang: hanya digit ASCII 0-9, tanpa tanda, pecahan tepat nol atau satu digit,
  bagian bulat dibatasi `MaksBulatPersepuluhan` (1.000.000) pada tiap langkah akumulasi, jadi luapan mustahil.
  Nol di depan boleh. Spasi di tepi dibuang.
- `rajal.Persepuluhan` kini hanya meneruskan ke `antropometri.Persepuluhan` (satu implementasi).
- Hasil terbesar 10.000.009; `imtPersepuluhan` tetap di bawah 1e14 sehingga aman.

## Pemanggil
Semua pemanggil (CKG, ANC, PTM, PMT, gigi, lab, KIA, posyandu, ranap, `galatIndera` jenis desimal1) memakai angka
tak bertanda, sehingga tidak ada yang berubah untuk nilai sah. Nilai di atas 1.000.000 (bagian bulat) kini ditolak.
`perseratus` (dioptri lensa, tanda +/- sah) tidak diubah: bagian bulat dibatasi 2 digit, jadi tidak bisa meluap.
`reporting.Persepuluhan(bagian, total)` adalah fungsi lain (persen) dan tidak dibahas di sini.

## Tes
`internal/antropometri/persepuluhan_luapan_test.go`, `internal/modules/rajal/persepuluhan_luapan_test.go`,
`internal/modules/rajal/indera_luapan_test.go`.
