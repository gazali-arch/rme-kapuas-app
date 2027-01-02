-- Uji hak peran. Dijalankan SEBAGAI rme_app pada database yang dimigrasi oleh rme_pemilik (CI job migrasi, langkah
-- "Peran database"). Bukan bagian db/tests (itu dijalankan sebagai superuser). Pelanggaran memunculkan galat.
\set ON_ERROR_STOP on
BEGIN;

DO $$
DECLARE
    n      integer;
    nama   text;
    pemilik text;
    t      text;
BEGIN
    IF current_user <> 'rme_app' THEN RAISE EXCEPTION 'uji harus dijalankan sebagai rme_app, bukan %', current_user; END IF;

    -- Bukan superuser, bukan pemilik apa pun, tanpa hak DDL.
    IF (SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolbypassrls FROM pg_roles WHERE rolname = 'rme_app') THEN
        RAISE EXCEPTION 'rme_app memiliki atribut istimewa';
    END IF;
    SELECT count(*) INTO n FROM pg_class c JOIN pg_namespace s ON s.oid = c.relnamespace
        WHERE s.nspname = 'public' AND pg_get_userbyid(c.relowner) = 'rme_app';
    IF n <> 0 THEN RAISE EXCEPTION 'rme_app memiliki % objek di skema public', n; END IF;
    IF has_schema_privilege('rme_app', 'public', 'CREATE') THEN RAISE EXCEPTION 'rme_app boleh CREATE di skema public'; END IF;

    -- Trigger jaminan tidak dapat dimatikan.
    FOREACH t IN ARRAY ARRAY['audit_logs', 'encounters', 'pemeriksaan', 'patients'] LOOP
        BEGIN
            EXECUTE format('ALTER TABLE %I DISABLE TRIGGER ALL', t);
            RAISE EXCEPTION 'rme_app berhasil ALTER TABLE % DISABLE TRIGGER', t;
        EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    END LOOP;
    BEGIN
        EXECUTE 'DROP TRIGGER audit_logs_tanpa_ubah_hapus ON audit_logs';
        RAISE EXCEPTION 'rme_app berhasil DROP TRIGGER audit_logs';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        EXECUTE 'CREATE TABLE tabel_liar (x integer)';
        RAISE EXCEPTION 'rme_app berhasil CREATE TABLE';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    -- Tidak ada DELETE/TRUNCATE pada data klinis dan audit (dicek lewat hak, bukan lewat trigger).
    FOREACH t IN ARRAY ARRAY['encounters', 'pemeriksaan', 'audit_logs', 'patients', 'users'] LOOP
        IF has_table_privilege('rme_app', t, 'DELETE') OR has_table_privilege('rme_app', t, 'TRUNCATE') THEN
            RAISE EXCEPTION 'rme_app memiliki DELETE/TRUNCATE pada %', t;
        END IF;
    END LOOP;
    IF has_table_privilege('rme_app', 'audit_logs', 'UPDATE') THEN RAISE EXCEPTION 'rme_app boleh UPDATE audit_logs'; END IF;
    -- Kode pasang TOTP: aplikasi membaca, menandai terpakai, dan menghitung salah (UPDATE); `akun` menerbitkan (INSERT). Tanpa DELETE/TRUNCATE.
    IF has_table_privilege('rme_app', 'totp_kode_pasang', 'DELETE') OR has_table_privilege('rme_app', 'totp_kode_pasang', 'TRUNCATE') THEN
        RAISE EXCEPTION 'rme_app memiliki DELETE/TRUNCATE pada totp_kode_pasang';
    END IF;
    IF NOT (has_table_privilege('rme_app', 'totp_kode_pasang', 'SELECT') AND has_table_privilege('rme_app', 'totp_kode_pasang', 'INSERT')
            AND has_table_privilege('rme_app', 'totp_kode_pasang', 'UPDATE')) THEN
        RAISE EXCEPTION 'rme_app tidak punya SELECT/INSERT/UPDATE pada totp_kode_pasang';
    END IF;
    -- Hitungan percobaan gagal: aplikasi membaca, menambah, dan mengosongkan (UPDATE). Pembersihan lewat fungsi SECURITY DEFINER,
    -- jadi rme_app tidak memegang DELETE/TRUNCATE (hak DELETE dicabut rme_terapkan_hak() setiap dijalankan ulang).
    IF NOT (has_table_privilege('rme_app', 'percobaan_gagal', 'SELECT') AND has_table_privilege('rme_app', 'percobaan_gagal', 'INSERT')
            AND has_table_privilege('rme_app', 'percobaan_gagal', 'UPDATE')) THEN
        RAISE EXCEPTION 'rme_app tidak punya SELECT/INSERT/UPDATE pada percobaan_gagal';
    END IF;
    IF has_table_privilege('rme_app', 'percobaan_gagal', 'DELETE') OR has_table_privilege('rme_app', 'percobaan_gagal', 'TRUNCATE') THEN
        RAISE EXCEPTION 'rme_app memiliki DELETE/TRUNCATE pada percobaan_gagal';
    END IF;
    IF NOT has_function_privilege('rme_app', 'percobaan_gagal_bersihkan(timestamptz, integer)', 'EXECUTE') THEN
        RAISE EXCEPTION 'rme_app tidak boleh EXECUTE percobaan_gagal_bersihkan';
    END IF;
    IF NOT has_table_privilege('rme_app', 'audit_logs', 'INSERT') THEN RAISE EXCEPTION 'rme_app tidak boleh INSERT audit_logs'; END IF;
    -- Jenis baru percobaan_gagal (00068): klaim kode TOTP, login prototipe, dan verifikasi QR gagal dapat ditulis dan diperbarui
    -- aplikasi; jenis asing ditolak CHECK.
    -- Nilai kunci_hash memakai 'e', 'f', 'g' agar tidak bertabrakan dengan pemeriksaan pembersihan di bawah (memakai 'a' dan 'b').
    INSERT INTO percobaan_gagal (jenis, kunci_hash, jumlah, sampai, diubah_at) VALUES
        ('totp_pakai', repeat('e', 64), 1, now() + interval '2 minutes', now()),
        ('demo_ip', repeat('f', 64), 1, now() + interval '15 minutes', now()),
        ('verifikasi_gagal', repeat('g', 64), 1, now() + interval '15 minutes', now());
    UPDATE percobaan_gagal SET jumlah = jumlah + 1 WHERE jenis = 'totp_pakai' AND kunci_hash = repeat('e', 64);
    BEGIN
        INSERT INTO percobaan_gagal (jenis, kunci_hash, jumlah, sampai, diubah_at) VALUES ('jenis_asing', repeat('h', 64), 1, now(), now());
        RAISE EXCEPTION 'percobaan_gagal menerima jenis asing';
    EXCEPTION WHEN check_violation THEN NULL; END;
    -- Registri QR (dokumen_terbit): aplikasi membaca, menyisipkan, dan mengubah status (UPDATE dibatasi trigger pada kolom
    -- status). Tanpa DELETE/TRUNCATE; kolom ringkasan tidak dapat diubah; status tidak kembali ke SAH.
    IF NOT (has_table_privilege('rme_app', 'dokumen_terbit', 'SELECT') AND has_table_privilege('rme_app', 'dokumen_terbit', 'INSERT')
            AND has_table_privilege('rme_app', 'dokumen_terbit', 'UPDATE')) THEN
        RAISE EXCEPTION 'rme_app tidak punya SELECT/INSERT/UPDATE pada dokumen_terbit';
    END IF;
    IF has_table_privilege('rme_app', 'dokumen_terbit', 'DELETE') OR has_table_privilege('rme_app', 'dokumen_terbit', 'TRUNCATE') THEN
        RAISE EXCEPTION 'rme_app memiliki DELETE/TRUNCATE pada dokumen_terbit';
    END IF;
    INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, sidik_sah)
    VALUES ('ABCDEFGHIJKLMNOPQRSTUV', 'KWT', 'KW/PERAN/0001', 'pkm-mantangai', 'Kuitansi Retribusi', 'Puskesmas Mantangai', now(), true);
    BEGIN
        UPDATE dokumen_terbit SET nomor = 'KW/PERAN/9999' WHERE kode = 'ABCDEFGHIJKLMNOPQRSTUV';
        RAISE EXCEPTION 'rme_app berhasil mengubah ringkasan dokumen_terbit';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    UPDATE dokumen_terbit SET status = 'DIBATALKAN', status_at = now(), alasan_status = 'uji' WHERE kode = 'ABCDEFGHIJKLMNOPQRSTUV';
    BEGIN
        UPDATE dokumen_terbit SET status = 'SAH' WHERE kode = 'ABCDEFGHIJKLMNOPQRSTUV';
        RAISE EXCEPTION 'rme_app berhasil mengembalikan dokumen_terbit ke SAH';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    -- Tagihan rawat inap (00069): aplikasi membaca, menyisipkan, dan mengubah; tanpa DELETE/TRUNCATE. Rincian terkunci saat LUNAS
    -- (trigger); penghitung nomor kuitansi hanya naik satu.
    IF NOT (has_table_privilege('rme_app', 'tagihan_ranap', 'SELECT') AND has_table_privilege('rme_app', 'tagihan_ranap', 'INSERT')
            AND has_table_privilege('rme_app', 'tagihan_ranap', 'UPDATE')
            AND has_table_privilege('rme_app', 'nomor_kuitansi_ranap', 'SELECT') AND has_table_privilege('rme_app', 'nomor_kuitansi_ranap', 'INSERT')
            AND has_table_privilege('rme_app', 'nomor_kuitansi_ranap', 'UPDATE')) THEN
        RAISE EXCEPTION 'rme_app tidak punya SELECT/INSERT/UPDATE pada tagihan_ranap dan nomor_kuitansi_ranap';
    END IF;
    IF has_table_privilege('rme_app', 'tagihan_ranap', 'DELETE') OR has_table_privilege('rme_app', 'tagihan_ranap', 'TRUNCATE')
       OR has_table_privilege('rme_app', 'nomor_kuitansi_ranap', 'DELETE') OR has_table_privilege('rme_app', 'nomor_kuitansi_ranap', 'TRUNCATE') THEN
        RAISE EXCEPTION 'rme_app memiliki DELETE/TRUNCATE pada tagihan_ranap atau nomor_kuitansi_ranap';
    END IF;
    INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, items, total, dibuka_at, diubah_at)
    VALUES ('R-PERAN1', 'pkm-mantangai', 'P-PERAN1', 'UMUM',
            '[{"kode":"E.1","uraian":"Administrasi","satuan":"Per Kunjungan","tarif":25000,"qty":1,"jumlah":25000,"asal":"OTOMATIS"}]', 25000, now(), now());
    INSERT INTO nomor_kuitansi_ranap (facility_id, periode, terakhir) VALUES ('pkm-mantangai', '209901', 1);
    UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2099/01/0001', dibayar_at = now(), versi = versi + 1
     WHERE rawat_id = 'R-PERAN1';
    -- Penjaga dokumen yatim (00070) berjalan dengan hak rme_app: LUNAS tanpa KWR sah ditolak, dengan KWR sah lolos.
    BEGIN
        SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
        RAISE EXCEPTION 'LUNAS tanpa dokumen KWR diterima rme_app';
    EXCEPTION WHEN integrity_constraint_violation THEN NULL; END;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;
    INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, sidik_sah)
    VALUES ('PERANKWRPERANKWRPERANK', 'KWR', 'KWR/MANTANGAI/2099/01/0001', 'pkm-mantangai', 'Kuitansi Retribusi Rawat Inap', 'Puskesmas Mantangai', now(), true);
    SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;
    BEGIN
        UPDATE tagihan_ranap SET total = 1, items = '[]', versi = versi + 1 WHERE rawat_id = 'R-PERAN1';
        RAISE EXCEPTION 'rme_app berhasil mengubah tagihan rawat inap yang sudah lunas';
    EXCEPTION WHEN insufficient_privilege OR check_violation THEN NULL; END;
    BEGIN
        DELETE FROM tagihan_ranap WHERE rawat_id = 'R-PERAN1';
        RAISE EXCEPTION 'DELETE tagihan_ranap seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    UPDATE nomor_kuitansi_ranap SET terakhir = terakhir + 1 WHERE facility_id = 'pkm-mantangai' AND periode = '209901';
    BEGIN
        UPDATE nomor_kuitansi_ranap SET terakhir = 1 WHERE facility_id = 'pkm-mantangai' AND periode = '209901';
        RAISE EXCEPTION 'rme_app berhasil menurunkan penghitung nomor kuitansi rawat inap';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    -- Retur obat rawat inap (00071): kepala dan tabel kunci boleh SELECT/INSERT/UPDATE; baris pengajuan dan penerimaan hanya
    -- dapat ditambah (UPDATE ditolak trigger walau hak UPDATE kembali setelah 00041 dipasang ulang); tanpa DELETE/TRUNCATE.
    -- Penjaga kepala (pemisahan tugas) berjalan dengan hak rme_app.
    FOREACH t IN ARRAY ARRAY['retur_obat_ranap', 'retur_obat_ranap_kunci'] LOOP
        IF NOT (has_table_privilege('rme_app', t, 'SELECT') AND has_table_privilege('rme_app', t, 'INSERT') AND has_table_privilege('rme_app', t, 'UPDATE')) THEN
            RAISE EXCEPTION 'rme_app tidak punya SELECT/INSERT/UPDATE pada %', t;
        END IF;
    END LOOP;
    FOREACH t IN ARRAY ARRAY['retur_obat_ranap_baris', 'retur_obat_ranap_terima'] LOOP
        IF NOT (has_table_privilege('rme_app', t, 'SELECT') AND has_table_privilege('rme_app', t, 'INSERT')) THEN
            RAISE EXCEPTION 'rme_app tidak punya SELECT/INSERT pada %', t;
        END IF;
    END LOOP;
    FOREACH t IN ARRAY ARRAY['retur_obat_ranap', 'retur_obat_ranap_kunci', 'retur_obat_ranap_baris', 'retur_obat_ranap_terima'] LOOP
        IF has_table_privilege('rme_app', t, 'DELETE') OR has_table_privilege('rme_app', t, 'TRUNCATE') THEN
            RAISE EXCEPTION 'rme_app memiliki DELETE/TRUNCATE pada %', t;
        END IF;
    END LOOP;
    PERFORM retur_obat_ranap_kunci_ambil('pkm-mantangai', 'R-PERAN1/O1');
    INSERT INTO retur_obat_ranap (facility_id, rawat_id, permintaan_id, kunci_serah, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh, diajukan_peran)
    VALUES ('pkm-mantangai', 'R-PERAN1', 'O1', 'R-PERAN1/O1', 'LAINNYA', 'uji peran retur', 'u-peran-1', 'Perawat Peran', 'perawat');
    SELECT id INTO n FROM retur_obat_ranap WHERE rawat_id = 'R-PERAN1';
    INSERT INTO retur_obat_ranap_baris (retur_id, kfa_kode, nama, jumlah) VALUES (n, 'K-PERAN', 'Obat Peran', 1);
    BEGIN
        UPDATE retur_obat_ranap_baris SET jumlah = 2 WHERE retur_id = n;
        RAISE EXCEPTION 'rme_app berhasil mengubah baris pengajuan retur';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        DELETE FROM retur_obat_ranap_baris WHERE retur_id = n;
        RAISE EXCEPTION 'DELETE retur_obat_ranap_baris seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        DELETE FROM retur_obat_ranap WHERE rawat_id = 'R-PERAN1';
        RAISE EXCEPTION 'DELETE retur_obat_ranap seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        UPDATE retur_obat_ranap SET status = 'DITOLAK', diputus_oleh_id = 'u-peran-1', diputus_oleh = 'Sendiri', diputus_peran = 'apoteker_unit',
               catatan_putus = 'menolak sendiri' WHERE rawat_id = 'R-PERAN1';
        RAISE EXCEPTION 'rme_app berhasil menolak retur oleh akun pengaju sendiri';
    EXCEPTION WHEN check_violation THEN NULL; END;
    UPDATE retur_obat_ranap SET status = 'DITOLAK', diputus_oleh_id = 'u-peran-2', diputus_oleh = 'Apoteker', diputus_peran = 'apoteker_unit',
           catatan_putus = 'obat tidak dibawa' WHERE rawat_id = 'R-PERAN1';
    BEGIN
        UPDATE retur_obat_ranap SET status = 'BATAL', diputus_oleh_id = 'u-peran-1', diputus_oleh = 'Perawat', diputus_peran = 'perawat' WHERE rawat_id = 'R-PERAN1';
        RAISE EXCEPTION 'rme_app berhasil mengubah retur yang sudah DITOLAK';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    IF NOT has_table_privilege('rme_app', 'sesi', 'DELETE') THEN RAISE EXCEPTION 'rme_app tidak boleh DELETE sesi'; END IF;
    IF NOT has_table_privilege('rme_app', 'user_recovery_codes', 'DELETE') THEN RAISE EXCEPTION 'rme_app tidak boleh DELETE user_recovery_codes'; END IF;

    -- percobaan_gagal: DELETE langsung ditolak, pembersihan hanya lewat fungsi (baris kedaluwarsa lebih dari satu jam).
    BEGIN
        DELETE FROM percobaan_gagal;
        RAISE EXCEPTION 'DELETE percobaan_gagal seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    INSERT INTO percobaan_gagal (jenis, kunci_hash, jumlah, sampai, diubah_at)
    VALUES ('totp', repeat('a', 64), 5, now() - interval '30 minutes', now() - interval '45 minutes'),
           ('totp', repeat('b', 64), 5, now() - interval '3 hours', now() - interval '4 hours');
    PERFORM percobaan_gagal_bersihkan(now());
    IF EXISTS (SELECT 1 FROM percobaan_gagal WHERE kunci_hash = repeat('b', 64)) THEN RAISE EXCEPTION 'baris kedaluwarsa tidak dibersihkan'; END IF;
    IF NOT EXISTS (SELECT 1 FROM percobaan_gagal WHERE kunci_hash = repeat('a', 64)) THEN RAISE EXCEPTION 'blokir yang baru lewat 30 menit ikut terhapus'; END IF;

    -- Menulis kunjungan tetap bisa (termasuk pemeriksaan FK dan sequence).
    INSERT INTO patients (id, no_rm, nik, nama, jk) VALUES ('P-PERAN1', 'RM-PERAN1', '9999000000009981', 'Pasien Peran', 'P');
    INSERT INTO encounters (id, visited_at, facility_id, patient_id, tanggal, poli_kode, penjamin, jenis, nomor_antrean, status)
    VALUES ('V-PERAN1', now(), 'pkm-mantangai', 'P-PERAN1', current_date, 'UMUM', 'UMUM', 'Sakit', 'A-001', 'MENUNGGU');
    UPDATE encounters SET status = 'BATAL' WHERE id = 'V-PERAN1';
    BEGIN
        DELETE FROM encounters WHERE id = 'V-PERAN1';
        RAISE EXCEPTION 'DELETE encounters seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        DELETE FROM audit_logs;
        RAISE EXCEPTION 'DELETE audit_logs seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    -- Housekeeping: partisi baru dibuat lewat fungsi SECURITY DEFINER, dimiliki pemilik, dan langsung dapat dipakai rme_app.
    IF ensure_encounter_partitions(14) <= 0 THEN RAISE EXCEPTION 'ensure_encounter_partitions tidak membuat partisi baru'; END IF;
    IF ensure_audit_partitions(14) <= 0 THEN RAISE EXCEPTION 'ensure_audit_partitions tidak membuat partisi baru'; END IF;
    IF ensure_outbox_partitions(14) <= 0 THEN RAISE EXCEPTION 'ensure_outbox_partitions tidak membuat partisi baru'; END IF;
    FOREACH t IN ARRAY ARRAY['encounters', 'audit_logs', 'outbox_jobs'] LOOP
        nama := format('%s_%s', t, to_char((date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '14 months')::date, 'YYYY_MM'));
        IF to_regclass(nama) IS NULL THEN RAISE EXCEPTION 'partisi % tidak ada', nama; END IF;
        SELECT pg_get_userbyid(relowner) INTO pemilik FROM pg_class WHERE oid = to_regclass(nama);
        IF pemilik <> 'rme_pemilik' THEN RAISE EXCEPTION 'partisi % dimiliki %, seharusnya rme_pemilik', nama, pemilik; END IF;
        IF NOT has_table_privilege('rme_app', nama, 'SELECT') OR NOT has_table_privilege('rme_app', nama, 'INSERT') THEN
            RAISE EXCEPTION 'partisi baru % tidak memberi SELECT/INSERT ke rme_app (DEFAULT PRIVILEGES gagal)', nama;
        END IF;
        IF has_table_privilege('rme_app', nama, 'DELETE') THEN RAISE EXCEPTION 'partisi baru % memberi DELETE ke rme_app', nama; END IF;
    END LOOP;
    IF has_table_privilege('rme_app', format('audit_logs_%s', to_char((date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '14 months')::date, 'YYYY_MM')), 'UPDATE') THEN
        RAISE EXCEPTION 'partisi audit baru memberi UPDATE ke rme_app';
    END IF;
    IF has_table_privilege('rme_app', format('audit_logs_%s', to_char((date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '14 months')::date, 'YYYY_MM')), 'DELETE')
       OR has_table_privilege('rme_app', format('audit_logs_%s', to_char((date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '14 months')::date, 'YYYY_MM')), 'TRUNCATE') THEN
        RAISE EXCEPTION 'partisi audit baru memberi DELETE/TRUNCATE ke rme_app';
    END IF;
    -- Fungsi partisi: argumen dibatasi, EXECUTE bukan untuk PUBLIC/rme_cadangan, fungsi pengelola hak bukan untuk rme_app.
    FOREACH t IN ARRAY ARRAY['ensure_audit_partitions(integer)', 'ensure_encounter_partitions(integer)', 'ensure_outbox_partitions(integer)'] LOOP
        BEGIN
            EXECUTE format('SELECT %s', replace(t, '(integer)', '(25)'));
            RAISE EXCEPTION '% menerima bulan_depan=25', t;
        EXCEPTION WHEN raise_exception THEN
            IF SQLERRM NOT LIKE 'bulan_depan harus 0..24%' THEN RAISE; END IF;
        END;
        IF NOT has_function_privilege('rme_app', t, 'EXECUTE') THEN RAISE EXCEPTION 'rme_app tidak boleh EXECUTE %', t; END IF;
        IF has_function_privilege('rme_cadangan', t, 'EXECUTE') THEN RAISE EXCEPTION 'rme_cadangan boleh EXECUTE %', t; END IF;
    END LOOP;
    IF has_function_privilege('rme_app', 'rme_terapkan_hak()', 'EXECUTE') THEN RAISE EXCEPTION 'rme_app boleh EXECUTE rme_terapkan_hak'; END IF;
    -- Riwayat migrasi hanya dibaca.
    IF NOT has_table_privilege('rme_app', 'goose_db_version', 'SELECT') THEN RAISE EXCEPTION 'rme_app tidak boleh SELECT goose_db_version'; END IF;
    IF has_table_privilege('rme_app', 'goose_db_version', 'INSERT') OR has_table_privilege('rme_app', 'goose_db_version', 'UPDATE')
       OR has_table_privilege('rme_app', 'goose_db_version', 'DELETE') THEN
        RAISE EXCEPTION 'rme_app boleh menulis goose_db_version';
    END IF;
    -- Kunjungan di bulan partisi baru masuk ke partisi itu, bukan default.
    INSERT INTO encounters (id, visited_at, facility_id, patient_id, tanggal, poli_kode, penjamin, jenis, nomor_antrean, status)
    VALUES ('V-PERAN2', date_trunc('month', now()) + interval '14 months' + interval '2 days', 'pkm-mantangai', 'P-PERAN1',
            current_date, 'UMUM', 'UMUM', 'Sakit', 'A-002', 'MENUNGGU');
    SELECT count(*) INTO n FROM ONLY encounters_default WHERE id = 'V-PERAN2';
    IF n <> 0 THEN RAISE EXCEPTION 'kunjungan bulan baru masuk partisi default'; END IF;
END
$$;

ROLLBACK;

-- rme_cadangan: baca semua, tidak bisa menulis, boleh membuat database uji pulih.
SELECT (rolsuper OR NOT rolcreatedb OR rolcreaterole) AS salah FROM pg_roles WHERE rolname = 'rme_cadangan' \gset
\if :salah
  \echo 'atribut rme_cadangan salah'
  SELECT 1/0;
\endif
SELECT (pg_has_role('rme_cadangan', 'pg_read_all_data', 'MEMBER') AND NOT has_table_privilege('rme_cadangan', 'audit_logs', 'INSERT')
        AND NOT pg_has_role('rme_cadangan', 'pg_write_all_data', 'MEMBER')) AS benar \gset
\if :benar
  \echo 'uji peran: lulus'
\else
  \echo 'hak rme_cadangan salah'
  SELECT 1/0;
\endif
