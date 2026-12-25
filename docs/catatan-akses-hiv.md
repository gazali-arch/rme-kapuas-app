# Catatan: akses bagian HIV hanya untuk dokter pemeriksa atau petugas Poli TB

Keputusan Zali (pemilik): data HIV hanya untuk dokter atau petugas Poli TB. Dokter di poli lain boleh melihat dan mengisi bagian HIV hanya pada kunjungan yang ia periksa sendiri, dan aksesnya tercatat di audit. Rujukan: AGENTS.md bagian 3 dan 6, `docs/catatan-hiv.md`, `docs/catatan-audit-sensitif.md`.

## Masalah sebelumnya

Semua pemegang `IzinPeriksa` (dokter, dokter gigi, perawat, bidan, nakes Pustu) dapat membaca dan menyimpan bagian HIV di poli mana pun dalam satu Puskesmas. Kunjungan tidak menyimpan pengenal pemeriksa: `Kunjungan.Nakes` hanya nama, dan satu-satunya `UserID` ada di tanda tangan saat selesai.

## Aturan

`bolehHIV(sess, row, enc)` di `internal/modules/rajal/hiv_akses.go` mengizinkan bila:

1. kunjungan di poli kode `TB` dan peran aktif memegang `IzinPeriksa`; atau
2. peran aktif `dokter` dan `Encounter.PemeriksaID` sama dengan `UserID` sesi.

Selain itu ditolak: perawat, bidan, dokter gigi, nakes Pustu di poli selain TB, dokter lain pada kunjungan yang sama, kunjungan tanpa `PemeriksaID`, sesi tanpa `UserID`, dan tanpa sesi. Admin, Kapus, dan Dinkes tidak memegang `IzinPeriksa`, jadi tetap 403 sebelum aturan ini dinilai. Matriks izin peran tidak diubah.

## Pencatatan pemeriksa

- Field baru `Encounter.PemeriksaID` (UserID sesi). Disimpan di jsonb `pemeriksaan.isi` sebagai `pemeriksa_id` (`postgres.go`). Tidak perlu migrasi: payload lama tanpa field itu terbaca kosong. Penomoran 0045 tidak dipakai.
- Ditetapkan hanya oleh dokter pertama yang menekan Mulai (`Store.TetapkanPemeriksa`, dipanggil handler `mulai`). Menyimpan bagian apa pun, termasuk simpan otomatis tanda vital, tidak menetapkan pemeriksa. Pemeriksaan dan penulisan terjadi dalam satu kunci `Store.mu`, jadi dua dokter yang menekan Mulai bersamaan menghasilkan satu pemeriksa dan tidak berganti. Sekali terisi, tidak berganti.
- Di `mulai`, pemeriksa ditetapkan lebih dulu sebelum status menjadi DIPERIKSA: bila penetapan gagal, status tidak berubah dan Mulai dapat diulang. Menekan Mulai pada kunjungan yang sudah DIPERIKSA (belum selesai) juga menetapkan pemeriksa bila masih kosong.
- Hanya peran `dokter` yang menetapkan. Perawat yang menekan Mulai atau mengisi tanda vital tidak menjadi pemeriksa. Dokter gigi tidak menetapkan, jadi tidak pernah berhak atas HIV di poli selain TB.
- Penetapan menghasilkan entri audit `UPDATE pemeriksa` (sekali per kunjungan).
- Kunjungan lama (sebelum perubahan ini) tidak punya `PemeriksaID`: HIV tertutup bagi semua peran kecuali di Poli TB.

## Perilaku di layar

