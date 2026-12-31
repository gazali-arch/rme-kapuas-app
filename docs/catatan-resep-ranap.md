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

## Tahap 2: Apotek menyerahkan
- Antrean Apotek (`/rme/apotek`) punya bagian "Resep rawat inap": permintaan MENUNGGU, dan yang DISERAHKAN hari ini.
- Layar `/rme/apotek/ranap/{rid}/{pid}`: pasien, ruang, DPJP, alergi dari asesmen awal (bila diisi), catatan dokter, rencana
  stok FEFO, telaah resep, dan nama penerima (perawat ruangan). Izin sama dengan layar Apotek lain (`IzinApotek`); rawat
  inap Puskesmas lain tidak terlihat (404).
- Penyerahan memakai `apotek.Store.Serahkan` yang sama dengan resep rawat jalan (telaah wajib, FEFO, mutasi stok, tulis ke
  PostgreSQL dalam satu transaksi), dengan kunci `R-0001/O1` (`ranap.KunciSerah`) pengganti ID kunjungan. `penyerahan_obat`
  dan `mutasi_stok` memakai kolom teks tanpa kunci asing, jadi tanpa migrasi.
- Setelah stok terpotong, permintaan ditandai DISERAHKAN di rawat inap (stok dulu, penandaan kedua; tidak atomik).
  - Bila penandaan gagal, layar Apotek menampilkan "Selesaikan penandaan": tombol itu hanya menandai, tanpa memotong stok
    lagi dan tanpa meminta telaah atau penerima ulang. Antrean menandainya "Stok terpotong, penandaan belum selesai".
  - Dokter tidak dapat membatalkan permintaan yang penyerahannya sudah tercatat (`ranap.Store.CekSerah`, dipasang di main).
  - Dokter membatalkan tepat di tengah proses: stok terpotong, penandaan ditolak; pesan galat menyebutnya dan penyerahan
    tetap tercatat di Apotek. Pasien dipulangkan di tengah proses: sama, dengan pesan sendiri.
- Stok kurang: obat yang tersedia tetap diserahkan; nama obat yang kurang tercatat pada penandaan (`SerahObat.Kurang`) dan
  tampil di rawat inap ("Diserahkan sebagian"). Sisanya harus ditulis dokter sebagai permintaan baru.
- Penyerahan rawat inap ikut dihitung di laporan pemakaian obat dan e-Kinerja karena memakai tabel yang sama.
- Etiket obat untuk resep rawat inap belum ada.

## Belum (tahap berikutnya)
1. Retur obat rawat inap (stok kembali).
2. Tagihan rawat inap di Kasir (kamar, tindakan, obat).
3. Menautkan permintaan ke daftar MAR (otomatis membuat baris pemberian) dan narkotika/psikotropika.
4. Stok lemari obat ruangan (sub-stok) sebagai pengganti stok Apotek untuk obat siap pakai.
5. Etiket untuk resep rawat inap.
6. Narkotika dan psikotropika: katalog Fornas belum memuat golongan obat, jadi obat tunggal tidak diperlakukan khusus.
7. Lencana notifikasi Apotek belum menghitung permintaan rawat inap.
