# Indeks pencarian pasien di `loket.Store` (Langkah 3 audit penyimpanan)

Sebelumnya `Store.Cari` memanggil `urutPasien()`: menyalin dan mengurutkan seluruh pasien lalu memindainya satu per satu,
semuanya di dalam `Store.mu` yang dipakai bersama 26 Puskesmas. `TambahPasien` memindai seluruh pasien untuk cek NIK ganda
dan `SeqDarurat` memindai seluruh pasien untuk menghitung pasien darurat. Berkas: `internal/modules/loket/indeks_pasien.go`.

## Indeks (semuanya di bawah `Store.mu`, tanpa kunci baru)

| Indeks | Isi | Dipakai oleh |
|---|---|---|
| `kunci` | NIK, NoRM (huruf besar), NoBPJS, NIKIbu yang tidak kosong, ke ID pasien (satu ID per kunci, ID tambahan hanya bila kunci kembar) | `Cari` (kunci umum), cek NIK ganda |
| `nama` | hash FNV-1a 64-bit atas nama (huruf kecil per rune), tanggal lahir, desa, ke ID pasien | `Cari` (nama + tanggal lahir + desa); kandidat diverifikasi persis |
| `idUrut` + `idBaru` | semua ID terurut menurut **teks**; ID baru ditampung di `idBaru` (O(1) per pasien) dan digabung (merge O(N)) saat `urutPasien` dipanggil | `urutPasien` (daftar master, `PasienDesa`, salin data contoh) tanpa mengurutkan seluruh pasien |
| `darurat` | jumlah pasien darurat | `SeqDarurat` |

## Sinkronisasi

Pasien tidak pernah diubah atau dihapus setelah masuk, jadi indeks hanya bertambah lewat dua pintu:
`Store.masukkanPasien` (`TambahPasien`, termasuk `seed`) dan `Store.bangunIndeksPasien` (muat awal di `PakaiPenyimpan`,
yang append semua ID lalu mengurutkan sekali). `masukkanPasien` menolak ID yang sudah ada. Menyisip ID baru langsung ke
slice terurut tidak dipakai: setelah ID melewati P-9999, ID baru ("P-10000", ...) urut menurut teks di tengah dan
setiap sisipan memindahkan seluruh slice di bawah `Store.mu`.

`TestSemuaTulisanPasienLewatIndeks` menggagalkan tes bila kode lain menulis atau menghapus dari `Store.pasien` (kecuali
muat awal di `penyimpan.go`, yang hanya diperiksa memanggil `bangunIndeksPasien` sesudah mengisi peta), atau mengubah
kolom yang diindeks (NIK, NoRM, NoBPJS, NIKIbu, Nama, TglLahir, Desa, Darurat) di tempat. Tiga baris dikecualikan di tes:
nomor RM pasien baru sebelum masuk Store (`store.go`), tanggal lahir saat membaca baris database (`postgres.go`), dan
`d.Desa` pada data halaman yang bukan Pasien (`handlers.go`). Penjaga ini berbasis teks sumber dan tidak menangkap semua
kemungkinan (alias peta, fungsi bantu yang menerima peta, `*p = Pasien{}`, tulisan kedua di `penyimpan.go`); karena itu
fitur ubah atau soft-merge pasien di `loket.Store`, bila kelak ada, wajib memperbarui indeks lewat fungsi di
`indeks_pasien.go` dan menambah tesnya.

`urutPasien` mengubah indeks (menggabung `idBaru`) sehingga hanya boleh dipanggil dengan `Store.mu.Lock()`. Bila `mu`
kelak menjadi `RWMutex`, pemanggilnya tidak boleh memakai `RLock`. Biaya penggabungan itu (merge O(N), sekitar 4,8 MB
alokasi pada 300 ribu pasien) dibayar pada panggilan `urutPasien` berikutnya, bukan pada `TambahPasien`, dan tidak termasuk
dalam angka `TambahPasien` di bawah.

## Perilaku tidak berubah

Urutan hasil tetap urutan teks ID (P-10000 sebelum P-9999), tanpa batas jumlah hasil, semantik pencocokan sama (kunci
dibersihkan dari spasi dan dijadikan huruf besar; NIK, NIK ibu, dan BPJS persis; nama tanpa membedakan huruf besar
bersama tanggal lahir dan desa; pasien yang cocok lewat dua kolom muncul sekali). Tes kesetaraan membandingkan hasil
indeks dengan salinan pemindaian lama pada data acak berkasus tepi.

Cek NIK ganda memeriksa ulang kandidat dari indeks bersama: hanya pasien yang kolom **NIK**-nya sama yang dihitung
ganda. Ibu yang mendaftar dengan NIK yang sudah tercatat sebagai NIK ibu pada bayinya berhasil, seperti sebelumnya.

## Hasil benchmark (sandbox 8 vCPU, `-benchtime 20x`, data sintetis, tanpa PostgreSQL)

Sebelum = `origin/main` (1429faf) dengan berkas benchmark yang sama; sesudah = cabang ini. Satu kali jalan per sisi, jadi
angka kecil (mikrodetik) hanya indikatif.

| Operasi | 100 ribu sebelum | 100 ribu sesudah | 300 ribu sebelum | 300 ribu sesudah |
|---|---|---|---|---|
| `Cari` NIK | 29,6 ms | 3,8 µs | 137,8 ms | 3,7 µs |
| `Cari` NoRM | 30,0 ms | 2,6 µs | 133,3 ms | 3,6 µs |
| `Cari` BPJS | 31,5 ms | 3,1 µs | 134,0 ms | 4,0 µs |
| `Cari` NIK ibu | 31,4 ms | 4,9 µs | 135,5 ms | 5,0 µs |
| `Cari` nama + tgl + desa | 39,0 ms | 3,5 µs | 155,9 ms | 5,5 µs |
| `Cari` tidak ketemu | 31,0 ms | 0,7 µs | 133,8 ms | 1,0 µs |
| `Cari` paralel (8 goroutine) | 31,3 ms | 5,3 µs | 133,7 ms | 4,9 µs |
| Memori per `Cari` NIK | 2,4 MB | 328 B | 7,2 MB | 328 B |
| `TambahPasien` | 5,1 ms | 5,6 µs | 25,7 ms | 6,1 µs |
| `SeqDarurat` | 1,6 ms | 86 ns | 12,0 ms | 90 ns |
| Muat awal (hanya `PakaiPenyimpan`) | 33 ms | 132 ms | 124 ms | 525 ms |
| Heap tertahan setelah muat | 31 MB | 57 MB | 96 MB | 164 MB |

Harga indeks: heap bertambah sekitar 26 MB (100 ribu) dan 68 MB (300 ribu), dan muat awal lebih lama sekitar 0,4 detik
pada 300 ribu pasien (membangun tiga peta dan mengurutkan ID sekali). Angka dari data sintetis di sandbox; belum diukur
di server produksi dan tanpa jalur PostgreSQL.

Mengulang: `go test -run xxx -bench . -benchtime 20x ./internal/modules/loket/`. Untuk baseline, salin
`pasien_bench_test.go` ke checkout `origin/main` (hanya memakai API publik) lalu jalankan perintah yang sama.

## Belum

`master.go` (daftar master pasien, ringkasan) dan `PasienDesa` masih memindai semua pasien per permintaan (tidak lagi
mengurutkan). Itu masuk Langkah 7.
