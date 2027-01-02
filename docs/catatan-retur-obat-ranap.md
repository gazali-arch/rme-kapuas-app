# Retur obat rawat inap ke Apotek (Gelombang 2b)

Pengembalian obat rawat inap yang sudah diserahkan Apotek, misalnya dosis diubah, pasien pulang dengan sisa obat, atau salah
obat. Dikerjakan dalam tiga PR: **2b-1** (migrasi 00071 dan domain Apotek, dokumen ini), **2b-2** (sinkron ke tagihan Kasir),
**2b-3** (layar perawat dan Apotek). Selama 2b-1 belum ada rute HTTP maupun tombol; fiturnya baru dapat dipakai setelah 2b-3,
yang sengaja sesudah tagihan konsisten (2b-2).

## Alur dan peran
1. **Ajukan** oleh `perawat` atau `bidan` (peran aktif sesi) atas permintaan obat yang sudah `DISERAHKAN`: obat (kode KFA) dan
   jumlah, alasan baku (`AlasanRetur`) dan keterangan 5 sampai 200 karakter. Belum ada perubahan stok.
2. **Terima** oleh `apoteker_unit` setelah memeriksa fisik: per baris batch asal, jumlah, dan kondisi `LAYAK`, `RUSAK`, atau
   `TERBUKA`. Jumlah fisik boleh kurang dari yang diajukan; selisihnya dilepas (tidak terhitung retur). Atau **tolak** dengan
   catatan wajib. Pengaju dapat **membatalkan** selama belum diputuskan.
3. Status: `DIAJUKAN` lalu `DITERIMA`, `DITOLAK`, atau `BATAL`; status akhir terkunci (trigger). Waktu pengajuan dan putusan adalah
   jam database. Jejak memuat akun, nama, peran aktif, alasan, dan catatan; audit `CREATE`, `UPDATE`, dan `CANCEL` masuk
   `audit_logs`.
4. **Pemisahan tugas**: yang menerima atau menolak tidak boleh akun yang sama dengan pengaju (walau memegang dua peran); yang
   membatalkan harus akun pengaju, pada Puskesmas yang sama. Diperiksa aplikasi dan dijaga CHECK database.
5. **Jendela**: pengajuan dibuka selama pasien dirawat sampai 7 hari kalender WIB setelah tanggal pulang (pulang tanggal D: terakhir
   D+7 pukul 23.59.59 WIB; `BatasRetur`). Penerimaan atas pengajuan yang sudah masuk tetap boleh sesudahnya.
6. **Tidak dapat diretur**: racikan, bahan racikan, dan obat tebus luar. Narkotika dan psikotropika menyusul saat master obat
   punya penandanya.

## Penyimpanan (migrasi 00071)
Tabel sendiri karena `rawat_inap` terkunci setelah pasien pulang dan `penyerahan_obat` tidak pernah diubah. Semua append-only
dan tanpa DELETE/TRUNCATE (`tolak_hapus`). Baris pengajuan dan penerimaan tidak pernah di-UPDATE: trigger menolaknya, dan 00071
mencabut hak `UPDATE` rme_app (hak itu dapat kembali bila 00041 dipasang ulang, jadi uji peran memeriksa perilaku penolakan, bukan hak).
- `retur_obat_ranap`: kepala (siapa, kapan, alasan, status). `kunci_serah` = `rawat_id/permintaan_id` (`apotek.KunciSerah`).
- `retur_obat_ranap_baris`: obat yang diajukan. `retur_obat_ranap_terima`: hasil fisik per batch asal dan kondisi; kode KFA, batch,
  dan ED diisi trigger dari `stok_obat`, bukan dari aplikasi.
- `retur_obat_ranap_kunci`: satu baris per penyerahan yang dikunci (upsert) oleh pengajuan, penerimaan, penolakan, dan
  pembatalan. Urutan kunci di jalur retur: kunci penyerahan, baris retur, lalu baris stok menurut ED lalu ID. Jalur lain yang
  mengunci lebih dari satu batch stok Puskesmas memakai urutan baku yang sama supaya tidak saling menunggu dengan penerimaan
  retur: `Postgres.Serahkan` (semua batch alokasi, `KunciBatchStok`), `KirimSBBK` dan `KoreksiSBBK` (batch Puskesmas tujuan yang
  sudah ada, `KunciBatchPasangan`), serta `Kirim` distribusi ke Pustu (batch asal Apotek). Tanpa itu penerimaan retur dan
  penyerahan resep dua obat, atau SBBK masuk, dapat terkunci melingkar (teruji; dua uji kebuntuan gagal bila kunci dimatikan).
  Jalur stok GFK, sub-stok desa (`TerimaKiriman`), dan `Koreksi`/`EditCepat`/`Terima` satu batch tidak berubah. Kebuntuan yang
  tetap terjadi dipetakan ke `ErrStokBerubah` (aman diulang) di `Serahkan`, SBBK, koreksi SBBK, dan distribusi.
- `mutasi_stok.jenis` bertambah `MASUK_RETUR` (selalu positif dan selalu menunjuk penyerahan asal).

