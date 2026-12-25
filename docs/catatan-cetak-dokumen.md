# Catatan Cetak Dokumen Tahap 2: Resume Medis, Surat Keterangan Sakit, Kuitansi

Cabang `feat/p1-cetak-dokumen`. Mengikuti pola Surat Rujukan dan Surat Keterangan Sehat (`docs/catatan-dokumen.md`, AGENTS 5 dan 8B.E).

## Ringkasan

| Dokumen | Jenis kode | Nomor | Rute | Template Typst |
|---|---|---|---|---|
| Resume Medis Rawat Jalan | `RMR` | `RMR/<kode Puskesmas>/<ID kunjungan>/<tahun>` | `GET /rme/poli/periksa/{vid}/resume` | `resume_medis.typ` |
| Surat Keterangan Sakit | `SKI` | `SKI/<kode Puskesmas>/<urut 4 digit>/<tahun>` | `POST /rme/poli/{vid}/surat-sakit` | `surat_sakit.typ` |
| Kuitansi Retribusi | `KWT` | nomor kuitansi Kasir (`KW/...`) | `GET /rme/loket/kuitansi/{vid}/pdf` | `kuitansi.typ` |

Kode `SKS` tetap milik Surat Keterangan Sehat; surat sakit memakai `SKI`.

Semua dokumen: QR verifikasi publik dua lapis (lapis 1 tanpa nama asli dan tanpa isi; lapis 2 dengan PIN 4 digit), audit `PRINT_CERT PDF <jenis> <nomor>` dengan target ID kunjungan (tanpa isi klinis), isolasi unit (kunjungan Puskesmas lain menjawab 404), semafor Typst yang ada, dan `?pdf=tidak` bila Typst tidak terpasang.

## Resume Medis Rawat Jalan

- Syarat (`AlasanTanpaSurat`): kunjungan berobat (bukan Sehat atau CKG), pemeriksaan selesai, ditandatangani, dan tanda tangan sah (sidik isi cocok). Jika tidak, kembali ke layar periksa dengan `?pdf=syarat`.
- Isi: identitas (NIK tersamar), tanggal dan poli, keluhan dan riwayat, pemeriksaan ringkas, diagnosis ICD-10, tindakan, resep, rencana, addendum (`rajal.Store.Addenda`), pemeriksa dan sidik.
- Penyamaran HIV: pengunduh yang tidak lolos `rajal.BolehHIV` mendapat diagnosis HIV "Diagnosis sensitif" tanpa kode (`SamarkanDxHIV`), nama obat diganti `TeksResepHIV`, teks bebas (keluhan, riwayat, pemeriksaan fisik, tindakan) diganti "Tidak ditampilkan (terbatas)", dan isi addendum hanya dihitung. Isian `hiv_*` tidak pernah dicetak.
- Verifikasi publik (PIN): nama, tanggal lahir, tanggal pemeriksaan, pemeriksa. Tanpa diagnosis, obat, atau teks klinis.
- Penandaan tebus luar belum ada di `main` (tidak ada field `TebusLuar`); resume tidak bergantung padanya. Setelah PR #327 digabung, tambahkan satu baris pada pembentuk daftar resep di `resume.go`.

## Surat Keterangan Sakit

- Hanya `active_role` `dokter` atau `dokter_gigi` (peran lain 403). Syarat pemeriksaan sama dengan resume.
- Isian saat terbit: lama istirahat bilangan bulat 1 sampai 14 hari, tanggal mulai (dari tanggal kunjungan sampai 7 hari sesudahnya), dan centang diagnosis. Isian yang ditolak dijawab 422 berupa halaman teks (formulir terbuka di tab baru); tidak ada nomor yang terpakai.
- Tanpa diagnosis bawaan. Diagnosis tercetak hanya bila dicentang dan kunjungan tidak sensitif (`DxSensitifSurat`: poli sensitif, `rajal.KunjunganHIV`, `laporan.DxSensitif` yang mencakup HIV, TB, dan jiwa berat). Centang pada kunjungan sensitif ditolak 422. Pemeriksaan sensitif diulang saat menyusun data cetak sebagai lapis kedua.
- Satu surat per kunjungan, append-only. Unduhan berikutnya untuk kunjungan yang sama menampilkan surat yang sama (nomor, lama, mulai, centang) dan mengabaikan isian formulir. Pencabutan surat tidak ada di PR ini.
- Penomoran: urut per Puskesmas per tahun terbit (WIB). Di memori, nomor dibagikan di bawah satu kunci bersama penulisan database, sehingga dua dokter tidak pernah mendapat nomor yang sama. Di database: `UNIQUE (facility_id, tahun, urut)`, `UNIQUE (nomor)`, `UNIQUE (encounter_id)`. Penulisan yang gagal tidak memakai nomor. Tanpa database (staging) penomoran hanya di memori.
- Typst diperiksa sebelum nomor dibagikan: bila tidak tersedia, jawabannya `?pdf=tidak` dan nomor tidak terpakai.
- Sidik SHA-256 atas nomor, unit, kunjungan, pasien, mulai, lama, centang, dokter, dan waktu terbit; verifikasi publik menandai "sah" bila sidik cocok.
- Verifikasi publik (PIN): nama, tanggal lahir, tanggal pemeriksaan, lama, mulai, sampai, dokter. Tidak pernah memuat diagnosis, juga bila surat mencantumkannya.