- Layar pemeriksaan: bagian HIV (`d.HIV`) hanya disusun bila `bolehHIV`; bagi yang lain bagian itu tidak ada di halaman dan isinya tidak dikirim.
- `POST /rme/poli/{vid}/simpan/hiv`, termasuk simpan otomatis: bila tidak berhak, 403 dengan pesan "Bagian HIV hanya untuk dokter pemeriksa kunjungan ini atau petugas Poli TB." (JSON untuk simpan otomatis), isian tidak disimpan, dan audit mencatat `DENIED simpan bagian HIV` dengan target ID kunjungan, tanpa isi. Penolakan berulang (simpan otomatis) diredam dengan `redamView` yang sama dengan VIEW: satu entri per pelaku, kunjungan, dan jendela `JendelaAuditView`.
- Peringatan saat Selesaikan (`PeringatanHIV`) hanya muncul bagi yang berhak.
- Audit akses: setiap pembukaan layar yang menampilkan bagian HIV kepada yang berhak dicatat `VIEW layar periksa`, target `<vid> bagian sensitif: HIV`, juga bila bagian masih kosong. Sebelumnya HIV dicatat hanya bila terisi. Peredaman `JendelaAuditView` (30 menit per pelaku, kunjungan, jenis) tetap berlaku.
- Layar Kunjungan Sehat dan CKG tidak memuat bagian HIV, jadi tidak lagi mencatat jenis HIV. Simpan hiv pada kunjungan Sehat atau CKG tetap ditolak: 403 bagi yang tidak berhak, 422 bagi dokter pemeriksa (aturan `bagianSakit`).
- Bagian TB (`tb_hiv`, `tb_hiv_edukasi_tgl`) mengikuti `bolehHIV`. Bagi yang tidak lolos: dua isian itu tidak ada di formulir TB (`halamanTB.BolehHIV`), `PeringatanTBAkses` tidak memuat peringatan "Status HIV pasien TB belum dicatat", dan saat simpan bagian `tb` kedua isian ditahan (`Store.SimpanTahan`): nilai tersimpan dipertahankan, tidak dikosongkan, walau klien memaksa mengirimnya. Penahanan terjadi di dalam kunci yang sama dengan penulisan. Bagian TB lainnya tidak berubah. Di Poli TB semua pemegang `IzinPeriksa` tetap berhak.
- Daftar pasien TB (`tb_daftar.go`): kolom HIV dinilai per baris dengan `bolehHIV`; bagi yang tidak berhak sel tampil "–", sama dengan sel kosong. Daftar tetap terbuka bagi pemegang `IzinPeriksa`.
- Keberadaan isian TB bagi yang tak berhak: `TBTerisiAkses(f, hiv)` tidak menghitung `tb_hiv` dan `tb_hiv_edukasi_tgl` bila `hiv` false. Dipakai konsisten di `halamanTBDari.Aktif` (bagian TB tidak terbuka otomatis), `PeringatanTBAkses`, `catatAksesSensitif` (tidak ada jenis "TB" di audit), dan `BarisPasienTB` (kunjungan yang hanya berisi status HIV tidak ikut daftar TB). Bagi yang berhak (`TBTerisi`) perilaku tidak berubah. Diagnosis TB (`DxTB`) tetap membuka bagian TB bagi semua, seperti sebelumnya.
- Jalur eksplisit menjadi pemeriksa: bila perawat menekan Periksa lebih dulu, kunjungan sudah DIPERIKSA dan layar daftar hanya menampilkan "Lanjutkan". Di layar periksa, dokter (peran aktif `dokter`, `IzinPeriksa`) pada kunjungan DIPERIKSA, belum selesai, dan `PemeriksaID` kosong melihat tombol "Saya dokter pemeriksa kunjungan ini" (`POST /rme/poli/{vid}/pemeriksa`, handler `jadiPemeriksa`, memanggil `TetapkanPemeriksa`, audit `UPDATE pemeriksa`). Peran lain 403; kunjungan belum dimulai atau sudah selesai 409; bila sudah ada pemeriksa lain 409 dan tombol tidak tampil; pemeriksa yang sama idempoten. Form POST biasa seperti `mulai`, tanpa mekanisme CSRF baru.
- Audit daftar TB: bila halaman menampilkan kolom status HIV bagi yang berhak (minimal satu baris lolos `bolehHIV`), dicatat satu entri tanpa isi `VIEW daftar pasien TB, kolom status HIV` (target ID unit), diredam `redamView` per pelaku, unit, dan `JendelaAuditView`. Yang tak berhak tidak menghasilkan entri itu.
- Keterangan netral: bila bagian HIV tidak ditampilkan, layar periksa memuat satu baris "Sebagian bagian khusus tidak tersedia untuk peran atau kunjungan ini." Keterangan ini hanya bergantung pada peran, poli, dan pemeriksa, tidak pada ada tidaknya data HIV, dan tidak menyebut HIV. Bagian HIV muncul bagi yang berhak pada setiap kunjungan, kosong atau terisi, jadi keterangan tidak membocorkan data pasien.
- Daftar bagian di lompat/status (`statusBagian`, `urutanBagian`) tidak memuat HIV, jadi tidak ada yang perlu disembunyikan di sana.

## Dampak ke pengguna