## Batas jumlah
Dihitung database dari `penyerahan_obat.isi` (`retur_obat_ranap_serah`, `retur_obat_ranap_cek`), bukan dari angka kiriman aplikasi:
- per obat: diajukan (`DIAJUKAN`) + diterima fisik (`DITERIMA`) tidak melebihi jumlah yang diserahkan;
- per batch: diterima tidak melebihi alokasi batch itu pada penyerahan.

Pemeriksaan berjalan dua kali di bawah kunci penyerahan: langsung di transaksi aplikasi (pesan galat yang jelas) dan sebagai
constraint trigger deferred saat COMMIT, sehingga penulis lain pun tidak dapat melewati batas. Teruji: 12 klik serentak, dan
pelanggaran lewat SQL mentah. Penerimaan sebagian melepas sisa jatah.

## Kondisi dan stok
- `LAYAK` kembali ke batch asal (`TambahJumlahStok` dan mutasi `MASUK_RETUR`) dalam transaksi yang sama dengan putusan. Batch yang
  jumlahnya 0 otomatis masuk lagi ke urutan FEFO (FEFO hanya melewati batch berjumlah 0 atau kedaluwarsa); stok di memori ikut
  bertambah setelah commit.
- **Kedaluwarsa** dinilai database dengan tanggal WIB (`retur_obat_ranap_kedaluwarsa`): batch yang ED-nya sudah lewat membuat
  penilaian `LAYAK` menjadi `KEDALUWARSA` (penilaian apoteker tetap tersimpan di `kondisi_input`). ED hari ini belum kedaluwarsa.
- `RUSAK`, `TERBUKA`, dan `KEDALUWARSA` tidak menyentuh `stok_obat`; hanya tercatat (`ReturTidakLayak`) sebagai bahan daftar
  pemusnahan. Berita acara pemusnahan di luar 2b. Daftar berhalaman menurut retur (`ReturTidakLayak(unit, sebelumID, batas)`,
  terbaru dulu, satu retur tidak terpotong), jadi tidak ada entri yang hilang diam-diam; belum ada penanda "sudah dimusnahkan".

## LPLPO
Retur layak mengurangi **pemakaian bersih**, bukan penerimaan:
- `RekapMutasiObat` mendapat kolom `masuk_retur`; `stok awal = sisa - (masuk + keluar resep + keluar ED + koreksi + masuk retur)`
  dan `Pakai = -(keluar resep + masuk retur)`.
- `RekapPemakaianStok` (peringatan stok menipis) memakai pemakaian bersih yang sama.
- Nilai bertanda dan tidak dipotong di 0: penyerahan akhir Januari (-10) dan retur layak awal Februari (+4) memberi pakai 10 di
  Januari dan -4 di Februari, stok awal Februari sama dengan sisa Januari, dan jumlah dua bulan sama dengan rentang gabungan.
  Perhitungan stok optimum memakai pemakaian paling kecil 0.

## Mode lokal (`pool == nil`)
Retur nonaktif: semua langkah menjawab `ErrReturNonaktif`. Tidak ada penyimpan memori untuk retur (AGENTS.md melarang store
in-memory baru, dan tidak ada pengecualian baru). `ReturLayakRawat` mengembalikan kosong tanpa galat supaya perhitungan tagihan
di mode lokal tetap jalan.

## Rencana 2b-2 (sinkron ke tagihan, belum dikerjakan)
Hanya retur `LAYAK` yang mengurangi tagihan (`ReturLayakRawat`). Paket Perda dihitung per resep: retur sebagian tidak mengubah
harga, kecuali satu jenis obat habis diretur sehingga paketnya turun atau hilang. Tagihan `LUNAS` tidak diubah (stok tetap diterima;
Kasir hanya melihat banner selisih tanpa nama obat); pembatalan kuitansi hari yang sama lalu tagih ulang menyesuaikan nilainya,
pengembalian uang di luar aplikasi.

## Batas yang diketahui
- Retur yang commit tepat di antara perhitungan obat dan penulisan tagihan saat pembayaran hanya ketahuan lewat banner pasca-lunas
  (2b-2).
- Jendela 7 hari dievaluasi aplikasi dari catatan rawat inap (memori yang ditulis-tembus ke database); database tidak
  memeriksanya.
- Uji psql `db/tests` tidak memuat skenario retur; database diuji lewat uji Go terhadap PostgreSQL nyata
  (`retur_postgres_test.go`) dan hak peran di `db/tests-peran/peran_app.sql`.
- Turun migrasi: `00071 Down` menghapus tabel retur; mutasi `MASUK_RETUR` tetap ada di `mutasi_stok` yang append-only, sehingga
  turun lebih jauh sampai 00027 (yang memasang ulang CHECK jenis lama dengan validasi penuh) gagal pada database yang pernah
  dipakai retur. Tidak ada rollback ke versi lama yang direncanakan; bila perlu, buang baris itu lebih dulu dengan trigger
  `mutasi_stok_tetap` dimatikan oleh pemilik (uji melakukannya).
- Nama pelaku (nama tampilan) diberikan pemanggil terpisah dari `audit.Pelaku`; handler 2b-3 wajib mengisinya dari sesi server.
