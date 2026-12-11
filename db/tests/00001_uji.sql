-- Uji perilaku migrasi 00001. Setiap pelanggaran memunculkan galat sehingga CI gagal.
\set ON_ERROR_STOP on

DO $$
DECLARE n integer; tabel text; u1 uuid; u2 uuid; bagian text;
BEGIN
    -- katalog peran lengkap sesuai AGENTS 3.6
    SELECT count(*) INTO n FROM roles;
    IF n <> 16 THEN RAISE EXCEPTION 'jumlah peran = %, seharusnya 16', n; END IF;
    SELECT count(*) INTO n FROM roles WHERE sensitif;
    IF n <> 3 THEN RAISE EXCEPTION 'peran sensitif = %, seharusnya 3 (gfk, dinkes_bidang, superadmin_it)', n; END IF;

    -- partisi: bulan ini sampai 3 bulan ke depan sudah ada; panggilan kedua tidak membuat lagi
    SELECT count(*) INTO n FROM pg_inherits WHERE inhparent = 'audit_logs'::regclass;
    IF n < 5 THEN RAISE EXCEPTION 'partisi audit_logs = % (4 bulan + default), kurang', n; END IF;
    IF ensure_audit_partitions(3) <> 0 THEN RAISE EXCEPTION 'ensure_audit_partitions tidak idempoten'; END IF;

    -- pengguna dan penugasan peran
    INSERT INTO facilities (id, nama, jenis, kemampuan) VALUES ('pkm-uji', 'Puskesmas Uji', 'PUSKESMAS', 'Rawat Inap');
    INSERT INTO users (username, nama_lengkap, password_hash) VALUES ('Admin.Uji', 'Admin Uji', 'argon2id$dummy') RETURNING id INTO u1;
    INSERT INTO users (username, nama_lengkap, password_hash) VALUES ('dokter.uji', 'Dokter Uji', 'argon2id$dummy') RETURNING id INTO u2;

    BEGIN
        INSERT INTO users (username, nama_lengkap, password_hash) VALUES ('admin.uji', 'Ganda', 'x');
        RAISE EXCEPTION 'username ganda (beda huruf besar) seharusnya ditolak';
    EXCEPTION WHEN unique_violation THEN NULL; END;

    BEGIN
        INSERT INTO user_roles (user_id, role_kode, facility_id, assigned_by) VALUES (u1, 'admin_puskesmas', 'pkm-uji', u1);
        RAISE EXCEPTION 'penugasan peran kepada diri sendiri seharusnya ditolak';
    EXCEPTION WHEN check_violation THEN NULL; END;

    INSERT INTO user_roles (user_id, role_kode, facility_id, assigned_by) VALUES (u2, 'dokter', 'pkm-uji', u1);
    BEGIN
        INSERT INTO user_roles (user_id, role_kode, facility_id, assigned_by) VALUES (u2, 'dokter', 'pkm-uji', u1);
        RAISE EXCEPTION 'penugasan peran aktif ganda seharusnya ditolak';
    EXCEPTION WHEN unique_violation THEN NULL; END;
    BEGIN
        INSERT INTO user_roles (user_id, role_kode, facility_id, assigned_by) VALUES (u2, 'peran_palsu', 'pkm-uji', u1);
        RAISE EXCEPTION 'peran di luar katalog seharusnya ditolak';
    EXCEPTION WHEN foreign_key_violation THEN NULL; END;

    -- audit_logs: masuk ke partisi bulan ini, bukan partisi bawaan
    INSERT INTO audit_logs (user_id, facility_id, active_role, action, target) VALUES (u2, 'pkm-uji', 'dokter', 'CREATE', 'uji');
    SELECT tableoid::regclass::text INTO bagian FROM audit_logs WHERE action = 'CREATE' AND target = 'uji';
    IF bagian = 'audit_logs_default' THEN RAISE EXCEPTION 'baris audit masuk partisi bawaan'; END IF;
    IF bagian <> format('audit_logs_%s', to_char(now() AT TIME ZONE 'Asia/Jakarta', 'YYYY_MM')) THEN
        RAISE EXCEPTION 'baris audit masuk partisi %', bagian;
    END IF;

    -- audit_logs tidak dapat diubah, dihapus, atau dikosongkan
    BEGIN
        UPDATE audit_logs SET action = 'UBAH' WHERE target = 'uji';
        RAISE EXCEPTION 'UPDATE audit_logs seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        DELETE FROM audit_logs WHERE target = 'uji';
        RAISE EXCEPTION 'DELETE audit_logs seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        TRUNCATE audit_logs;
        RAISE EXCEPTION 'TRUNCATE audit_logs seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    SELECT count(*) INTO n FROM audit_logs WHERE target = 'uji';
    IF n <> 1 THEN RAISE EXCEPTION 'baris audit hilang atau berganda: %', n; END IF;
END
$$;
