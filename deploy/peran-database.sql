-- Membuat peran PostgreSQL SIKDA-RME. Dijalankan SEBAGAI SUPERUSER pada database aplikasi:
--   instalasi baru : deploy/initdb/10-peran-database.sh (otomatis saat volume database pertama kali dibuat)
--   server lama    : deploy/migrasi-peran-database.sh (dijalankan operator)
-- Variabel psql sandi_pemilik, sandi_app, sandi_cadangan WAJIB sudah diset oleh pemanggil lewat \set pada stdin
-- (bukan -v di argumen, supaya sandi tidak tampil di daftar proses). Pemanggil juga memvalidasi panjang dan isi sandi.
-- Aman dijalankan ulang: peran yang ada hanya diperbarui sandinya.
--
--   rme_pemilik : pemilik database, skema, dan tabel; hanya untuk migrasi (layanan `migrasi`). Bukan superuser.
--   rme_app     : dipakai aplikasi. Tanpa hak DDL, tanpa kepemilikan. Hak tabel diberikan oleh migrasi 00041.
--   rme_cadangan: baca semua data (pg_read_all_data) + CREATEDB untuk uji pulih. Tidak bisa mengubah data.
\set ON_ERROR_STOP on

SELECT 'CREATE ROLE rme_pemilik LOGIN' WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_pemilik') \gexec
SELECT 'CREATE ROLE rme_app LOGIN' WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') \gexec
SELECT 'CREATE ROLE rme_cadangan LOGIN' WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_cadangan') \gexec

SELECT format('ALTER ROLE rme_pemilik LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L', :'sandi_pemilik') \gexec
SELECT format('ALTER ROLE rme_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L', :'sandi_app') \gexec
SELECT format('ALTER ROLE rme_cadangan LOGIN NOSUPERUSER CREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L', :'sandi_cadangan') \gexec

GRANT pg_read_all_data TO rme_cadangan;

SELECT format('ALTER DATABASE %I OWNER TO rme_pemilik', current_database()) \gexec
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', current_database()) \gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO rme_app, rme_cadangan', current_database()) \gexec
