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

## Belum dicakup (PR terpisah)

- Rekam medis ringkas dan lintas Puskesmas: tidak memuat isian `hiv_*` (diuji di `hiv_test.go`), tetapi belum ada aturan akses per pemeriksa. Isian `tb_hiv*` belum diperiksa di jalur ini.
- Apotek dan laboratorium (hasil lab sensitif tetap memakai aturan `Sensitif` lama).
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
