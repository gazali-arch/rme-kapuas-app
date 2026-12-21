# Catatan label sensitif pada layar Kasir dan TV

Dasar: AGENTS.md Bagian 3 (peran `loket_kasir` dilarang mengakses data lab; pita/penanda P2M dilarang tampil di TV) dan 13.4 (hasil sensitif).

## Kasir, kuitansi, rekap

- Sumber data: `data/tarif/tarif-sensitif.csv` (kolom `kode`, `golongan`, `catatan`). Isi: `I.3.d` (HIV), `I.3.g` (HBsAg), `I.3.j` (sifilis), `I.5.d` (BTA/TB), `I.6.a` (NAPZA).
- Berkas terpisah dipilih, bukan kolom baru di `tarif-puskesmas.csv`, karena master tarif juga dimuat dari Postgres (`TarifBerlaku`) dan diuji sama dengan migrasi 00005. Kolom baru akan memecah kesamaan itu. Daftar sensitif dimuat dari berkas pada `NewStore` dan tetap berlaku bila tarif diganti dari database. Setelah tarif dimuat (CSV di `NewStore`, Postgres di `PakaiPenyimpan`), setiap kode sensitif harus ada di tarif aktif. Bila ada yang hilang, pemuatan mengembalikan galat (server tidak start) dan tarif aktif tidak diganti.
- Uraian untuk kode tersebut tampil sebagai "Pemeriksaan laboratorium" pada: rincian dan usulan kasir, daftar "Tambah tarif", kuitansi Puskesmas, kuitansi Pustu, serta rekap harian (halaman dan xlsx).
- Hanya tampilan. Kode tarif, tarif, jumlah, total, dan `Item.Uraian` tersimpan tidak diubah (`Store.Tampilkan`, `Store.UraianTampil`).
- Menambah tes sensitif baru: tambahkan kodenya ke `tarif-sensitif.csv`. Tes lab yang bertanda `sensitif` di `data/klinis/lab-pemeriksaan.csv` tetapi tanpa kode tarif (anti-HCV, HIV-sifilis) tidak masuk tagihan, jadi tidak perlu baris di sini.

## TV ruang tunggu

- `Poli.Sensitif` pada master poli (`internal/modules/loket/data.go`). Poli TB bertanda sensitif dan tampil sebagai "Ruang Periksa" (`Poli.NamaPublik`).

## Belum tertangani (usulan)

- **Menunggu keputusan pemilik:** prefiks nomor antrean TB "T" belum diubah (lihat butir berikut).
- Prefiks nomor antrean TB adalah `T`; nomor seperti `T001` tetap tampil di TV dan dapat membuka poli. Format nomor tidak diubah karena memengaruhi tiket cetak. Usulan: pakai prefiks netral untuk poli sensitif atau tampilkan hanya nomor urut di TV.
- Kode tarif (mis. `I.3.d`) tetap tampil di layar Kasir karena diperlukan untuk rekonsiliasi dan sama dengan lampiran Perda yang publik. Kode dapat dipetakan ke nama tes oleh yang hafal Perda.
- Layar kasir (daftar, rincian) dan kuitansi Puskesmas/Pustu memakai `Poli.NamaPublik` sehingga poli TB tampil "Ruang Periksa". Tiket (`loket_tiket.html`) dan layar pendaftaran loket tetap memuat nama poli asli: petugas loket perlu tahu tujuan, dan tiket dibawa pasien sendiri.
- Daftar tarif pada halaman admin (`admin.html`) dan klaim Ranap masih memuat nama tes; role-nya bukan kasir.