- Perawat, bidan, dan dokter gigi di Poli Umum, KIA, Gigi, dan poli lain tidak lagi melihat bagian HIV. Pada pasien yang tesnya dikerjakan perawat di poli selain TB, pencatatan HIV tidak bisa dilakukan perawat; harus lewat dokter pemeriksa atau dialihkan ke Poli TB.
- Dokter pengganti, atau dokter kedua yang membuka kunjungan yang dimulai dokter lain, tidak melihat bagian HIV dan mendapat 403 bila memaksa menyimpan. Jalan keluar yang aman dengan aturan saat ini hanya Poli TB (pendaftaran kunjungan di Poli TB; mekanisme pengalihan belum dirancang).
- Dokter pengganti yang menyimpan bagian lebih dulu tidak menjadi pemeriksa. Namun dokter pengganti yang menekan Mulai lebih dulu menjadi pemeriksa permanen, dan dokter asli kehilangan akses HIV pada kunjungan itu (butir keputusan 4).
- Hasil HIV yang sudah tersimpan oleh perawat atau bidan sebelum perubahan ini tetap ada di data, tetapi tidak terlihat oleh mereka lagi, dan terlihat hanya di Poli TB atau jika dokter menjadi pemeriksa (hanya bila kunjungan itu mendapat `PemeriksaID`; kunjungan lama tertutup kecuali Poli TB).
- Kunjungan yang sedang berjalan saat rilis: bila belum ada dokter yang menekan Mulai, tidak ada pemeriksa dan HIV tertutup (kecuali Poli TB) sampai dokter menekan Mulai. Menyimpan bagian saja tidak cukup.
- Dokter yang berstatus Kapus dengan peran aktif dokter diperlakukan seperti dokter lain (berdasarkan UserID); Kapus dengan peran aktif kapus tetap 403.

## Tes

- `internal/modules/rajal/akses_hiv_test.go`: semua kombinasi peran x poli x status pemeriksa, UserID kosong, matriks izin tidak berubah, jsonb.
- `internal/modules/rajal/akses_hiv_store_test.go`: penetapan pemeriksa, tidak direbut, simpan tidak menetapkan, balapan dua dokter (`-race`), tahan restart, `SimpanTahan`, `PeringatanTBAkses`.
- `cmd/server/akses_hiv_tb_test.go`: bagian TB (layar, simpan biasa dan otomatis, peringatan, daftar TB, Poli TB), pemeriksa tidak dari simpan, Mulai bersamaan dua dokter, peredaman DENIED.
- `cmd/server/akses_hiv_celah_test.go`: kunjungan hanya-`tb_hiv` (layar, daftar, peringatan, audit), jalur "Saya dokter pemeriksa" (perawat Periksa dulu, dokter kedua tidak merebut, tombol tidak tampil bagi perawat, belum dimulai 409), audit daftar TB kolom HIV. `TestTBTerisiAkses` di `akses_hiv_test.go` (rajal).
- `cmd/server/akses_hiv_test.go`: dokter pemeriksa, dokter lain, perawat, bidan, Poli TB, kunjungan tanpa pemeriksa, simpan dan simpan otomatis 403, audit tanpa isi.
- Diubah: `cmd/server/audit_sensitif_test.go` (akses HIV dicatat walau kosong; kontrol negatif dipulihkan: perawat dan dokter bukan pemeriksa membuka layar tanpa menambah entri VIEW HIV) dan `cmd/server/uji_celah_test.go` (Kunjungan Sehat: perawat 403, dokter pemeriksa tetap 422). Maksud tes lama tetap: tanpa isi di jejak, POST tidak mencatat VIEW, kunjungan Sehat menolak HIV. Tes lain (`hiv_test.go`) lulus tanpa perubahan karena dokter1 menekan Mulai.

## Rekam medis, hasil lab sensitif, dan audit (lanjutan)

Aturan `bolehHIV` kini juga berlaku pada tampilan berikut. Semuanya hanya tampilan: `Encounter`, diagnosis, resep, dan hasil lab tersimpan tidak diubah atau dihapus.