## Kuitansi

- Hanya pembayaran `LUNAS` dengan nomor kuitansi (kuitansi yang dibatalkan dikosongkan nomornya sehingga 404). Nomor sama dengan kuitansi HTML Kasir (`loket.Pembayaran.NoKuitansi`).
- Rincian dan total berupa bilangan bulat rupiah yang diformat di server ("Rp 15.000"); tanpa float. Uraian tarif dan nama poli memakai penyamaran Kasir (`Store.Tampilkan`, `Poli.NamaPublik`). Tanpa diagnosis.
- Tombol "Unduh PDF ber-QR" ada di halaman kuitansi HTML (`loket_kuitansi.html`), jauh dari bagian yang diubah PR #326.
- Pembayaran tidak mencatat petugas kasir, jadi penandatangan di verifikasi publik adalah "Kasir <Puskesmas>" dan "sah" berarti masih LUNAS.
- Verifikasi publik (PIN): nama, tanggal bayar, metode, total. Tanpa rincian tarif.

## Basis data

Migrasi `00062_surat_sakit.sql`, kueri `db/queries/surat_sakit.sql`, keluaran `sqlc` di `internal/db/`. Tabel append-only (pemicu menolak UPDATE, DELETE, TRUNCATE) dan tanpa isi klinis. Hak `rme_app` mengikuti default migrasi 00041.

## Pengujian

- `internal/modules/dokumen/cetak_test.go`: data konteks, penyamaran HIV, validasi isian, diagnosis sensitif, peran, nomor per unit dan tahun, konkurensi (`-race`), terbit ulang, kegagalan penyimpan, rincian publik tanpa diagnosis, kuitansi, PDF (dilewati tanpa Typst).
- `internal/modules/dokumen/postgres_test.go`: `TestPostgresSuratSakit` (dilewati tanpa `DATABASE_URL_UJI`).
- `cmd/server/cetak_dokumen_test.go`: alur lengkap lewat HTTP dengan Typst tiruan (skrip yang menyalin `data.json`): peran, isolasi unit, QR dua lapis, audit tanpa isi, tanpa Typst.

## Batasan yang diketahui

- Pesan `?pdf=tidak` pada kuitansi tidak tampil di halaman kuitansi HTML karena penampil halaman itu ada di `loket/handlers.go` (milik PR #326). Peramban hanya kembali ke halaman kuitansi.
- Pesan `?pdf=syarat` pada layar periksa memakai teks Surat Rujukan yang sudah ada; whitelist nilai `pdf` ada di `rajal/handlers.go` (PR #327), jadi nilai baru tidak ditambahkan. Kesalahan isian surat sakit dijawab sebagai halaman teks.
- Dua proses server yang menerbitkan bersamaan dilindungi oleh `UNIQUE` di database: yang kalah mendapat galat (`?pdf=gagal`) dan **tidak pulih sendiri sampai proses itu dimulai ulang** (penghitung di memorinya tertinggal). Ini aman karena produksi berjalan sebagai satu proses; bila kelak lebih dari satu proses, penomoran harus pindah ke database (`SELECT ... FOR UPDATE` atau sequence per unit-tahun).
- Penerbitan surat sakit dicatat di jejak (`CREATE surat sakit <nomor>`, target ID kunjungan) terpisah dari `PRINT_CERT`, sehingga nomor yang terpakai tetap tercatat walau render PDF gagal.
- Uji Postgres tidak dapat dijalankan di lingkungan ini; teruji otomatis di CI.

## Butir keputusan untuk Zali

1. Batas lama istirahat 14 hari per surat dan tanggal mulai paling lambat 7 hari setelah kunjungan. Angka ini usulan; ubah `MaksHariSakit` dan `MaksMulaiSetelahDaftar`.
2. Dokter gigi boleh menerbitkan surat sakit (mengikuti `rajal.PeranPerujuk`). Perawat dan bidan tidak.
3. Kode jenis dokumen: `SKI` (surat sakit), `RMR` (resume), `KWT` (kuitansi). Format nomor `SKI/<kode>/<urut 4 digit>/<tahun>` berurutan per Puskesmas per tahun.
4. Diagnosis pada surat sakit: tidak pernah bawaan, hanya atas permintaan pasien, dan dilarang untuk HIV, TB, jiwa berat, serta poli sensitif. Setujukah daftar ini, atau diagnosis sebaiknya tidak pernah boleh dicantumkan?
5. Pencabutan surat sakit (salah terbit) belum ada. Perlu di PR berikutnya: pencabutan oleh dokter penerbit atau Kapus dengan alasan, surat tercabut ditandai tidak sah di verifikasi publik.
6. Resume untuk pengunduh tak berhak pada kunjungan HIV: teks bebas diganti "Tidak ditampilkan (terbatas)". Cukupkah, atau resume HIV hanya boleh diunduh dokter pemeriksa?
7. Kuitansi tanpa nama petugas kasir karena belum dicatat pada pembayaran. Perlu field petugas bila kuitansi harus bertanda tangan.
8. Tebus luar pada resume menunggu PR #327.
