# Catatan peran database (P0)

## Masalah
Compose lama memakai `POSTGRES_USER=rme` (superuser) untuk aplikasi, cadangan, dan uji pulih. Superuser atau pemilik tabel dapat menjalankan `ALTER TABLE ... DISABLE TRIGGER`, sehingga trigger append-only `audit_logs` dan trigger tolak-hapus rekam medis (`tolak_hapus`, `pemeriksaan_kunci`, dan lain-lain) tidak benar-benar menjamin data tidak berubah.

## Rancangan
| Peran | Atribut | Dipakai oleh | Hak |
|---|---|---|---|
| `rme` | superuser bawaan image | administrasi manual, `pg_isready` | tidak dipakai aplikasi |
| `rme_pemilik` | LOGIN, bukan superuser, pemilik database/skema/tabel | layanan `migrasi` saja | DDL |
| `rme_app` | LOGIN, bukan superuser/CREATEDB/CREATEROLE, bukan pemilik | aplikasi (`DATABASE_URL`), `/app/akun` | lihat di bawah |
| `rme_cadangan` | LOGIN, CREATEDB, anggota `pg_read_all_data` | `cadangan`, `uji-pulih` | baca semua, tidak bisa menulis |

Hak `rme_app` (satu sumber: fungsi `rme_terapkan_hak()` di migrasi `00041_hak_peran_aplikasi.sql`):
- `CONNECT`, `USAGE` skema `public`, tanpa `CREATE`.
- `SELECT, INSERT, UPDATE` pada semua tabel, kecuali `UPDATE` dicabut dari `audit_logs` (dan partisinya), `mutasi_stok`, `penyerahan_obat`.
- `goose_db_version` (riwayat migrasi): hanya `SELECT`. Baris versi palsu dapat membuat migrasi keamanan dilewati, dan aplikasi tidak perlu menulisnya.
- `DELETE` hanya pada `sesi` dan `user_recovery_codes`. Itu satu-satunya `DELETE` di `db/queries` (`sesi.sql`, `akun.sql`, `housekeeping.sql`) dan di kode Go. Tidak ada `TRUNCATE`, `REFERENCES`, `TRIGGER`.
- `USAGE, SELECT` pada sequence (kecuali sequence `goose_db_version`), `EXECUTE` pada fungsi (kecuali `rme_terapkan_hak()`).
- Skema `public`: `CREATE` dicabut dari `PUBLIC` secara eksplisit di `rme_terapkan_hak()`. PostgreSQL 15+ sudah begitu untuk database baru, tetapi volume hasil `pg_upgrade` dari versi lama masih memberi `CREATE` ke `PUBLIC`. Pencabutan hanya berlaku bila pemanggil pemilik skema atau superuser (selain itu `REVOKE` tidak berefek); `rme_pemilik` memenuhi syarat itu. Aman: pemilik dan superuser tidak bergantung pada hak `PUBLIC`.
- `ALTER DEFAULT PRIVILEGES FOR ROLE <pemilik>` memberi `SELECT, INSERT, UPDATE` (tabel dan partisi) serta `USAGE, SELECT` (sequence) otomatis untuk objek baru dari migrasi berikutnya.

Tabel ephemeral baru yang perlu `DELETE` harus diberi `GRANT DELETE` eksplisit di migrasinya, dan daftar di `rme_terapkan_hak()` diperbarui.

### Migrasi
Migrasi goose tertanam di biner dan dulu dijalankan aplikasi saat start (`db.Migrasi` di `cmd/server/main.go`). Sekarang:
- compose menjalankan layanan `migrasi` (`/app/server migrasi`, memakai `DATABASE_URL_PEMILIK`) sebelum `app`; `app` menunggu `service_completed_successfully`.
- `app` memakai `APP_MIGRASI=mati`, jadi tidak pernah menjalankan DDL dan tidak memegang kata sandi pemilik.
- `/app/akun` (`cmd/akun`) juga menghormati `APP_MIGRASI=mati`. Kontainer `app` sudah membawa variabel itu, jadi `docker compose exec app /app/akun ...` tidak memanggil `db.Migrasi`. Tanpa itu goose memang hanya membaca `goose_db_version` bila tidak ada migrasi tertunda, tetapi bila ada, `rme_app` gagal dengan galat izin (tidak ada tulisan yang lolos).
- Tanpa `APP_MIGRASI=mati`: bila `DATABASE_URL_PEMILIK` terisi, migrasi lewat koneksi pemilik yang ditutup sesudahnya; bila kosong, lewat pool aplikasi seperti sebelumnya (pengembangan lokal dan job Docker CI tidak berubah).
- `internal/platform/db` kini memakai `goose.WithAllowOutofOrder(true)`. Alasan: nomor `00041` lebih kecil dari `00060` dan `00061` yang mungkin sudah terpasang di server; tanpa opsi ini goose menolak berjalan ("missing migrations").