- **Rekam medis** (`rekam_medis.go`, `rm_pasien.html`). Tiap entri kunjungan dinilai dengan `bolehHIVReq` terhadap kunjungan itu. Bagi yang tak berhak: diagnosis HIV (kategori B20 sampai B24 dan Z21, `rajal.DxHIV`) tampil "Diagnosis sensitif" tanpa kode, nama, atau alias; hasil lab bertanda `Sensitif` tampil "Hasil sensitif (terbatas)" tanpa nama tes, nilai, satuan, rujukan, atau tanda; obat pada kunjungan yang memuat data HIV tidak ditampilkan ("Obat pada kunjungan ini tidak ditampilkan (terbatas)").
- **Kunjungan di Puskesmas lain (lintas)** selalu disamarkan, juga bagi dokter yang memeriksa kunjungan itu dan petugas Poli TB, karena aturan Poli TB dan pemeriksa dinilai pada unit aktif.
- **Layar periksa.** Hasil lab tervalidasi bertanda `Sensitif` tampil "Hasil sensitif (terbatas)" bagi yang tak berhak. Daftar diagnosis memakai salinan tersamar (`periksaPage.DxTampil`, jumlah dan urutan sama, jadi indeks tombol Hapus dan Jadikan utama tidak bergeser). Daftar obat pada kunjungan yang memuat data HIV diganti keterangan yang sama dengan rekam medis.
- **Penanda "kunjungan memuat data HIV"** (`KunjunganHIV`): ada diagnosis HIV, isian `hiv_*` terisi (`HIVTerisi`), atau `tb_hiv` atau `tb_hiv_edukasi_tgl` terisi.
- **Daftar kode HIV.** `laporan.DxHIV` tidak dapat dipanggil dari `rajal` (laporan mengimpor rajal; siklus impor), dan `laporan` tidak boleh disentuh di PR ini. `rajal.DxHIV` adalah salinan daftar yang sama (B20-B24, Z21, masih sementara menunggu konfirmasi pemilik). `TestDxHIVSamaDenganLaporan` (cmd/server) menggagalkan build bila keduanya berbeda. Rekomendasi PR lanjutan: `laporan.DxHIV` memanggil `rajal.DxHIV`.
- **Audit.** Pembukaan rekam medis yang menampilkan data HIV (diagnosis HIV atau obat pada kunjungan HIV) atau hasil lab sensitif apa adanya kepada yang berhak dicatat satu entri `VIEW rekam medis`, target `<ID pasien> bagian sensitif: HIV, lab sensitif`, tanpa isi. Diredam `redamView` per pelaku, pasien, dan jenis dalam `JendelaAuditView`. Yang tak berhak, dan entri lintas yang disamarkan, tidak menghasilkan entri. Di layar periksa, jenis "lab sensitif" kini dicatat hanya bila hasil sensitif benar-benar tampil (sebelumnya dihitung dari katalog order, juga bagi yang tak berhak).

### Perbaikan setelah tinjauan independen (layar periksa)

Berlaku bagi yang tidak lolos `bolehHIV`. Semuanya hanya membatasi tampilan dan penulisan oleh yang tak berhak; data tersimpan tidak dihapus.

- **Order lab sensitif.** Daftar order di bagian penunjang tidak memuat lab bertanda `Sensitif` (tercentang atau tidak). Bila ada order sensitif tersimpan, tampil satu baris netral "Ada pemeriksaan sensitif (terbatas)" tanpa nama tes. Form PoCT juga tidak memuat kolom lab sensitif. Pengecualian: nakes Pustu (`nakes_pustu`) pada kunjungan titik layanan desa tetap melihat dan memesan lab sensitif PoCT (`bolehLabSensitif`), karena ia sendiri mengerjakan PoCT-nya; hasil sensitifnya tetap "terbatas" baginya (butir 10). Perawat dan bidan Puskesmas yang membuka kunjungan Pustu tidak dikecualikan. Saat menyimpan bagian penunjang, `Store.SimpanTahanLab` mempertahankan order sensitif yang sudah tersimpan dan mengabaikan kode sensitif yang dikirim (tidak bisa menambah atau melepas), dalam kunci yang sama dengan penulisan. Order non-sensitif berubah seperti biasa. Status bagian penunjang tidak menghitung order sensitif.
- **Syarat Selesaikan dan status resep.** Syarat dosis dan jumlah obat tidak dilonggarkan: Selesaikan tetap 422. Bagi yang tak berhak atas obat yang disembunyikan, pesannya satu baris netral "Ada obat terbatas yang belum lengkap; minta dokter pemeriksa melengkapi." tanpa nama obat dan tanpa tautan "Lengkapi resep". Status bagian resep (`data-stat` dan JSON simpan otomatis) menjadi "Terbatas", tanpa jumlah dan tanpa "Dosis belum lengkap". Peringatan lunak resep (antibiotik pada ISPA) tidak ditampilkan pada kunjungan dengan obat tersembunyi.
- **Diagnosis HIV.** Bagi yang tak berhak, menambah diagnosis dengan kode kategori HIV (`DxHIV`) ditolak 403 dengan pesan "Diagnosis ini hanya dapat dicatat oleh dokter pemeriksa atau petugas Poli TB." Penolakan terjadi sebelum diagnosis yang ada diperiksa, jadi jawabannya identik untuk kode yang sudah ada maupun belum (tidak ada lagi "diagnosis sudah ada" sebagai petunjuk). Handler `dx/{idx}/hapus|utama|kasus` menolak 403 ("Diagnosis ini hanya dapat diubah oleh dokter pemeriksa atau petugas Poli TB.") bila diagnosis pada indeks itu adalah diagnosis HIV; data tidak berubah. Audit `DENIED tambah diagnosis HIV` dan `DENIED ubah diagnosis HIV` hanya memuat ID kunjungan (tanpa kode), diredam `redamView` per pelaku, kunjungan, dan aksi. Diagnosis non-HIV tetap dapat ditambah dan diubah oleh semua pemegang `IzinPeriksa`.
- **Audit layar Sehat dan CKG.** Kedua layar tidak menampilkan hasil lab, jadi jenis "lab sensitif" tidak lagi dicatat di sana (sama dengan layar periksa: dicatat hanya bila hasil sensitif tampil).

