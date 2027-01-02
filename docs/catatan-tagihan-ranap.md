# Tagihan rawat inap di Kasir (migrasi 00069 dan 00070, Gelombang 2a)

Kasir menagih pasien yang sudah dipulangkan secara klinis di `/rme/loket/kasir/ranap`. Pemulangan di `ranap` tidak
diblokir tagihan; Kasir melihat daftar "Menunggu penagihan". Kuitansi PDF ber-QR (jenis `KWR`), pembatalan kuitansi, dan
rekap kas dikerjakan di 2a-2 (bagian "Tahap 2a-2" di bawah).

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
- Retur obat (2b): rancangan dan keputusan ada di `docs/catatan-retur-obat-ranap.md`; 2b-1 hanya menyediakan `Store.ReturLayakRawat`, sinkron ke tagihan di 2b-2.
- `ObatBersih` mencocokkan obat yang kurang menurut nama (`SerahObat.Kurang` hanya memuat nama). Retur obat (2b) sebaiknya
  membawa kode KFA atau indeks baris agar tidak ambigu antarsediaan bernama sama.
- Cabang nomor kuitansi >= 10000 per bulan (trigger memakai `n_hitung::text` tanpa lapis nol) belum diuji di database.
- Banner "perlu dikonfirmasi" tidak mengikat (tidak ada status terkonfirmasi); keterangan sumber visite memakai gaya chip
  peringatan yang sama dengan tanggal merah.
- Penanda `Masalah` di daftar baru mencakup kunjungan asal yang hilang; kegagalan pembukaan karena tarif atau data obat tetap
  tampil sebagai tombol "Buka tagihan" yang menampilkan galatnya.

## Tahap 2a-2: kuitansi KWR, pembatalan, dan rekap kas (migrasi 00070)

**Registri QR atomik.** Dokumen `KWR` (registri `dokumen_terbit`) didaftarkan saat tagihan menjadi `LUNAS` dan ditandai
`DIBATALKAN` saat kuitansi dibatalkan, dalam satu transaksi dengan `UPDATE tagihan_ranap` (`tagihan.Postgres.Ubah`, efek
registri dipicu perubahan status; satu-satunya jalur tulis registri lain adalah `PastikanTerdaftar` untuk cetak, juga di bawah kunci baris tagihan). Registri gagal = pembayaran atau pembatalan gagal
seluruhnya (503 "registri verifikasi QR tidak dapat diperbarui"), nomor kuitansi tidak hangus. Tanpa `EfekDokumen`, PostgreSQL
menolak perubahan itu (`ErrDokumenWajib`). Baris `dokumen_terbit` hanya memuat `nama_samar` (B*** S***), nomor, judul, Puskesmas,
"Kasir <Puskesmas>", dan waktu bayar (jam database); alasan batal hanya teks baku. Nama samar dibaca dari `loket.Store` SEBELUM
transaksi tulis dimulai (`Layanan.efek`), supaya transaksi singkat dan tidak ada urutan kunci lintas store.

**Penjaga dokumen yatim (migrasi 00070, constraint trigger deferred).** Saat COMMIT: tagihan `LUNAS` harus punya `dokumen_terbit`
KWR `SAH` untuk nomornya, dan tidak boleh ada baris KWR `SAH` (versi cetak/kunci HMAC mana pun) untuk nomor yang ada di riwayat
`batal`. Pembatalan memakai `UbahStatusDokumenTerbit` yang menandai SEMUA baris `(KWR, nomor, facility_id)`, jadi rotasi kunci HMAC
tidak meninggalkan baris `SAH`. Tagihan `LUNAS` dari 2a-1 (tanpa registri) boleh dibatalkan.

**Pembatalan** (`POST /rme/loket/kasir/ranap/{rid}/batal`): hanya Kasir, alasan 10-200 karakter dan konfirmasi, hanya pada hari
pembayaran (WIB; pra-cek aplikasi dan trigger 00069 dengan jam database), versi formulir harus cocok. Kuitansi lama pindah ke riwayat
`batal` (append-only), nomor aktif dikosongkan, rincian tetap; bayar ulang mendapat nomor baru. Jejak memakai aksi `CANCEL`.

**PDF** (`GET /rme/loket/kuitansi/ranap/{rid}/pdf`, template `kuitansi_ranap.typ`): nama lengkap, no. RM, lama rawat, dan rincian
tarif Perda; tanpa diagnosis, CPPT, atau nama obat (baris obat hanya "Obat Paket I/II/III"). Hanya untuk tagihan `LUNAS`.