### Housekeeping dan partisi
Pekerja housekeeping memanggil `ensure_encounter_partitions`, `ensure_audit_partitions`, `ensure_outbox_partitions` (`db/queries/housekeeping.sql`), yang menjalankan `CREATE TABLE ... PARTITION OF`. Tidak ada `REINDEX`, `VACUUM`, atau DDL lain di kode Go.

Pilihan yang diambil: tiga fungsi itu diganti (`CREATE OR REPLACE`) di migrasi 00041 menjadi `SECURITY DEFINER` (pemilik = `rme_pemilik`, `search_path = public, pg_temp`). Partisi dibuat dengan hak pemilik, lalu `DEFAULT PRIVILEGES` memberi hak ke `rme_app`.
- `bulan_depan` dibatasi 0..24; di luar itu fungsi memunculkan galat. Aplikasi yang diretas tidak dapat membuat partisi tanpa batas.
- `EXECUTE` dicabut dari `PUBLIC` untuk semua fungsi `SECURITY DEFINER` di `public` (`rme_terapkan_hak()` mengulang pencabutan ini setiap dijalankan), dan hanya `rme_app` serta pemilik yang punya. `rme_cadangan` tidak dapat memanggilnya. `GRANT EXECUTE ON ALL FUNCTIONS ... TO rme_app` hanya memberi ke `rme_app`, bukan ke `PUBLIC`, jadi tidak membuka kembali.
- ACL tabel induk tidak diturunkan ke partisi, sedangkan `DEFAULT PRIVILEGES` memberi `UPDATE` ke tiap tabel baru. Karena itu `ensure_audit_partitions` mencabut `UPDATE, DELETE, TRUNCATE` dari `rme_app` pada partisi yang baru dibuat. Tabel berpartisi lain (`encounters`, `outbox_jobs`) memang di-`UPDATE` aplikasi, jadi tidak dicabut; `DELETE` tidak pernah diberikan ke partisi.
Alternatif yang ditolak: koneksi pemilik kedua (`DATABASE_URL_PEMILIK`) untuk pekerja. Itu membuat kata sandi pemilik hidup di proses aplikasi sehingga RCE di aplikasi bisa mematikan trigger. Dengan `SECURITY DEFINER`, aplikasi hanya bisa membuat partisi berdasarkan bulan, bukan DDL bebas. Dampak penyalahgunaan terbatas pada partisi bulanan, paling banyak 25 per panggilan.

### Cadangan dan uji pulih
- `pg_dump` butuh baca semua tabel: `rme_cadangan` dengan `pg_read_all_data` (PostgreSQL 14+; image `postgres:16`). Tidak memakai pemilik, jadi kontainer cadangan tidak bisa mematikan trigger.
- Uji pulih membuat dan menghapus database sementara (`createdb`/`dropdb`): butuh `CREATEDB`. Peran itu hanya bisa menghapus database yang ia buat sendiri. Pemulihan memakai `--no-owner --no-acl`, jadi objek hasil pulih dimiliki `rme_cadangan`. Ekstensi `pg_trgm` dan `btree_gist` berstatus *trusted* sehingga dapat dipasang non-superuser pemilik database uji.

## Instalasi baru
`pasang-server.sh` membuat `.env` dengan `DB_PASSWORD`, `DB_PASSWORD_PEMILIK`, `DB_PASSWORD_APP`, `DB_PASSWORD_CADANGAN` (acak, heksadesimal). Saat volume database pertama kali dibuat, `deploy/initdb/10-peran-database.sh` menjalankan `deploy/peran-database.sql` (membuat peran, `rme_pemilik` menjadi pemilik database, `PUBLIC` dicabut `CONNECT`). Kata sandi dikirim lewat stdin, bukan argumen proses. Lalu `migrasi` membuat skema sebagai `rme_pemilik` dan migrasi 00041 memberi hak. Salin keempat kata sandi ke tempat aman di luar server.