### Resep, indeks, dan Surat Rujukan (pass ketiga)

Berlaku bagi yang tidak lolos `bolehHIV` pada kunjungan yang memuat data HIV (`KunjunganHIV`).

- **Resep tambah, ubah, hapus** (`resepTambah`, `resepUbah`, `resepHapus`, termasuk jalur Pustu): ditolak 403 dengan pesan netral identik "Resep kunjungan ini hanya dapat diubah oleh dokter pemeriksa atau petugas Poli TB.", sebelum pemeriksaan duplikat ("obat sudah ada"), indeks ("baris resep tidak ditemukan"), angka jumlah, dan kode KFA. Jawaban sama untuk obat yang ada, belum ada, indeks sah, indeks di luar jumlah baris, dan KFA tak dikenal, jadi tidak ada oracle ARV dan jumlah baris tidak bocor. Audit `DENIED ubah resep HIV` hanya memuat ID kunjungan (tanpa KFA), diredam `redamView` per pelaku, kunjungan, dan aksi. Kunjungan non-HIV dan dokter pemeriksa: perilaku lama, termasuk galat biasa.
- **Penjagaan di bawah kunci**: `Store.TambahResepJaga`, `UbahResepJaga`, `HapusResepJaga`, `TambahResepPustuJaga`, `TambahDxJaga`, `HapusDxJaga`, `UtamakanDxJaga`, dan `UbahKasusDxJaga` menerima `IzinHIV` dan menilai `KunjunganHIV` atau diagnosis pada indeks di dalam closure `Store.edit`, mengembalikan `ErrHIVTertutup` sebelum penulisan. Metode lama memanggil varian ini dengan `nil` (perilaku tak berubah). Balapan antara pemeriksaan di handler dan penulisan (indeks diagnosis bergeser, diagnosis HIV ditambah, atau pemeriksa berubah) kini tertutup.
- **Surat Rujukan PDF** (`GET /rme/poli/periksa/{vid}/surat-rujukan`): `dokumen.DataRujukanUntuk(..., bolehHIV)` dengan `bolehHIV = rajal.BolehHIV(sesi peminta, ...)`. Bagi yang tak berhak: diagnosis HIV dicetak "Diagnosis sensitif" tanpa kode (`rajal.SamarkanDxHIV`), dan bila kunjungan memuat data HIV nama obat diganti `rajal.TeksResepHIV`. Dokter pemeriksa dan petugas Poli TB mencetak lengkap, karena faskes tujuan membutuhkannya. `dokumen` sudah mengimpor `rajal`, jadi tidak ada siklus; `rajal.BolehHIV` adalah fungsi ekspor kecil. Verifikasi publik QR tidak berubah: sejak awal tidak memuat diagnosis maupun obat (`rincianRujukan`, diuji).
- Catatan: surat dicetak dari satu kunjungan yang sama bagi semua pengunduh, jadi perawat yang mencetak surat untuk dokter akan mendapat surat tersamar; dokter pemeriksa perlu mencetaknya sendiri.

### Keterbatasan

