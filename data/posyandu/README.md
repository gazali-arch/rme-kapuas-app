# Data e-Posyandu (tahap 1)

Dipakai `internal/modules/posyandu`. Semua berkas berversi (kolom `versi`); perubahan lewat *code review*.

## `kelompok.csv`: kelompok sasaran

Empat tombol besar di layar kader: Balita, Ibu hamil, Remaja, Pra-lansia dan lansia. Kolom `umur_min_bulan` dan
`umur_maks_bulan` membatasi siapa yang boleh dicatat di kelompok itu; `jk` `P` berarti hanya perempuan.

- Balita 0–59 bulan: batas umur tabel status gizi balita (Permenkes 2/2020).
- Remaja 10–18 tahun (120–227 bulan): Permenkes 25/2014. **Perlu konfirmasi** apakah Posyandu Remaja di Kapuas memakai
  rentang yang sama.
- Pra-lansia dan lansia mulai 45 tahun (540 bulan). **Perlu konfirmasi**: Posyandu ILP juga melayani usia dewasa
  (19–44 tahun); kelompok usia dewasa belum dibuat.
- Ibu hamil 10–54 tahun (120–659 bulan): batas ini hanya pagar salah pilih, bukan aturan klinis. **Perlu konfirmasi**.

## `isian.csv`: isian per kelompok

`jenis`: `desimal` (satu angka di belakang koma), `bulat`, atau `pilihan` (opsi dipisah `|`). `min`/`maks` adalah
pagar salah ketik, bukan ambang klinis. `jk` membatasi isian untuk jenis kelamin tertentu (mis. tablet tambah darah
remaja putri). Daftar isian disusun dari kegiatan meja Posyandu yang umum (timbang, ukur, LILA, tensi, vitamin A,
tablet tambah darah). **Perlu konfirmasi** daftar resmi format pencatatan Posyandu ILP yang dipakai Dinkes Kapuas.

## `ambang.csv`: ambang tambahan khusus Posyandu

Kader hanya melihat "Normal" atau "Perlu dirujuk ke nakes". Sumber: Buku KIA 2024
(`rme-kapuas-referensi/juknis/buku-pasien/buku-kia-2024.pdf`), lihat kolom `sumber`:
LiLA ibu hamil < 23,5 cm; tekanan darah ibu hamil ≥ 140/90 mmHg; LiLA balita 6–59 bulan < 12,5 cm (gizi kurang dan
buruk); LiLA balita < 6 bulan < 11,0 cm. Rincian dan hal yang perlu konfirmasi di `docs/catatan-posyandu.md`.

## `kbm.csv`: kenaikan berat badan minimal (KBM)

Dari baris "KBM (gr)" pada KMS Buku KIA 2024 (laki-laki dan perempuan sama). Rentang umur bulan harus bersambung.
Dipakai untuk menilai Naik (N) / Tidak naik (T) dibanding penimbangan bulan lalu.

## Ambang yang dipakai ulang dari `data/klinis/`

- Status gizi balita dan remaja: `antropometri-anak-2020.csv` dan `status-gizi-anak.csv` (sama dengan CKG). Kader
  melihat nama kategori (mis. "Berat badan kurang"); saran tindak lanjut klinis diganti "Rujuk ke nakes".
- Tekanan darah dewasa, IMT dewasa, lingkar perut: `ambang-ckg.csv`. Tekanan darah remaja 7–17 tahun:
  `ckg-sekolah-ambang.csv`. Ibu hamil memakai ambang Buku KIA di `ambang.csv`.

## `kunjungan.csv`: kode tindakan dan hasil kunjungan rumah

`jenis` `tindakan`: kode tindakan generik yang tampil ke kader (tanpa diagnosis). `KR-RUJUK` dan `KR-AJAK` wajib ada
karena dihitung aplikasi. `jenis` `hasil`: pilihan hasil kunjungan; `tutup` `ya` berarti tindak lanjut selesai.