## Server lama (superuser `rme` masih dipakai aplikasi)
Tidak otomatis. `pasang-server.sh` pada `.env` lama tanpa kata sandi peran dan dengan volume `rme-kapuas_dbdata` **berhenti** dengan pesan (layanan yang berjalan tidak disentuh). Bila `.env` sudah lengkap tetapi `deploy/.peran-selesai` tidak ada, ia memeriksa database: peran `rme_pemilik` harus ada (db harus berjalan), kalau tidak ia berhenti juga. Dengan begitu migrasi yang gagal di tengah tidak berlanjut ke `compose up` pada database tanpa peran.

Urutan yang harus diikuti. Compose versi baru menolak jalan tanpa kata sandi peran di `.env`, jadi **cadangan dibuat sebelum checkout versi baru**:
1. Masih di versi lama: `cd /opt/rme-kapuas-app/deploy && sudo docker compose --env-file .env run --rm -e CADANGAN_SEKALI=1 cadangan`. Pastikan `cadangan/status-terakhir.txt` berisi `status: BERHASIL` dan kunci age pembuka ada di luar server. Disarankan memastikan satu cadangan bisa dibuka dan dipulihkan di komputer lain.
2. Checkout versi baru: `sudo git -C /opt/rme-kapuas-app fetch --tags && sudo git -C /opt/rme-kapuas-app checkout --detach <tag-atau-sha>`.
3. `cd /opt/rme-kapuas-app/deploy && sudo bash migrasi-peran-database.sh`. Skrip menolak jalan bila cadangan tidak BERHASIL atau lebih dari 24 jam, meminta ketik `MIGRASI`, lalu:
   - menyalin `.env` ke `.env.sebelum-peran` (tidak menimpa salinan lama) dan menambah tiga kata sandi; bila skrip gagal, `.env` dikembalikan dari salinan itu;
   - `docker compose build` **sebelum** aplikasi dihentikan (downtime tidak mencakup build);
   - menghentikan `app`/`cadangan`/`uji-pulih`, `up -d --wait db` (db dibuat ulang dan ditunggu sehat sebelum `psql`);
   - membuat peran, memindahkan kepemilikan semua objek `public` ke `rme_pemilik` (satu transaksi, `deploy/peran-ubah-pemilik.sql`);
   - `docker compose up -d --wait` (migrasi 00041 berjalan sebagai pemilik);
   - memeriksa login `rme_app` lewat TCP dengan sandi dari `.env`, bukan istimewa, dan tidak ada tabel yang bukan milik `rme_pemilik`. Hanya bila lulus ia menulis `deploy/.peran-selesai`.
4. Uji manual: masuk, buat satu kunjungan, cek `docker compose logs migrasi app`.
5. Jalankan `pasang-server.sh` seperti biasa untuk pembaruan berikutnya. Hapus `deploy/.env.sebelum-peran` setelah yakin (berisi `.env` lama).
Perkiraan henti layanan: dari penghentian `app` sampai `up` selesai, beberapa menit (build sudah selesai sebelumnya).

### Pemulihan bila gagal
- Pemindahan kepemilikan satu transaksi: gagal = tidak ada perubahan. Peran baru bersifat aditif dan tidak mengganggu versi lama.
- Setelah pemindahan, superuser `rme` tetap bisa mengakses semuanya, sehingga versi lama (compose lama + `DATABASE_URL` memakai `rme`) tetap berjalan: `git checkout --detach <versi-lama>` lalu `docker compose up -d --build`.
- Skrip yang gagal mengembalikan `.env` dari `.env.sebelum-peran`. Bila peran sudah dibuat, menjalankannya lagi aman (sandi peran diatur ulang dan kepemilikan dipindah idempoten).
- Pilihan terakhir: pulihkan dari cadangan age.
- Kembalikan kepemilikan (bila perlu): ganti `rme_pemilik` dengan `rme` pada loop di `peran-ubah-pemilik.sql`.

## Memulihkan cadangan ke server baru
Cadangan `pg_dump` memuat `GRANT` dan pemilik objek (`rme_pemilik`, `rme_app`), tetapi tidak memuat peran itu sendiri. Pada server baru jalankan dulu `deploy/peran-database.sql` sebagai superuser (instalasi baru melakukannya otomatis lewat `initdb` saat volume dibuat; pada database kosong yang dibuat manual, kirim sandi lewat `\set sandi_pemilik/sandi_app/sandi_cadangan` seperti di skrip), baru memulihkan dump ke database itu. Tanpa peran, `pg_restore` gagal pada `ALTER ... OWNER` dan `GRANT`. Uji pulih otomatis tidak terpengaruh (memakai `--no-owner --no-acl`).

