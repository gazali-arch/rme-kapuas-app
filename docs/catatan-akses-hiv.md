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
- Ditetapkan oleh dokter pertama yang menekan Mulai (`Store.TetapkanPemeriksa`) atau yang pertama menyimpan bagian apa pun (`Store.edit`). Sekali terisi, tidak berganti.
- Hanya peran `dokter` yang menetapkan. Perawat yang menekan Mulai atau mengisi tanda vital tidak menjadi pemeriksa. Dokter gigi tidak menetapkan, jadi tidak pernah berhak atas HIV di poli selain TB.
- Penetapan menghasilkan entri audit `UPDATE pemeriksa` bila dilakukan lewat tombol Mulai.
- Kunjungan lama (sebelum perubahan ini) tidak punya `PemeriksaID`: HIV tertutup bagi semua peran kecuali di Poli TB.

## Perilaku di layar

- Layar pemeriksaan: bagian HIV (`d.HIV`) hanya disusun bila `bolehHIV`; bagi yang lain bagian itu tidak ada di halaman dan isinya tidak dikirim.
- `POST /rme/poli/{vid}/simpan/hiv`, termasuk simpan otomatis: bila tidak berhak, 403 dengan pesan "Bagian HIV hanya untuk dokter pemeriksa kunjungan ini atau petugas Poli TB." (JSON untuk simpan otomatis), isian tidak disimpan, dan audit mencatat `DENIED simpan bagian HIV` dengan target ID kunjungan, tanpa isi.
- Peringatan saat Selesaikan (`PeringatanHIV`) hanya muncul bagi yang berhak.
- Audit akses: setiap pembukaan layar yang menampilkan bagian HIV kepada yang berhak dicatat `VIEW layar periksa`, target `<vid> bagian sensitif: HIV`, juga bila bagian masih kosong. Sebelumnya HIV dicatat hanya bila terisi. Peredaman `JendelaAuditView` (30 menit per pelaku, kunjungan, jenis) tetap berlaku.
- Layar Kunjungan Sehat dan CKG tidak memuat bagian HIV, jadi tidak lagi mencatat jenis HIV. Simpan hiv pada kunjungan Sehat atau CKG tetap ditolak: 403 bagi yang tidak berhak, 422 bagi dokter pemeriksa (aturan `bagianSakit`).
- Daftar bagian di lompat/status (`statusBagian`, `urutanBagian`) tidak memuat HIV, jadi tidak ada yang perlu disembunyikan di sana.

## Dampak ke pengguna

- Perawat, bidan, dan dokter gigi di Poli Umum, KIA, Gigi, dan poli lain tidak lagi melihat bagian HIV. Pada pasien yang tesnya dikerjakan perawat di poli selain TB, pencatatan HIV tidak bisa dilakukan perawat; harus lewat dokter pemeriksa atau dialihkan ke Poli TB.
- Dokter pengganti, atau dokter kedua yang membuka kunjungan yang dimulai dokter lain, tidak melihat bagian HIV dan mendapat 403 bila memaksa menyimpan. Jalan keluar yang aman dengan aturan saat ini hanya Poli TB (pendaftaran kunjungan di Poli TB; mekanisme pengalihan belum dirancang).
- Dokter yang menyimpan bagian apa pun lebih dulu daripada dokter yang dimaksud menjadi pemeriksa, dan tidak bisa dibalik. Bila dokter pengganti membuka lebih dulu dan menyimpan, dokter asli kehilangan akses HIV pada kunjungan itu.
- Hasil HIV yang sudah tersimpan oleh perawat atau bidan sebelum perubahan ini tetap ada di data, tetapi tidak terlihat oleh mereka lagi, dan terlihat hanya di Poli TB atau jika dokter menjadi pemeriksa (hanya bila kunjungan itu mendapat `PemeriksaID`; kunjungan lama tertutup kecuali Poli TB).
- Kunjungan yang sedang berjalan saat rilis: bila belum ada dokter yang memulai atau menyimpan, tidak ada pemeriksa dan HIV tertutup sampai dokter menekan Mulai atau menyimpan.
- Dokter yang berstatus Kapus dengan peran aktif dokter diperlakukan seperti dokter lain (berdasarkan UserID); Kapus dengan peran aktif kapus tetap 403.

## Tes

- `internal/modules/rajal/akses_hiv_test.go`: semua kombinasi peran x poli x status pemeriksa, UserID kosong, matriks izin tidak berubah, jsonb.
- `internal/modules/rajal/akses_hiv_store_test.go`: penetapan pemeriksa, tidak direbut, tahan restart.
- `cmd/server/akses_hiv_test.go`: dokter pemeriksa, dokter lain, perawat, bidan, Poli TB, kunjungan tanpa pemeriksa, simpan dan simpan otomatis 403, audit tanpa isi.
- Diubah: `cmd/server/audit_sensitif_test.go` (akses HIV dicatat walau kosong) dan `cmd/server/uji_celah_test.go` (Kunjungan Sehat: perawat 403, dokter pemeriksa tetap 422). Maksud tes lama tetap: tanpa isi di jejak, POST tidak mencatat VIEW, kunjungan Sehat menolak HIV. Tes lain (`hiv_test.go`) lulus tanpa perubahan karena dokter1 menekan Mulai.

## Belum dicakup (PR terpisah)

- Bagian TB (`tb_hiv`, `tb_hiv_edukasi_tgl`) dan kategori `DxTB`: tidak diubah. Status HIV di bagian TB masih dapat dibaca semua pemegang `IzinPeriksa`.
- Rekam medis ringkas dan lintas Puskesmas: tidak memuat isian `hiv_*` (diuji di `hiv_test.go`), tetapi belum ada aturan akses per pemeriksa.
- Daftar pasien TB (`tb_daftar.go`), apotek, dan laboratorium (hasil lab sensitif tetap memakai aturan `Sensitif` lama).
- Ekspor dan laporan (`internal/modules/laporan`): tidak disentuh.
- Pelaku audit untuk penetapan pemeriksa lewat simpan bagian tidak membuat entri tambahan selain entri simpan yang sudah ada.

## Butir keputusan Zali

1. **Dokter pengganti.** Perlu mekanisme resmi (mis. serah terima pemeriksa oleh dokter asli atau Kapus, tercatat di audit) atau cukup Poli TB? Belum dirancang.
2. **Dokter gigi.** Sekarang tidak pernah berhak di poli selain TB (tafsir "dokter" = peran `dokter`). Apakah dokter gigi yang memeriksa sendiri perlu setara?
3. **Perawat poli lain yang mengerjakan tes.** Alur pencatatan hasil rapid HIV yang dilakukan perawat atau ATLM di poli selain TB belum ada. Perlu keputusan: dikerjakan dokter, atau lewat modul lab.
4. **Penetapan pemeriksa.** Cukup "dokter pertama yang memulai atau menyimpan", atau perlu pilihan eksplisit saat Mulai?
5. **Hasil lama.** Isian HIV yang sudah ada pada kunjungan lama tertutup kecuali Poli TB. Perlu isi ulang pemeriksa untuk kunjungan berjalan?
6. **Audit.** Entri VIEW HIV dicatat juga bila kosong; perlu entri bagi percobaan membuka yang ditolak (sekarang hanya penolakan simpan yang tercatat)?
