# Tagihan rawat inap di Kasir (migrasi 00069, Gelombang 2a-1)

Kasir menagih pasien yang sudah dipulangkan secara klinis di `/rme/loket/kasir/ranap`. Pemulangan di `ranap` tidak
diblokir tagihan; Kasir melihat daftar "Menunggu penagihan". Kuitansi PDF ber-QR (jenis `KWR`), pembatalan kuitansi, dan
rekap kas menyusul di PR 2a-2.

## Penyimpanan
- `tagihan_ranap`: satu baris per rawatan (`rawat_id`), tanpa DELETE/TRUNCATE. Kolom: penjamin (`UMUM`/`BPJS`), status
  (`BELUM`/`LUNAS`/`DITANGGUNG_JKN`), `items` jsonb, `total` integer rupiah, metode, nomor kuitansi, waktu bayar, riwayat
  `batal` jsonb, dan `versi`.
- `nomor_kuitansi_ranap`: penghitung atomik per Puskesmas dan bulan WIB. Format nomor `KWR/<UNIT>/<YYYY>/<MM>/<NNNN>`.
  Penghitung dinaikkan di transaksi yang sama dengan pembayaran: pembayaran yang gagal tidak menghabiskan nomor, dua kasir
  tidak pernah mendapat nomor yang sama, dan nomor kuitansi yang dibatalkan tidak dipakai lagi.
- Trigger `tagihan_ranap_jaga`: total sama dengan jumlah rincian; rincian dan total terkunci saat `LUNAS`; satu-satunya
  perubahan sah pada `LUNAS` adalah pembatalan hari yang sama (WIB, fungsi `tagihan_ranap_hari_sama`) ke `BELUM`, yang
  memindahkan kuitansi lama ke `batal` (append-only), mengosongkan nomor aktif, dan membiarkan rincian sama agar dapat
  direvisi lalu ditagih ulang dengan nomor baru. `DITANGGUNG_JKN` final. `versi` harus naik satu pada setiap perubahan.
- Saat `BELUM` menjadi `LUNAS`, trigger menimpa `dibayar_at` dengan jam database (jendela pembatalan tidak dapat digeser
  aplikasi) dan memeriksa nomor kuitansi: persis bentuk baku `KWR/<UNIT>/<YYYY>/<MM>/<NNNN>` (empat digit berlapis nol, jadi
  `00001` tidak lolos sebagai varian `0001`), milik Puskesmas itu, urutannya sama dengan nilai penghitung bulan itu yang
  baru dinaikkan di transaksi yang sama, dan tidak ada di riwayat `batal` tagihan itu. Sisa celah yang diterima: nomor yang pernah dibatalkan di tagihan LAIN tidak dicegah trigger; hanya penghitung
  (yang tidak pernah mundur) yang menjamin nomor tidak terbit dua kali.
- `dokumen_terbit`: CHECK jenis diperluas dengan `KWR` (dipakai 2a-2).

## Aturan hitung (data berversi, bukan kode)
`data/tarif/tagihan-ranap.csv` memetakan komponen ke kode tarif Perda, menetapkan kelompok tarif yang boleh dipilih
manual, dan memuat `mulai_berlaku` (tanggal go-live: hanya rawatan yang dipulangkan pada atau setelah tanggal itu muncul di
daftar Kasir dan dapat dibuka tagihannya, supaya riwayat pulang lama tidak tampil sebagai tunggakan saat rilis; sesuaikan
saat rilis). `data/tarif/hari-libur.csv` memuat tanggal merah. Server menolak start bila kode tidak ada di tarif aktif.
- Otomatis: administrasi E.1 (1 kali), kamar E.2 dan gizi E.3 per hari rawat (minimal 1 hari), kamar bersalin E.4 per hari
  pada rawat kebidanan, visite dokter dari tanggal (WIB) yang punya CPPT dokter: Senin sampai Jumat E.10, Sabtu dan Minggu
  E.11. Hari kerja yang jatuh pada tanggal merah tetap E.10 dan ditandai "perlu konfirmasi".
- Sumber visite: kolom profesi CPPT diisi bebas oleh penulisnya (pilihan DOKTER/PERAWAT/...), bukan peran akun. Visite
  dihitung dari isian itu dan belum diverifikasi; Kasir tidak melihat isi CPPT sehingga tidak punya dasar menilai
  kebenarannya. Baris E.10/E.11 menyebut tanggal yang dihitung dan sumbernya, dan jejak CREATE memuat jumlah hari. Perbaikan
  akar (menyimpan peran aktif penulis CPPT di modul `ranap`) menunggu keputusan pemilik dan harus selesai sebelum tagihan ini
  dipakai memungut uang tunai.