- **Resep ARV tidak dapat dikenali andal.** Katalog obat (`rajal.Obat`, `obat-fornas.csv`) hanya punya kode KFA, nama, bentuk, dan satuan; tidak ada kolom kelas atau program. Daftar nama ARV tidak dikarang. Akibatnya obat disembunyikan seluruhnya pada kunjungan yang memuat data HIV (termasuk obat non-ARV di kunjungan itu), dan ARV pada kunjungan tanpa penanda HIV (mis. PEP atau PrEP tanpa diagnosis HIV, atau dokter yang meresepkan sebelum menulis diagnosis) tetap tampil.
- **Teks bebas tidak disaring**: keluhan, asesmen, rencana, tindakan, dan catatan resep yang diketik dokter dapat menyebut HIV dan tetap tampil. Nama dan isian di bagian lain layar periksa (mis. Rencana, SOAP) tidak diubah.
- **Surat Rujukan PDF**: lihat bagian "Resep, indeks, dan Surat Rujukan" di atas. Teks bebas `tindakan` yang dicetak pada surat tidak disaring.
- Penjagaan diagnosis dan resep dinilai dua kali: di handler (untuk jawaban dan audit) dan di dalam closure `Store.edit` (varian `...Jaga`, di bawah kunci yang sama dengan penulisan, terhadap isi terkini). Dengan itu indeks yang bergeser atau diagnosis HIV yang baru ditambah tidak lolos di antara dua langkah. Penilaian hak (`bolehHIV`) memakai `PemeriksaID` pada isi terkini juga.
- Penolakan 403 pada resep kunjungan HIV sendiri memberi tahu bahwa kunjungan itu memuat data HIV (pada kunjungan non-HIV jawabannya normal). Itu setara dengan teks pengganti di rekam medis (butir 17).
- Isian `hiv_*` dan `tb_hiv*` tidak pernah ditampilkan oleh rekam medis ringkas (diuji di `hiv_test.go`), jadi yang disamarkan di rekam medis adalah diagnosis, obat, dan lab.
- Penyamaran diagnosis tidak mengubah jejak audit lama: entri `TAMBAH dx` di jejak admin masih memuat kode diagnosis yang ditambahkan (di luar cakupan PR ini).
- Belum dicakup: layar Apotek dan Laboratorium sendiri (peran apoteker dan analis memang bekerja dengan obat dan hasil), resume, layar rawat inap (`ranap_*`), daftar TB (diagnosis TB tidak diubah), ekspor dan laporan (`internal/modules/laporan`).
- **Pustu lintas desa pada `bolehLabSensitif`**: pengecualian nakes Pustu menilai `row.K.TitikLayanan != ""` saja, tidak mengikat nakes ke desa atau titik layanan tertentu. Perlu diverifikasi apakah nakes Pustu desa A dapat melihat dan memesan lab sensitif pada kunjungan titik layanan desa B.

## Dampak ke pengguna (rekam medis dan lab)

- Perawat, bidan, dokter gigi, dan dokter yang bukan pemeriksa tidak lagi melihat diagnosis HIV, hasil Anti-HIV, dan obat pada kunjungan HIV di rekam medis dan layar periksa. Mereka melihat tulisan pengganti, dan tahu bahwa ada hal yang disembunyikan (keterangan tidak bisa dibuat tanpa memberi tahu itu). Perawat yang menyiapkan atau menyerahkan obat dari layar periksa tidak melihat daftar obat pada kunjungan HIV; yang menyerahkan obat adalah Apotek, yang tidak diubah.
- **Nakes Pustu**: hasil PoCT Anti-HIV yang ia kerjakan sendiri tampil "Hasil sensitif (terbatas)" setelah divalidasi, karena Pustu bukan dokter pemeriksa dan bukan Poli TB (`TestHIVPoCTPustuHasilSensitifTerbatas`). Ini berdampak klinis: yang mengerjakan tes tidak melihat hasilnya di layar periksa. Hasil tetap tampil di layar Laboratorium dan disampaikan lewat konseling, tetapi perlu keputusan (butir 10).
- **Hasil HBsAg, sifilis (TPHA), dan HCV** ikut disamarkan karena katalog lab menandainya `sensitif` sama dengan HIV (AGENTS 13.4). Dokter pemeriksa dan Poli TB tetap melihatnya; dokter di poli lain yang bukan pemeriksa dan perawat tidak. Bagi pasien hepatitis atau sifilis di poli umum yang diperiksa dokter lain, hasil tidak terlihat sampai ada keputusan (butir 11).
- Poli TB di Puskesmas lain tidak melihat data HIV pasien lewat rekam medis lintas.
- Dokter pemeriksa dan petugas Poli TB: tampilan tidak berubah, tetapi pembukaan rekam medis mereka kini tercatat di audit bila ada data HIV atau lab sensitif.
- Dokter yang menggantikan dokter pemeriksa di tengah kunjungan terkena aturan yang sama (butir keputusan 1 dan 4 di bawah).

## Tes (lanjutan)

- `internal/modules/rajal/hiv_rm_lab_test.go`: `KunjunganHIV`, `SamarkanDxHIV` (urutan, jumlah, tidak mengubah data asli), `SamarkanLabSensitif`, `AdaSensitifTampil`, `samarkanEntri`.
- `cmd/server/hiv_rm_lab_test.go`: dokter pemeriksa melihat; dokter lain, perawat, bidan tidak melihat diagnosis, obat, dan lab di rekam medis dan layar periksa; Poli TB melihat; rekam medis lintas menyamarkan; data tersimpan tidak berubah; audit tanpa isi dan diredam; hasil PoCT Pustu terbatas; `rajal.DxHIV` sama dengan `laporan.DxHIV`. Asersi negatif dilakukan pada potongan HTML tertentu (satu entri rekam medis, daftar diagnosis, bagian resep, tabel hasil lab) setelah memastikan penandanya ada, dan selalu berpasangan dengan asersi positif pada potongan yang sama.

