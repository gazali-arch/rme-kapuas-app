# Catatan: Loket lintas Puskesmas (tiket dan detail pasien)

## Temuan
- Penguji (terverifikasi HTTP): `loket1` yang masuk ke Puskesmas Barimba mendapat 200 di `/rme/loket/tiket/V-0005` milik Puskesmas Mantangai (nomor antrean dan poli tampil). Kasir, apotek, dan lab sudah 404 untuk unit lain.
- Audit T4: `GET /rme/loket/pasien/{pid}` dan `/rme/loket/daftar/{pid}` tidak membatasi Puskesmas. `PasienByID` mencari seluruh data dan ID pasien berurutan.

## Perubahan
1. **Tiket dibatasi unit sesi** (`internal/modules/loket/handlers.go`, `tiket`). Memakai `Store.UnitKunjungan(vid) != unit sesi`, pola yang sama dengan `ubahStatus`. Kunjungan unit lain dan kunjungan yang tidak ada dijawab 404 yang sama ("Kunjungan tidak ditemukan pada unit ini."), jadi ID tidak dapat ditebak. Cetak ulang di unit sendiri tetap 200.
2. **Pembukaan detail pasien dicatat bila di luar jangkauan** (`master.go`: `PasienDiLuarJangkauan`, `CatatBukaPasienLuar`). Perilaku pembukaan TIDAK berubah (tetap 200). Pasien dianggap di luar jangkauan bila desanya bukan desa wilayah kerja unit (pencocokan nama desa, sama dengan master pasien) DAN tidak punya kunjungan apa pun ke unit ini. Entri jejak: aksi `VIEW detail pasien luar wilayah`, target hanya ID pasien, tanpa isi.
   - Keterbatasan: `Pasien.Desa` berupa nama, bukan kode desa. Nama desa yang sama di dua Puskesmas dapat menyamarkan pembukaan lintas (tidak dicatat). Pasien tanpa desa (darurat) tanpa kunjungan ke unit ini dicatat.
   - `daftarSubmit` tidak diubah; pendaftaran sendiri sudah menghasilkan kunjungan beratribusi unit dan jejak CREATE.

