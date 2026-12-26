# Catatan: resep racikan (rawat jalan)

Rujukan: AGENTS.md 10.4 dan 10.7 (aritmetika desimal presisi, narkotika tidak dibulatkan), Playbook SATUSEHAT Pelayanan Kefarmasian bagian peresepan racikan (repo referensi, `satusehat/interoperabilitas/teks/playbook-pelayanan-kefarmasian.txt`, tabel 5 sampai 7).

## Yang dibuat

Dokter menambah satu baris resep racikan dari formulir "Tambah resep racikan" di bagian Resep (`POST /rme/poli/{vid}/resep-racikan`, hanya peran yang boleh mengubah resep). Dua jenis:

| Jenis | Dokter mengisi | Kebutuhan sediaan |
|---|---|---|
| d.t.d. | dosis zat per satuan jadi dan satuannya, kekuatan sediaan dan satuannya (mg, g, mcg; boleh berbeda, dikonversi), jumlah satuan jadi | dosis x jumlah jadi / kekuatan sediaan |
| non-d.t.d. | jumlah sediaan yang dibagi, jumlah satuan jadi | jumlah sediaan apa adanya |

Contoh Playbook: 125 mg per kapsul x 20 kapsul dari tablet 500 mg = 5 tablet (ada di tes `TestHitungRacikanContohPlaybook`).

Bentuk akhir: kapsul, bungkus (puyer), pot (salep atau krim). `Resep.Bentuk` untuk pot berisi "Racikan salep (pot)" sehingga aturan paket obat "sediaan salep" (paket P.2) berlaku. Satu racikan memuat 1 sampai 6 bahan. Setiap bahan adalah produk induk KFA (kode 92) dari daftar Fornas, ditulis dengan kode KFA atau nama lengkap. Nama dan kode bahan selalu diambil dari katalog, bukan dari formulir. Nama yang cocok dengan beberapa obat ditolak dengan daftar kandidat dan kodenya.

## Hitungan

- `math/big` (bilangan rasional tepat). Tidak ada `float`. Masukan desimal: angka saja, koma atau titik, paling banyak 7 angka bulat dan 4 angka di belakang koma. Notasi ilmiah, tanda, pecahan, nol, dan negatif ditolak. Titik dengan tepat tiga angka di belakangnya ("1.000") ditolak karena bisa berarti seribu; desimal ditulis dengan koma.
- Non-narkotika: stok dipotong dibulatkan ke atas (7,5 tablet menjadi 8; dua racikan yang masing-masing butuh 7,5 tablet memotong 16, bukan 15). Nilai tepat tetap tampil ("7,5"). Bila tidak habis dibagi pada 4 desimal, tampil dengan awalan "±".
- Narkotika: tidak dibulatkan. Bahan yang ditandai narkotika dengan kebutuhan tidak bulat ditolak dengan pesan yang menyebut kebutuhannya, supaya dokter menyesuaikan dosis atau jumlah.
- Batas: jumlah satuan jadi 1 sampai 999, kebutuhan satu bahan paling banyak 100.000 sediaan.
- Mengubah jumlah satuan jadi pada baris racikan menghitung ulang lebih dulu. Hasil tidak sah ditolak dan data tidak berubah.

## Apotek

`rencana()` mengubah satu resep racikan menjadi satu baris induk (jumlah satuan jadi, tanpa alokasi stok) diikuti satu baris per bahan yang memotong stok dengan FEFO. Racikan dibuat semua-atau-tidak: bila stok salah satu bahan kurang, tidak ada bahan yang dipotong, induk tercatat Diberi 0 ("Racikan tidak dapat dibuat"), baris bahan yang kurang menampilkan kekurangannya, dan stok yang tadi dicoba ambil tersedia lagi bagi baris resep berikutnya. Penyerahan, mutasi stok, dan penyimpanan `penyerahan_obat` (jsonb) memakai jalur yang sama, jadi tidak ada migrasi. Stok bahan yang dipakai racikan dan baris biasa pada resep yang sama tidak dihitung dua kali. Racikan yang datanya tidak sah (mis. diubah di luar aplikasi) tidak diserahkan dan stok tidak disentuh. Racikan yang ditandai "tebus di luar" tidak punya baris bahan.

Etiket: satu label per racikan (bukan per bahan). Satuan dari bentuk (kapsul, bungkus, pot). Pot berlabel obat luar.

## Keamanan dan privasi

- Penjagaan HIV sama dengan tambah, ubah, dan hapus resep: kunjungan HIV oleh yang tidak berhak dijawab 403 netral dan resep tidak berubah (tes `TestResepRacikanKunjunganHIVTertutup`, `TestStoreRacikan`).
- Audit `CREATE resep racikan` dengan target ID kunjungan saja, tanpa kode atau nama obat (docs/catatan-jejak-tanpa-isi.md).
- Peringatan alergi obat mengenali nama bahan karena nama racikan memuat nama semua bahan.
- Resep racikan tidak tersedia pada kunjungan Pustu (obat Pustu dibatasi daftar pelimpahan wewenang). Penolakan ada di handler dan di `Store.TambahRacikanJaga`.
- Baris racikan memakai `Resep.Kfa` = `RACIK-n` (unik dalam satu resep). Itu bukan kode KFA; kode KFA bahan ada di `Racikan.Bahan`. Pemetaan SATUSEHAT nanti wajib melewati baris berawalan `RACIK-` dan memakai bahannya.
- Baris bahan yang kolom obatnya kosong tetapi kolom lain terisi ditolak dengan pesan, tidak dibuang diam-diam.
- Resep biasa tidak mendapat kunci JSON baru (`omitempty`), jadi sidik tanda tangan kunjungan lama tidak berubah.

## Batas yang disengaja dan perlu keputusan

1. **Stok dipotong bulat.** AGENTS 10.4 menyebut stok dipotong dengan nilai asli (mis. 7,5 tablet), tetapi stok Puskesmas disimpan sebagai bilangan bulat satuan terkecil. Sekarang stok dipotong dibulatkan ke atas, dan nilai tepat tercatat pada baris bahan (`hitung`). Mencatat stok pecahan butuh perubahan skema stok dan LPLPO. Menunggu keputusan Zali.
2. **Penanda narkotika diisi dokter.** Repo referensi tidak memuat daftar narkotika dan psikotropika resmi, dan katalog Fornas tidak memuat golongan obat. Bahan narkotika karena itu ditandai dengan kotak centang oleh dokter. Bila lupa dicentang, bahan dibulatkan ke atas seperti non-narkotika, dan layar Apotek tidak dapat membedakannya dari bahan non-narkotika (bahan yang dicentang tampil dengan label "narkotika"). Daftar resmi yang berversi (disebut "perlu konfirmasi") diperlukan agar penandaan otomatis dan tidak bergantung pada ingatan dokter.
3. **SATUSEHAT belum dikirim.** Pemetaan `Medication.ingredient` (numerator, denominator, `orderableDrugForm`) sesuai Playbook belum dibuat karena SATUSEHAT rawat jalan menunggu akun dan dokumen resmi. Data yang disimpan (kode KFA bahan, kekuatan, jumlah, bentuk) cukup untuk pemetaan itu nanti.
4. **Tagihan.** Racikan dihitung satu jenis obat pada usulan paket obat. Aturan tarif khusus racikan belum ada di data tarif.
5. **Kekuatan sediaan diketik dokter.** Katalog Fornas tidak memuat kekuatan per sediaan sebagai angka terpisah.
6. **Cetak resume dan rujukan.** Racikan tampil sebagai satu baris obat dengan nama, dosis, aturan, dan jumlah. Rincian bahan belum dicetak.
