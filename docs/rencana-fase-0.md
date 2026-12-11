# Rencana pondasi (Fase 0) sebelum melanjutkan fitur

PRD Bagian 7 menempatkan repo, CI, database berpartisi, master data, portal publik, dan satu alur lengkap di Fase 0. Prototipe layar (Loket, Rawat Jalan) sudah dikerjakan lebih dulu. Layar itu **tidak dibuang**; urutan berikutnya kembali ke pondasi.

| Urut | Pekerjaan | Keadaan |
|---|---|---|
| 1 | CI: gofmt, vet, golangci-lint, build | Ada |
| 2 | Tes otomatis dan `go test -race` di CI (AGENTS Bagian 6) | Ada |
| 3 | Dependensi: pgx, goose, argon2. sqlc menyusul | Ada (go.mod, go.sum) |
| 4 | Skema awal (goose): fasilitas, pengguna, peran, penugasan peran, `audit_logs` berpartisi | Ada di `db/migrations`, diuji CI pada PostgreSQL 16 |
| 5 | Login petugas: Argon2id, sesi server (batas diam 30 menit), cookie HttpOnly dan SameSite=Strict, blokir 15 menit setelah 5 gagal, peran aktif dan pemisahan izin per peran | Ada untuk portal RME (akun contoh di memori). Akun dan penugasan peran dibaca dari PostgreSQL bila `DATABASE_URL` diisi (akun contoh disalin otomatis hanya di lingkungan uji). Ada juga: Captcha SVG lokal setelah 3 gagal, wajib ganti kata sandi sementara, akun terikat Puskesmas, jejak mencatat akun dan Puskesmas. TOTP wajib untuk kapus, admin_puskesmas, gfk, dinkes_bidang, superadmin_it (pquerna/otp; rahasia dienkripsi AES-256-GCM, 8 kode pemulihan sekali pakai, kode tidak bisa dipakai ulang, 5 kali salah sesi berakhir). Peringatan sesi di menit ke-28 dengan tombol Tetap masuk (dibagi antar-tab). Belum: Trusted Device, sesi di database |
| 6 | Audit log yang tidak bisa diubah, mencatat peran aktif | Ada. Bila `DATABASE_URL` diisi, server menjalankan migrasi goose saat mulai dan menulis jejak (LOGIN, FAILED_LOGIN, LOGOUT, SWITCH_ROLE, DENIED, aksi Loket dan Rawat Jalan) ke `audit_logs`; UPDATE/DELETE ditolak trigger. Tanpa `DATABASE_URL` jejak di memori. Diuji CI pada PostgreSQL 16. Belum: kolom pengguna (UUID) dan fasilitas, menunggu akun di database |
| 7 | Master data wilayah dan Puskesmas masuk database (seed migration) | Ada: migrasi `00002` (17 kecamatan, 231 desa/kelurahan, 26 Puskesmas dengan koordinat, wilayah kerja berlaku-tanggal; satu desa tepat satu Puskesmas pada satu tanggal dijaga constraint). Uji Go memastikan isinya sama dengan CSV. Layar masih membaca CSV tertanam sampai langkah 8 |
| 8 | Pasien, kunjungan, pemeriksaan, tarif dipindah dari memori ke database | Berjalan bertahap: (8a) akun petugas selesai; (8b) pasien, kunjungan, rincian dan pembayaran Loket selesai: migrasi `00003` (`patients`, `encounters` berpartisi bulanan, DELETE ditolak), tulis ke database dulu baru ubah layar, dimuat ulang saat server mulai (90 hari terakhir). (8c) pemeriksaan Rawat Jalan selesai: migrasi `00004` (`pemeriksaan`, terkunci setelah selesai di tingkat database, DELETE ditolak). (8d) master tarif berversi selesai: migrasi `00005` (`tarif_layanan`, 144 baris Perda 1/2024, rentang berlaku tidak tumpang tindih); Loket dan Administrasi membaca tarif yang berlaku hari ini dari database. Berikutnya `sqlc` untuk seluruh query. Catatan: penomoran masih dihitung satu server; untuk banyak server perlu sequence/kunci baris di database |
| 9 | Alur lengkap 1 Puskesmas percontohan | Belum |

Aturan kerja: tiap langkah satu PR kecil, lulus CI, dan tidak memakai data pasien nyata.