- `cmd/server/hiv_rm_lab_celah_test.go`: order lab sensitif tidak tampil, tidak terhapus, dan tidak bertambah lewat POST (dokter pemeriksa tetap bisa mengubah); syarat Selesaikan, status resep, dan JSON simpan otomatis tanpa nama obat (Dolutegravir) dan tetap 422; tambah diagnosis HIV netral dan identik untuk kode ada atau belum; hapus, utamakan, dan ubah kasus diagnosis HIV 403 dengan data tak berubah dan audit DENIED tanpa kode; diagnosis non-HIV tetap dapat diubah.
- `cmd/server/hiv_resep_celah_test.go`: resep tambah, ubah, hapus oleh yang tak berhak pada kunjungan HIV (403 identik, data tak berubah, audit tanpa KFA dan teredam), kunjungan non-HIV normal, dokter pemeriksa normal.
- `internal/modules/rajal/hiv_resep_jaga_test.go`: penjagaan `...Jaga` di bawah kunci (`ErrHIVTertutup`, data tak berubah, isi terkini).
- `internal/modules/dokumen/rujukan_hiv_test.go`: data konteks Typst tersamar atau lengkap, verifikasi publik tanpa data klinis, `rajal.BolehHIV`. Uji PDF memakai data konteks karena Typst tidak terpasang di sandbox.
- `internal/modules/rajal/hiv_lab_simpan_test.go`: `SimpanTahanLab`.

## Belum dicakup di luar PR ini

- Apotek dan laboratorium (hasil lab sensitif di layar Laboratorium tetap memakai aturan lama).
- Kategori `DxTB` (diagnosis TB) di rawat jalan: tidak diubah (di ranap ikut disamarkan).
- Ekspor dan laporan (`internal/modules/laporan`): tidak disentuh.
- Ekspor laporan.
- Rawat inap kini dicakup: diagnosis HIV (bersama TB dan jiwa berat) disamarkan di layar ranap dan ditahan dari SATUSEHAT; aturan haknya berbeda (hanya peran dokter, tanpa pemeriksa atau Poli TB). Lihat `docs/catatan-ranap-satusehat-sensitif.md`.

## Butir keputusan Zali

