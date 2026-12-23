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

### Keterbatasan

- **Resep ARV tidak dapat dikenali andal.** Katalog obat (`rajal.Obat`, `obat-fornas.csv`) hanya punya kode KFA, nama, bentuk, dan satuan; tidak ada kolom kelas atau program. Daftar nama ARV tidak dikarang. Akibatnya obat disembunyikan seluruhnya pada kunjungan yang memuat data HIV (termasuk obat non-ARV di kunjungan itu), dan ARV pada kunjungan tanpa penanda HIV (mis. PEP atau PrEP tanpa diagnosis HIV, atau dokter yang meresepkan sebelum menulis diagnosis) tetap tampil.
- **Teks bebas tidak disaring**: keluhan, asesmen, rencana, tindakan, dan catatan resep yang diketik dokter dapat menyebut HIV dan tetap tampil. Nama dan isian di bagian lain layar periksa (mis. Rencana, SOAP) tidak diubah.
- Isian `hiv_*` dan `tb_hiv*` tidak pernah ditampilkan oleh rekam medis ringkas (diuji di `hiv_test.go`), jadi yang disamarkan di rekam medis adalah diagnosis, obat, dan lab.
- Penyamaran diagnosis tidak mengubah jejak audit lama: entri `TAMBAH dx` di jejak admin masih memuat kode diagnosis yang ditambahkan (di luar cakupan PR ini).
- Belum dicakup: layar Apotek dan Laboratorium sendiri (peran apoteker dan analis memang bekerja dengan obat dan hasil), surat rujukan dan resume, layar rawat inap (`ranap_*`), daftar TB (diagnosis TB tidak diubah), ekspor dan laporan (`internal/modules/laporan`).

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

## Belum dicakup di luar PR ini

- Apotek dan laboratorium (hasil lab sensitif di layar Laboratorium tetap memakai aturan lama).
- Kategori `DxTB` (diagnosis TB): tidak diubah.
- Ekspor dan laporan (`internal/modules/laporan`): tidak disentuh.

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
