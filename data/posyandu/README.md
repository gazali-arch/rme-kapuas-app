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

Hanya ambang yang belum ada di `data/klinis/`. Kader hanya melihat "Normal" atau "Perlu dirujuk ke nakes".

- LILA ibu hamil kurang dari 23,5 cm: definisi operasional indikator ibu hamil risiko KEK di e-PKP Klaster 2
  (`rme-kapuas-referensi/repo-terkait/pkp-puskesmas/data/klaster_ibu_anak.js`). **Perlu konfirmasi** terhadap Buku KIA
  2024 (teks PDF belum dapat dibaca otomatis).
- LILA balita 6–59 bulan kurang dari 11,5 cm: sumber yang sama (definisi operasional gizi buruk). **Perlu konfirmasi**.

## Ambang yang dipakai ulang dari `data/klinis/`

- Status gizi balita dan remaja: `antropometri-anak-2020.csv` dan `status-gizi-anak.csv` (sama dengan CKG). Kader
  melihat nama kategori (mis. "Berat badan kurang"); saran tindak lanjut klinis diganti "Rujuk ke nakes".
- Tekanan darah dewasa, IMT dewasa, lingkar perut: `ambang-ckg.csv`. Tekanan darah remaja 7–17 tahun:
  `ckg-sekolah-ambang.csv`. **Perlu konfirmasi** ambang tekanan darah ibu hamil (sementara memakai ambang dewasa CKG).

## `kunjungan.csv`: kode tindakan dan hasil kunjungan rumah

`jenis` `tindakan`: kode tindakan generik yang tampil ke kader (tanpa diagnosis). `KR-RUJUK` dan `KR-AJAK` wajib ada
karena dihitung aplikasi. `jenis` `hasil`: pilihan hasil kunjungan; `tutup` `ya` berarti tindak lanjut selesai.