## Uji otomatis
CI job `migrasi`, langkah "Peran database": membuat database `rme_peran`, menjalankan `deploy/peran-database.sql`, menjalankan goose sebagai `rme_pemilik` (`TestPostgresMigrasiPemilik`), lalu `db/tests-peran/peran_app.sql` sebagai `rme_app`. Langkah "Goose out-of-order" memigrasi database baru sebagai `rme_pemilik`, menghapus baris versi 41 dari `goose_db_version`, membuka kembali `EXECUTE` fungsi partisi ke `PUBLIC` dan `UPDATE audit_logs` ke `rme_app`, menjalankan migrasi lagi (harus sukses, memasang 41 lagi, dan mengunci hak kembali), lalu menjalankan `peran_app.sql`. Langkah "Migrasi server LAMA" membuat database `rme_lama` dengan goose sebagai superuser, menghapus baris 41, lalu menjalankan `peran-database.sql`, `peran-ubah-pemilik.sql`, goose sebagai `rme_pemilik`, dan `peran_app.sql` sebagai `rme_app`. Uji `peran_app.sql` memastikan: `rme_app` tidak bisa `ALTER TABLE ... DISABLE TRIGGER`, `DROP TRIGGER`, `CREATE TABLE`; tidak punya `DELETE`/`TRUNCATE` pada `encounters`, `pemeriksaan`, `audit_logs`; bisa `INSERT` pasien dan kunjungan; partisi baru dari `ensure_*_partitions(14)` dimiliki `rme_pemilik`, memberi `SELECT/INSERT` ke `rme_app` (partisi audit tanpa `UPDATE/DELETE/TRUNCATE`), kunjungan masuk ke partisi baru, `ensure_*_partitions(25)` ditolak, `rme_cadangan` tidak punya `EXECUTE` fungsi partisi, `rme_app` tidak punya `EXECUTE` `rme_terapkan_hak()`, dan `goose_db_version` hanya bisa dibaca.

## Risiko dan batas
- **Belum dijalankan di PostgreSQL nyata.** Sandbox tidak punya PostgreSQL atau Docker. Yang dicek lokal: `gofmt`, `go vet`, `go test` (paket yang disentuh, uji Postgres di-skip), `bash -n`/`sh -n`, uji skrip cadangan/uji pulih yang sudah ada, validasi YAML compose, dan simulasi stub untuk skrip initdb. SQL migrasi 00041, `peran-database.sql`, `peran-ubah-pemilik.sql`, `peran_app.sql`, dan alur compose baru **baru terbukti saat CI berjalan**; perbaiki bila CI menolak. Hal yang paling mungkin perlu penyesuaian: nama kolom di INSERT uji, hak `CREATE EXTENSION` non-superuser, `shellcheck` pada skrip baru.
- Jalur server lama (`migrasi-peran-database.sh`) paling berisiko dan belum pernah dijalankan pada data nyata. Latih dulu di salinan (pulihkan cadangan ke VM uji).
- `rme_pemilik` dan superuser `rme` masih bisa mematikan trigger; jaminan ini melindungi dari aplikasi (termasuk bila diretas), bukan dari operator database. Kata sandi keduanya hanya ada di `.env` server. Kontainer `db` menerima ketiga sandi sebagai environment untuk initdb (tampil di `docker inspect` bagi root host).
- Migrasi masa depan yang membuat tabel/sequence lewat peran lain (bukan `rme_pemilik`) tidak mendapat `DEFAULT PRIVILEGES`.
- `rme_app` mendapat `UPDATE` di hampir semua tabel (tidak dipetakan per tabel); pembatasan per kolom/tabel belum dilakukan.
- `docker compose up` kini menjalankan ulang layanan `migrasi` setiap kali; aman karena goose idempoten.
- Migrasi bernomor 00041 yang disisipkan membutuhkan `WithAllowOutofOrder`; server yang sudah memakai versi lama tidak terpengaruh, tetapi migrasi out-of-order lain di masa depan juga akan diterima diam-diam.
- Pasang ulang `DB_PASSWORD` tidak mengubah sandi peran yang sudah ada di volume lama; ganti dengan `ALTER ROLE` manual lalu perbarui `.env`.
