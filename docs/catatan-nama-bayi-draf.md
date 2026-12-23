# Catatan deteksi nama bayi draf

Nama bayi yang masih berupa draf pendaftaran ditolak pada Data Kelahiran dan tidak dihitung siap kirim (`ranap.NamaBayiDraf`).

Aturan sekarang: setelah huruf kecil dan titik diganti spasi, kata pertama adalah `by`, `bayi`, `bayinya`, atau `baby`, dan kata kedua adalah `ny`, `nyonya`, `ibu`, atau `mrs`. Contoh yang tertangkap: "By. Ny. Sari", "Bayi Ny Sari", "Baby Ny. Sari", "Bayi Ibu Sari", "Bayinya Ny. Sari". Nama kosong juga dianggap draf.

Sebelumnya hanya lima awalan persis yang dikenali, sehingga penguji dapat melewatkan "Bayi Ny Sari" atau "By. Nyonya Sari" (temuan penguji ronde 4).

Batas: nama bayi yang sebenarnya diawali "Bayi Ibu" atau "By Ny" akan dianggap draf. Kemungkinannya kecil dan petugas dapat menulis nama lain. Pemeriksaan nama hanya berjalan saat nomor transaksi diubah (`poned.go`); itu tidak diubah di sini.

Tes: `internal/modules/ranap/nama_bayi_draf_test.go`.