## Tinjauan susulan (perbaikan teknis)
1. **`daftarForm` (GET `/rme/loket/daftar/{pid}`) kini diaudit** dengan aturan yang sama, karena menampilkan identitas yang sama. Aksi terpisah: `VIEW formulir daftar pasien luar wilayah` (detail tetap `VIEW detail pasien luar wilayah`). Perilaku halaman tidak berubah.
2. **Positif palsu "pernah berkunjung".** Penilaian hanya melihat kunjungan yang termuat di memori (`JendelaMuat`, 90 hari). Penyimpan loket (`Penyimpan`) tidak punya query riwayat kunjungan per pasien per unit (`RiwayatKunjunganPasien` milik rajal lintas Puskesmas dan menggabung pemeriksaan, tidak dipakai di sini), dan query sqlc baru tidak ditambah. Pasien yang terakhir berkunjung ke unit lebih dari 90 hari lalu dapat tercatat sebagai luar wilayah. Target audit tetap hanya ID pasien (format sama dengan PR #271); dasar penilaian 90 hari dicatat di sini.
3. **Nama desa kembar.** `Pasien` hanya menyimpan nama desa, tanpa kode, jadi kode desa belum dapat dicocokkan. Logika wilayah diekstrak ke satu fungsi (`desaWilayahLocked`, `pasienBerkunjungLocked` di `master.go`) yang dipakai master pasien dan penilaian luar jangkauan, sehingga keduanya tidak dapat menyimpang. Keterbatasan tetap: nama desa yang sama di dua Puskesmas menyamarkan pembukaan lintas. Perbaikan tuntas membutuhkan kolom kode desa pada pasien (perubahan skema, butuh keputusan terpisah).
4. **Peredam.** Entri yang sama (pelaku, pasien, jenis aksi) dicatat sekali per `JendelaAuditBuka` = 30 menit (`peredam_buka.go`). Pola disalin kecil dari `rajal.JendelaAuditView` agar tidak mengimpor rajal; kuncinya terbatas 10.000 dan memakai kunci sendiri, bukan `Store.mu`. Hanya duplikasi yang dikurangi, tidak ada entri dihapus. Pembukaan oleh pelaku lain atau atas pasien lain tetap tercatat.
5. **Penulisan audit di luar kunci store.** `Store.Catat` memegang `s.mu` selama menulis ke penyimpan jejak (bisa DB, batas waktu 3 dtk), sehingga semua layar loket menunggu. `CatatBukaPasienLuar` kini mengambil pencatat di bawah kunci lalu menulis setelah kunci dilepas. `Store.Catat`/`catat` umum belum diubah.
6. **Pesan 404 tiket** pada cabang `!ok` kini sama dengan cabang unit lain ("Kunjungan tidak ditemukan pada unit ini.").

## Peran
`/rme/loket/pasien/{pid}` memakai izin identitas (`main.go`), sehingga peran klinis (mis. dokter, apoteker) mendapat 200 dan pembukaan mereka di luar wilayah juga tercatat. `/rme/loket/daftar/{pid}` hanya Loket (403 bagi peran lain, 303 ke login bagi tamu).

## Dampak (perubahan hak akses, berisiko)
- Petugas loket yang mencetak ulang tiket kunjungan unit lain (mis. pasien yang berpindah unit di tengah hari) sekarang mendapat 404. Tiket tetap tersedia dari unit asalnya.
- Tautan tersimpan ke tiket lintas unit akan 404. Redirect setelah pendaftaran mengarah ke unit sendiri, jadi alur normal tidak terdampak.
- Jejak aktivitas bertambah satu baris per pembukaan detail pasien luar jangkauan. Tidak ada data klinis di entri.

## Butir keputusan Zali
- **Master pasien bersama vs dibatasi wilayah/riwayat kunjungan.** Saat ini detail pasien dan formulir pendaftaran terbuka untuk pasien mana pun oleh loket unit mana pun (pasien dapat berobat di mana saja), sedangkan daftar master sudah dibatasi wilayah atau riwayat kunjungan. Pilihan: (a) tetap bersama dengan jejak audit (kondisi sekarang); (b) bersama hanya untuk pencarian eksak (NIK/No. RM), bukan lewat ID; (c) dibatasi wilayah/riwayat seperti master (404 di luar itu, pendaftaran pasien baru lintas wilayah lewat pencarian NIK). Risiko (a): ID berurutan memungkinkan penelusuran identitas (nama, NIK tersamar, alamat, telepon) seluruh pasien.
- **Fail-open audit global (keputusan terpisah).** `Store.catat` hanya mencatat log bila penulisan jejak gagal, lalu layar tetap terbuka. Untuk akses data identitas pasien lintas wilayah, pilihannya: (a) tetap fail-open (sekarang, layanan tetap jalan saat DB jejak bermasalah, tetapi akses tidak tercatat); (b) fail-closed pada pembukaan luar wilayah (503 bila jejak gagal, jejak lengkap tetapi layar bergantung pada penyimpan jejak). Perilaku global tidak diubah di perubahan ini.
- **Kode desa pada pasien.** Menambah kolom kode desa pada pasien akan menutup keterbatasan nama desa kembar; perlu migrasi dan pengisian data lama.
- **Riwayat kunjungan penuh.** Bila 90 hari dianggap terlalu pendek, perlu query ringan "ada kunjungan pasien P ke unit U" pada penyimpan (indeks `patient_id, facility_id`).

- Bila penulisan jejak gagal, tanda peredam dilepas sehingga pembukaan berikutnya tetap dicoba dicatat.
- Penilaian luar jangkauan membangun peta desa dan kunjungan unit pada setiap pembukaan (di bawah kunci store). Bila kunjungan 90 hari mencapai puluhan ribu, perlu pemeriksa tunggal yang keluar lebih awal; belum diukur.
