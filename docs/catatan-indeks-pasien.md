# Indeks pencarian pasien di `loket.Store` (Langkah 3 audit penyimpanan)

Sebelumnya `Store.Cari` memanggil `urutPasien()`: menyalin dan mengurutkan seluruh pasien lalu memindainya satu per satu,
semuanya di dalam `Store.mu` yang dipakai bersama 26 Puskesmas. `TambahPasien` memindai seluruh pasien untuk cek NIK ganda
dan `SeqDarurat` memindai seluruh pasien untuk menghitung pasien darurat. Berkas: `internal/modules/loket/indeks_pasien.go`.

## Indeks (semuanya di bawah `Store.mu`, tanpa kunci baru)

| Indeks | Isi | Dipakai oleh |
|---|---|---|
| `kunci` | NIK, NoRM (huruf besar), NoBPJS, NIKIbu yang tidak kosong, ke ID pasien (satu ID per kunci, ID tambahan hanya bila kunci kembar) | `Cari` (kunci umum), cek NIK ganda |
| `nama` | hash FNV-1a 64-bit atas nama (huruf kecil per rune), tanggal lahir, desa, ke ID pasien | `Cari` (nama + tanggal lahir + desa); kandidat diverifikasi persis |
| `idUrut` | semua ID terurut menurut **teks** | `urutPasien` (daftar master, `PasienDesa`, salin data contoh) tanpa mengurutkan ulang |
| `darurat` | jumlah pasien darurat | `SeqDarurat` |

## Sinkronisasi

Pasien tidak pernah diubah atau dihapus setelah masuk, jadi indeks hanya bertambah lewat dua pintu:
`Store.masukkanPasien` (`TambahPasien`, termasuk `seed`) dan `Store.bangunIndeksPasien` (muat awal di `PakaiPenyimpan`,
yang append semua ID lalu mengurutkan sekali). `TestSemuaTulisanPasienLewatIndeks` menggagalkan tes bila ada kode lain
yang menulis `Store.pasien`. Bila kelak ada ubah, hapus, atau soft-merge pasien di `loket.Store`, wajib memperbarui
indeks lewat fungsi yang sama.

## Perilaku tidak berubah

Urutan hasil tetap urutan teks ID (P-10000 sebelum P-9999), tanpa batas jumlah hasil, semantik pencocokan sama (kunci
dibersihkan dari spasi dan dijadikan huruf besar; NIK, NIK ibu, dan BPJS persis; nama tanpa membedakan huruf besar
bersama tanggal lahir dan desa; pasien yang cocok lewat dua kolom muncul sekali). Tes kesetaraan membandingkan hasil
indeks dengan salinan pemindaian lama pada data acak berkasus tepi.

Cek NIK ganda memeriksa ulang kandidat dari indeks bersama: hanya pasien yang kolom **NIK**-nya sama yang dihitung
ganda. Ibu yang mendaftar dengan NIK yang sudah tercatat sebagai NIK ibu pada bayinya berhasil, seperti sebelumnya.

## Hasil benchmark (sandbox 8 vCPU, `-benchtime 20x`, data sintetis, tanpa PostgreSQL)

| Operasi | 100 ribu sebelum | 100 ribu sesudah | 300 ribu sebelum | 300 ribu sesudah |
|---|---|---|---|---|
| `Cari` NIK | 28,5 ms | 2,8 µs | 125 ms | 4,4 µs |
| `Cari` NoRM | 28,3 ms | 2,7 µs | 128 ms | 3,5 µs |
| `Cari` BPJS | 27,5 ms | 2,4 µs | 128 ms | 2,9 µs |
| `Cari` NIK ibu | 28,2 ms | 4,1 µs | 126 ms | 5,3 µs |
| `Cari` nama + tgl + desa | 36,3 ms | 3,7 µs | 149 ms | 5,1 µs |
| `Cari` tidak ketemu | 28,7 ms | 0,6 µs | 126 ms | 0,8 µs |
| `Cari` paralel (8 goroutine) | 29,2 ms | 5,1 µs | 133 ms | 4,7 µs |
| Memori per `Cari` NIK | 2,4 MB | 328 B | 7,2 MB | 328 B |
| `TambahPasien` | 3,2 ms | 0,28 ms | 24,7 ms | 0,21 ms |
| `SeqDarurat` | 1,5 ms | 72 ns | 11,4 ms | 83 ns |
| Muat awal (`PakaiPenyimpan`) | 43 ms | 143 ms | 155 ms | 560 ms |
| Heap tertahan setelah muat | 31 MB | 57 MB | 96 MB | 164 MB |

Harga indeks: heap bertambah sekitar 26 MB (100 ribu) dan 68 MB (300 ribu), dan muat awal lebih lama sekitar 0,4 detik
pada 300 ribu pasien. Angka dari data sintetis di sandbox; belum diukur di server produksi dan tanpa jalur PostgreSQL.
Benchmark: `go test -run xxx -bench . -benchtime 20x ./internal/modules/loket/`.

## Belum

`master.go` (daftar master pasien, ringkasan) dan `PasienDesa` masih memindai semua pasien per permintaan (tidak lagi
mengurutkan). Itu masuk Langkah 7.
