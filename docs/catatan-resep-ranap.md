# Resep rawat inap ke Apotek

Temuan audit alur (Desember 2026): obat rawat inap hanya teks bebas di daftar MAR; tidak ada resep ke Apotek, stok tidak
terpotong, dan tidak ada tagihan obat. Pekerjaan dibagi beberapa PR kecil.

## Tahap 1 (PR ini): permintaan obat dari dokter
- `ranap.PermintaanObat` disimpan di dalam `Rawat` (JSON, tanpa migrasi): ID `O1`, `O2`, ..., waktu, penulis, item
  (`rajal.Resep`: kode KFA, nama, bentuk, dosis, aturan, jumlah), catatan, status `MENUNGGU` / `DISERAHKAN` / `BATAL`.
- Obat ditulis dengan kode KFA atau nama lengkap menurut katalog Fornas; nama yang cocok dengan beberapa sediaan ditolak
  (tulis kode KFA). Jumlah bilangan bulat 1 sampai 999, dosis dan aturan wajib, paling banyak 8 obat per permintaan.
- Hanya dokter (peran aktif `dokter`, sama dengan verifikasi instruksi lisan) yang menulis dan membatalkan permintaan.
  Pembatalan wajib beralasan dan hanya untuk yang masih `MENUNGGU`.
- Saat pasien dipulangkan, permintaan yang masih `MENUNGGU` otomatis `BATAL` (alasan tercatat). Rawat inap yang sudah
  pulang menolak permintaan baru.
- `KunciSerah(rid, id)` = `R-0001/O1` adalah kunci penyerahan Apotek (pengganti ID kunjungan). `penyerahan_obat` dan
  `mutasi_stok` memakai kolom teks tanpa kunci asing ke kunjungan, jadi tidak perlu migrasi.
- `TandaiObatDiserahkan` disiapkan untuk Apotek; belum dipanggil siapa pun di PR ini.
- Daftar Obat/MAR (catatan pemberian oleh perawat) tidak berubah.

## Belum (tahap berikutnya)
1. Apotek: antrean permintaan rawat inap, telaah, penyerahan (FEFO), lalu `TandaiObatDiserahkan`.
2. Retur obat rawat inap (stok kembali).
3. Tagihan rawat inap di Kasir (kamar, tindakan, obat).
4. Menautkan permintaan ke daftar MAR (otomatis membuat baris pemberian) dan narkotika/psikotropika.
5. Stok lemari obat ruangan (sub-stok) sebagai pengganti stok Apotek untuk obat siap pakai.