1. **Dokter pengganti.** Perlu mekanisme resmi (mis. serah terima pemeriksa oleh dokter asli atau Kapus, tercatat di audit) atau cukup Poli TB? Belum dirancang.
2. **Dokter gigi.** Sekarang tidak pernah berhak di poli selain TB (tafsir "dokter" = peran `dokter`). Apakah dokter gigi yang memeriksa sendiri perlu setara?
3. **Perawat poli lain yang mengerjakan tes.** Alur pencatatan hasil rapid HIV yang dilakukan perawat atau ATLM di poli selain TB belum ada. Perlu keputusan: dikerjakan dokter, atau lewat modul lab.
4. **Penetapan pemeriksa.** Sekarang "dokter pertama yang menekan Mulai". Perlu pilihan eksplisit atau serah terima bila dokter pengganti menekan Mulai lebih dulu?
5. **Hasil lama.** Isian HIV yang sudah ada pada kunjungan lama tertutup kecuali Poli TB. Perlu isi ulang pemeriksa untuk kunjungan berjalan?
6. **Audit.** Entri VIEW HIV dicatat juga bila kosong; perlu entri bagi percobaan membuka yang ditolak (sekarang hanya penolakan simpan yang tercatat)?
7. **Keterangan netral di layar.** Baris "Sebagian bagian khusus tidak tersedia..." ditampilkan karena tidak bergantung pada ada tidaknya data HIV. Bila Zali menilai keberadaan bagian khusus pun tidak boleh terlihat, hapus cabang `KhususTertutup` di `rajal_periksa.html`.
8. **Poli TB dinilai per kunjungan, bukan per petugas** (`auth.Session` tidak punya poli): semua peran pemeriksa (`IzinPeriksa`) lolos pada kunjungan Poli TB, termasuk perawat atau dokter yang sebenarnya bertugas di poli lain. Perlu konfirmasi bahwa itu yang dimaksud "petugas poli TB", atau perlu atribut poli penugasan pada sesi.
9. **Pustu luring.** `internal/modules/pustu/luring.go` (sekitar baris 256) langsung mengubah status ke DIPERIKSA saat sinkron tanpa menetapkan pemeriksa, jadi kunjungan Pustu luring tidak punya `PemeriksaID` dan HIV tertutup (kecuali Poli TB) sampai dokter menekan tombol "Saya dokter pemeriksa kunjungan ini" di layar periksa. Modul pustu sengaja tidak diubah. Perlu keputusan: cukup jalur tombol itu, atau sinkron luring menetapkan pemeriksa (nakes Pustu bukan peran dokter, jadi aturan sekarang tidak pernah menetapkan).
10. **Hasil PoCT Pustu.** Apakah nakes Pustu yang mengerjakan PoCT Anti-HIV sendiri boleh melihat hasilnya di layar periksa (sekarang tidak)? Pilihan: tetap terbatas, atau pengecualian bagi pengerjanya.
11. **HBsAg, sifilis, HCV.** Katalog lab menandai tes ini `sensitif` seperti HIV (AGENTS 13.4), jadi kini dibatasi dengan aturan HIV. Perlu konfirmasi Zali: apakah dibatasi sama seperti HIV, atau hanya HIV (AHIV, HIVSIF) yang memakai aturan dokter pemeriksa atau Poli TB. Bila hanya HIV, katalog lab perlu penanda terpisah.
12. **Resep ARV.** Tanpa kolom kelas atau program ARV di katalog obat, penyembunyian obat kasar (seluruh obat pada kunjungan yang memuat data HIV). Perlu keputusan: tambahkan penanda ARV di katalog obat (data dari Kemenkes atau Fornas), atau terima keterbatasan ini.
13. **Rekam medis lintas Puskesmas.** Data HIV selalu disamarkan, juga bagi Poli TB dan pemeriksa. Apakah petugas Poli TB di Puskesmas lain perlu melihatnya (mis. rujukan TB-HIV) dengan dasar pembukaan tertentu?
14. **Daftar kode HIV** B20-B24 dan Z21 masih sementara (sama dengan `laporan.DxHIV`); konfirmasi pemilik, dan setujui PR lanjutan agar `laporan.DxHIV` memanggil `rajal.DxHIV`.
15. **Jalan buntu syarat resep.** Syarat dosis dan jumlah obat tetap memblokir Selesaikan, tetapi bagi yang tak berhak obatnya tersembunyi, jadi tidak bisa dilengkapi. Siapa yang melengkapi ARV bila dokter pemeriksa berhalangan atau diganti dokter pengganti? Pilihan: dokter pemeriksa melengkapi lebih dulu, serah terima pemeriksa (butir 1 dan 4), atau pengecualian terbatas. Sampai diputuskan, pesan hanya meminta dokter pemeriksa melengkapi.
16. **Daftar kode HIV kandidat tambahan.** Kode berikut belum masuk `DxHIV` (B20-B24 dan Z21): R75 (bukti laboratorium HIV), O98.7 (HIV pada kehamilan), F02.4 (demensia pada penyakit HIV), dan Z11.4 (skrining HIV). Perlu keputusan pemilik; bila ditambah, `laporan.DxHIV` dan `rajal.DxHIV` harus diubah bersama (`TestDxHIVSamaDenganLaporan`).
17. **Teks pengganti menandai kunjungan HIV.** "Diagnosis sensitif" dan "Obat pada kunjungan ini tidak ditampilkan (terbatas)" hanya muncul pada kunjungan yang memuat data HIV, sehingga penggantinya sendiri memberi tanda. Apakah diterima, atau teks pengganti dibuat tampil pada setiap kunjungan (mis. keterangan umum di semua kunjungan)? "Hasil sensitif (terbatas)" dan "Ada pemeriksaan sensitif (terbatas)" lebih netral karena juga dipakai HBsAg, TPHA, dan HCV.
18. **Pengecualian order lab sensitif untuk Pustu.** Order lab sensitif disembunyikan bagi yang tak berhak, kecuali nakes Pustu di kunjungan titik layanan desa (agar PoCT Anti-HIV Pustu tetap bisa dipesan dan dikerjakan; `TestPustuPoCT` mengandalkannya). Konfirmasi bahwa pengecualian ini benar, bersama butir 10 (hasilnya tetap terbatas bagi Pustu).
19. **Rawat inap.** Diagnosis sensitif di ranap hanya terlihat oleh peran dokter, bukan menurut pemeriksa rawat jalan atau Poli TB (ranap tidak punya konsep itu; DPJP hanya nama). Lihat butir keputusan di `docs/catatan-ranap-satusehat-sensitif.md`.