- Kalender tanggal merah baru memuat tanggal tetap nasional (1 Jan, 1 Mei, 1 Jun, 17 Agu, 25 Des). Libur keagamaan dan cuti
  bersama bergeser tiap tahun; tambahkan sebagai baris `YYYY-MM-DD` dari SKB 3 Menteri lewat tinjauan kode.
- Obat: satu paket Perda (P.1 sampai P.3, aturan `paket-obat.csv`) per permintaan berstatus `DISERAHKAN`, dihitung dari obat
  bersih (`ObatBersih`: diserahkan dikurangi yang stoknya kurang). Baris `asal=OBAT` membawa `ref` = ID permintaan.
  `Sinkron` hanya mengganti baris `OBAT` selama tagihan `BELUM`; titik perluasan retur obat (2b) ada di `ObatBersih`.
- Manual (Kasir): kelompok Pelayanan Rawat Inap, Laboratorium, dan Transportasi Ambulans. Baris manual dengan kode sama
  digabung (maks. 99); ditolak bila baris otomatis berkode sama masih ada. Baris `OBAT` tidak dapat dihapus Kasir.
- BPJS aktif (kunjungan asal berpenjamin BPJS dan kepesertaan `AKTIF`) langsung `DITANGGUNG_JKN`: tanpa rincian, kuitansi,
  maupun pembayaran pasien. Kepesertaan tidak aktif diperlakukan Umum. Penjamin dibekukan saat tagihan dibuka (saat pasien
  dipulangkan, lewat `SetelahPulang`; bila gagal, saat Kasir membukanya).

## Batas pandang Kasir
Halaman Kasir hanya memuat nama pasien, nomor RM, tempat tidur, tanggal masuk dan pulang, serta rincian tarif. Tanpa
diagnosis, indikasi, CPPT, nama obat, atau catatan klinis (teruji di `cmd/server/tagihan_ranap_test.go`). Uraian tarif
sensitif diganti uraian generik lewat `loket.Store.UraianTampil`.

## Konkurensi
Semua perubahan lewat `Repositori.Ubah`: baca dengan `SELECT ... FOR UPDATE`, ubah, tulis dengan `versi` bertambah satu.
Formulir Kasir membawa `versi`; yang usang ditolak `409`. Pembayaran menyinkronkan baris obat lebih dulu; bila berubah,
pembayaran ditolak dan Kasir memeriksa rincian baru.

## Penyimpan memori (pengecualian tercatat di AGENTS.md)
`tagihan.Memori` hanya dipakai saat `pool == nil` (staging/uji lokal tanpa database, uji unit). Produksi wajib `DATABASE_URL`
(`config.Validasi`) sehingga selalu memakai `tagihan.Postgres`.

## Daftar periksa rilis
1. Sesuaikan `mulai_berlaku` di `data/tarif/tagihan-ranap.csv` dengan tanggal go-live. Terlalu awal: riwayat pulang lama
   tampil sebagai tunggakan. Terlalu akhir: pasien yang dipulangkan sebelum tanggal itu tidak ditagih di modul ini (hook
   mencatat "dilewati" di log, dan halaman daftar menyebut batasnya). Tanggal berlaku dicatat di log saat server mulai.
2. Lengkapi `data/tarif/hari-libur.csv` dengan libur keagamaan dan cuti bersama tahun berjalan (SKB 3 Menteri), lewat tinjauan kode.
3. Putuskan verifikasi profesi CPPT (lihat "Sumber visite") sebelum dipakai memungut uang tunai.

## Catatan untuk PR berikutnya (2a-2, 2b)
- Trigger belum memeriksa isi entri `batal` selain `nomor_kuitansi` dan `total` (mis. `items`, `alasan`); aplikasi yang
  menulisnya. Pertimbangkan saat pembatalan lewat aplikasi dibuat di 2a-2.
- Cast `(e->>'qty')::integer` pada rincian berisi nilai non-angka melempar galat cast, bukan `check_violation`. Aplikasi selalu
  menulis angka; perketat bila ada jalur tulis lain.
- `ObatBersih` mencocokkan obat yang kurang menurut nama (`SerahObat.Kurang` hanya memuat nama). Retur obat (2b) sebaiknya
  membawa kode KFA atau indeks baris agar tidak ambigu antarsediaan bernama sama.
- Cabang nomor kuitansi >= 10000 per bulan (trigger memakai `n_hitung::text` tanpa lapis nol) belum diuji di database.
- Banner "perlu dikonfirmasi" tidak mengikat (tidak ada status terkonfirmasi); keterangan sumber visite memakai gaya chip
  peringatan yang sama dengan tanggal merah.
- Penanda `Masalah` di daftar baru mencakup kunjungan asal yang hilang; kegagalan pembukaan karena tarif atau data obat tetap
  tampil sebagai tombol "Buka tagihan" yang menampilkan galatnya.
