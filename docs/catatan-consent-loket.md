# Catatan persetujuan administrasi/asuransi di Loket

Keputusan Zali (pemilik): Loket mencatat persetujuan pasien untuk administrasi/asuransi saat registrasi pasien JKN/BPJS.
Dasar: Permenkes 24/2022 Pasal 34 ayat 7 (persetujuan administrasi/asuransi diambil tertulis atau elektronik; bila pasien
tidak cakap, oleh keluarga terdekat atau ahli waris). Konteks lama: `docs/catatan-consent-satusehat.md`, butir terakhir
"Dampak dan keputusan yang menunggu".

## Yang berubah

- Formulir `Daftarkan kunjungan` (`/rme/loket/daftar/{pid}`) punya bagian **Persetujuan administrasi/asuransi**:
  - Pasien sendiri, tertulis (`PASIEN_TERTULIS`)
  - Pasien sendiri, elektronik (`PASIEN_ELEKTRONIK`)
  - Keluarga terdekat (pasien tidak cakap): bentuk tertulis atau elektronik (`KELUARGA_TERTULIS`, `KELUARGA_ELEKTRONIK`) dan
    hubungan baku `SUAMI_ISTRI`, `ANAK_DEWASA`, `ORANG_TUA`, `SAUDARA_KANDUNG`, `AHLI_WARIS`.
- **Wajib hanya untuk penjamin BPJS/JKN.** Penjamin Umum tidak wajib; isian yang terkirim untuk Umum diabaikan dan tidak disimpan.
- Tanpa pilihan, pendaftaran JKN ditolak dengan HTTP 422. Galat tampil di bawah kolomnya (`setuju`, `setuju_media`,
  `setuju_hubungan`), dan isian lain (poli, jenis, penjamin, pilihan) tidak dihapus.
- Detail kunjungan di Loket (kasir) menampilkan persetujuan untuk kunjungan BPJS; "Belum dicatat" bila kosong.
  Tiket antrean (yang dicetak untuk pasien) tidak berubah.
- Hak akses, prefiks antrean, layar TV, dan tiket tidak berubah.

## Penyimpanan

- Migrasi `db/migrations/00040_persetujuan_administrasi.sql` menambah dua kolom pada `encounters`: `persetujuan_admin` dan
  `persetujuan_hubungan` (`text NOT NULL DEFAULT ''`, dengan CHECK daftar baku dan CHECK keduanya konsisten: hubungan terisi
  jika dan hanya jika dasar `KELUARGA_*`). Aditif; baris lama otomatis `''` (tanpa penulisan ulang data).
- Down menghapus kedua kolom, sehingga persetujuan yang sudah tercatat ikut hilang. Pakai hanya di lingkungan uji.
- `db/queries/loket.sql` dan kode sqlc (`internal/db/loket.sql.go`, `models.go`) disesuaikan dengan tangan mengikuti keluaran
  sqlc (sqlc tidak ada di sandbox); CI (`sqlc generate`) perlu mengonfirmasi tidak ada selisih.
- Persetujuan hanya ditulis saat `INSERT`; `ON CONFLICT DO UPDATE` tidak mengubahnya (catatan persetujuan tidak ditimpa).

## Jejak audit

Aksi `CREATE kunjungan` yang sudah ada kini menambahkan kode baku pada target, mis.
`V-0012 UMUM-004 (RM-...) persetujuan_admin=KELUARGA_TERTULIS hubungan=ORANG_TUA`. Tidak ada teks bebas: server hanya menerima
kode dari daftar baku dan menolak nilai lain.

## Data lama dan jalur lain

- Kunjungan lama (tanpa kolom ini) tetap valid dan tampil "Belum dicatat". Tidak ada pengisian ulang otomatis.
- Hanya formulir Loket yang mewajibkan persetujuan. `Store.DaftarKunjungan` (dipakai data contoh, Rawat Jalan, dan Pustu)
  tidak berubah dan tidak mengambil persetujuan; kunjungan BPJS lewat jalur itu tampil "Belum dicatat".

## Dampak bagi petugas Loket

- Setiap pendaftaran JKN butuh satu langkah tambahan: petugas memastikan pasien (atau keluarga) menyetujui secara tertulis
  atau elektronik, lalu memilih dasarnya. Aplikasi belum menyimpan berkas atau tanda tangan persetujuan, hanya **dasar** yang
  dipilih petugas. Bukti tertulis/elektroniknya tetap dikelola di luar aplikasi.
- Pendaftaran JKN yang lupa memilih tidak hilang isiannya, hanya perlu melengkapi kolom yang bertanda galat.

## Perlu keputusan pemilik

1. Pendaftaran BPJS lewat Rawat Jalan (kunjungan lanjutan/rujuk internal) dan Pustu belum meminta persetujuan. Perlu diputuskan
   apakah persetujuan diwarisi dari kunjungan awal, atau diminta ulang di sana (di luar lingkup perubahan ini).
2. Kunjungan JKN lama tidak diisi ulang. Perlu diputuskan apakah dibutuhkan pencatatan susulan.
3. Apakah bukti (pindai formulir atau tanda tangan elektronik) perlu disimpan di Brankas Arsip.