**Verifikasi publik.** Status KWR selalu dari registri. Rincian setelah PIN hanya untuk KWR `SAH` yang nomornya masih ada pada tagihan
`LUNAS` (`TagihanRanapByNomor`). KWR yang dibatalkan, termasuk nomor lama yang sudah diganti nomor baru setelah bayar ulang, tetap
tampil "dibatalkan" dan tidak membuka rincian apa pun. Tanpa registri (mode lokal), KWR lunas ditemukan lewat pemindaian memori
(`Memori.LunasMemori`); PostgreSQL tidak pernah dipindai dari rute publik.

**Rekap kas** (`loket.Store.RekapLengkap`, antarmuka `loket.SumberPenerimaan` yang dipenuhi `tagihan.Layanan`): total kas gabungan,
tabel "Penerimaan per sumber" (Rawat jalan, Rawat inap), kolom Sumber di daftar kuitansi dan batal (juga di XLSX), dan baris informasi
"Rawat inap ditanggung JKN" yang bukan kas dan tidak masuk total mana pun. Hanya tagihan `LUNAS` menurut waktu bayar (hari WIB) yang
dihitung; setiap catatan batal berwaktu pada hari itu dihitung (satu tagihan dapat dibatalkan lebih dari sekali sehari); JKN dihitung
menurut tanggal tagihan dibuka (WIB; dibuka otomatis saat pasien dipulangkan, atau oleh Kasir bila hook gagal, jadi dapat jatuh di hari sesudahnya). Bayar ulang aman: yang dihitung keadaan sekarang, jadi nomor lama hanya di daftar batal.
Sumber rawat inap dipanggil setelah kunci `loket.Store` dilepas; bila gagal dibaca, rekap ditolak (503), tidak disajikan sebagian.

**Mode lokal (`pool == nil`).** `tagihan.Memori` memakai registri tiruan/uji bila ada (`dokumen.RegistriKuitansiRanap`), atau tanpa
registri; pembayaran, pembatalan, rekap, dan PDF tidak panik di kedua keadaan (teruji).

**Migrasi 00070** hanya menambah tiga indeks parsial untuk rekap, fungsi `tagihan_ranap_ada_batal_antara` (pencarian catatan batal
menurut waktu), dan constraint trigger penjaga; tanpa perubahan struktur tabel.

**Cetak PDF dan pembatalan serentak.** Pendaftaran KWR saat cetak (`Layanan.TerbitkanKWR` -> `Repositori.PastikanTerdaftar`) berjalan di
bawah kunci baris tagihan (`FOR UPDATE`), bukan lewat `Registri.Daftarkan` biasa: pembatalan serentak menunggu, lalu cetak melihat status
BELUM dan ditolak (404), sehingga tidak ada baris SAH yang menyelip untuk nomor yang baru dibatalkan (teruji, 6 putaran serentak). Jalur ini
juga mendaftarkan kuitansi LUNAS dari 2a-1 yang belum punya baris registri.

**Perilaku tanpa registri (mode lokal).** Status DIBATALKAN yang bertahan hanya ada bersama registri. Tanpa registri, KWR yang dibatalkan
"tidak ditemukan" (sama seperti kuitansi rawat jalan); produksi selalu beregistri. `tagihan.Memori` dengan registri menolak perubahan yang
memerlukan registri tanpa `EfekDokumen` (`ErrDokumenWajib`), seperti PostgreSQL. Pasien rawatan yang tidak ditemukan menolak pembayaran
dan pembatalan (`ErrPasienTakAda`) agar `nama_samar` tidak kosong permanen.

**Dasbor laporan** ("Retribusi hari ini") memakai rekap kas gabungan yang sama; bila sumber rawat inap gagal dibaca, kartu menampilkan
"Belum tersedia", bukan total rawat jalan yang tampak lengkap. Rincian setelah PIN di verifikasi publik dibaca saat PIN benar, bukan pada
setiap pemeriksaan kode.

**Batas yang diketahui (tidak memblokir).** Penjaga 00070 hanya aktif saat `tagihan_ranap` ditulis; penulis KWR `SAH` baru di luar `Ubah` dan
`PastikanTerdaftar` tidak ditahan database (pertimbangkan trigger `BEFORE INSERT` di `dokumen_terbit` bila ada penulis baru). Tes cetak vs batal
berlomba tanpa memaksa urutan. Galat baca tagihan saat verifikasi publik dijawab seperti "rincian tidak tersedia daring" (dicatat di log), belum 503.
