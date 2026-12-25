-- +goose Up
-- Hak peran aplikasi (rme_app) yang bukan superuser dan bukan pemilik tabel. Aditif dan aman dijalankan ulang.
-- Tanpa peran rme_app (pengembangan lokal, CI awal) hanya pencabutan hak PUBLIC yang berlaku; migrasi tidak gagal.
-- Lihat docs/catatan-peran-database.md.

-- Fungsi pembuat partisi dijalankan dengan hak pemiliknya (SECURITY DEFINER) agar rme_app tidak perlu hak CREATE
-- pada skema. search_path dikunci supaya tidak dapat dibelokkan. Partisi baru dimiliki pemilik dan menerima hak
-- rme_app lewat DEFAULT PRIVILEGES di bawah. Argumen dibatasi 0..24 bulan: aplikasi yang diretas tidak dapat
-- membuat partisi tanpa batas. EXECUTE hanya untuk pemilik dan rme_app (dikunci di rme_terapkan_hak()).
-- Isi fungsi sama dengan migrasi 00001/00003/00020 ditambah batas argumen, SECURITY DEFINER, dan (audit_logs) pencabutan UPDATE.
-- CREATE OR REPLACE: idempoten, jadi aman bila 00041 dijalankan ulang (goose out-of-order).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ensure_audit_partitions(bulan_depan integer DEFAULT 3) RETURNS integer LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
    i      integer;
    awal   date;
    akhir  date;
    nama   text;
    dibuat integer := 0;
BEGIN
    IF bulan_depan IS NULL OR bulan_depan < 0 OR bulan_depan > 24 THEN
        RAISE EXCEPTION 'bulan_depan harus 0..24, bukan %', bulan_depan;
    END IF;
    FOR i IN 0..bulan_depan LOOP
        awal  := (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + make_interval(months => i))::date;
        akhir := (awal + interval '1 month')::date;
        nama  := format('audit_logs_%s', to_char(awal, 'YYYY_MM'));
        IF to_regclass(nama) IS NULL THEN
            EXECUTE format('CREATE TABLE %I PARTITION OF audit_logs FOR VALUES FROM (%L) TO (%L)',
                nama, (awal::timestamp AT TIME ZONE 'Asia/Jakarta'), (akhir::timestamp AT TIME ZONE 'Asia/Jakarta'));
            -- ACL tabel induk tidak diturunkan ke partisi, sedangkan DEFAULT PRIVILEGES memberi UPDATE ke setiap tabel baru.
            -- Tabel ini append-only: cabut UPDATE (dan DELETE, TRUNCATE) dari rme_app pada partisi yang baru dibuat.
            IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
                EXECUTE format('REVOKE UPDATE, DELETE, TRUNCATE ON %I FROM rme_app', nama);
            END IF;
            dibuat := dibuat + 1;
        END IF;
    END LOOP;
    RETURN dibuat;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ensure_encounter_partitions(bulan_depan integer DEFAULT 3) RETURNS integer LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
    i      integer;
    awal   date;
    akhir  date;
    nama   text;
    dibuat integer := 0;
BEGIN
    IF bulan_depan IS NULL OR bulan_depan < 0 OR bulan_depan > 24 THEN
        RAISE EXCEPTION 'bulan_depan harus 0..24, bukan %', bulan_depan;
    END IF;
    FOR i IN 0..bulan_depan LOOP
        awal  := (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + make_interval(months => i))::date;
        akhir := (awal + interval '1 month')::date;
        nama  := format('encounters_%s', to_char(awal, 'YYYY_MM'));
        IF to_regclass(nama) IS NULL THEN
            EXECUTE format('CREATE TABLE %I PARTITION OF encounters FOR VALUES FROM (%L) TO (%L)',
                nama, (awal::timestamp AT TIME ZONE 'Asia/Jakarta'), (akhir::timestamp AT TIME ZONE 'Asia/Jakarta'));
            dibuat := dibuat + 1;
        END IF;
    END LOOP;
    RETURN dibuat;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ensure_outbox_partitions(bulan_depan integer DEFAULT 3) RETURNS integer LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
    i      integer;
    awal   date;
    akhir  date;
    nama   text;
    dibuat integer := 0;
BEGIN
    IF bulan_depan IS NULL OR bulan_depan < 0 OR bulan_depan > 24 THEN
        RAISE EXCEPTION 'bulan_depan harus 0..24, bukan %', bulan_depan;
    END IF;
    FOR i IN 0..bulan_depan LOOP
        awal  := (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + make_interval(months => i))::date;
        akhir := (awal + interval '1 month')::date;
        nama  := format('outbox_jobs_%s', to_char(awal, 'YYYY_MM'));
        IF to_regclass(nama) IS NULL THEN
            EXECUTE format('CREATE TABLE %I PARTITION OF outbox_jobs FOR VALUES FROM (%L) TO (%L)',
                nama, (awal::timestamp AT TIME ZONE 'Asia/Jakarta'), (akhir::timestamp AT TIME ZONE 'Asia/Jakarta'));
            dibuat := dibuat + 1;
        END IF;
    END LOOP;
    RETURN dibuat;
END;
$$;
-- +goose StatementEnd

-- Satu sumber kebenaran hak rme_app. Dipanggil di sini dan oleh deploy/migrasi-peran-database.sh (server lama).
-- Dijalankan oleh pemilik tabel (rme_pemilik); hak lama dicabut dulu sehingga hasilnya selalu sama.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION rme_terapkan_hak() RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    t text;
    f regprocedure;
BEGIN
    -- Pembuat partisi (SECURITY DEFINER): tidak boleh dipanggil PUBLIC (termasuk rme_cadangan). Dijalankan sebelum
    -- cek rme_app agar berlaku juga tanpa peran itu.
    FOR f IN SELECT p.oid::regprocedure FROM pg_proc p WHERE p.pronamespace = 'public'::regnamespace AND p.prosecdef LOOP
        EXECUTE format('REVOKE EXECUTE ON FUNCTION %s FROM PUBLIC', f);
    END LOOP;
    -- PostgreSQL 15+ sudah mencabut CREATE dari PUBLIC pada skema public untuk database baru; volume hasil pg_upgrade
    -- dari versi lama tidak. Dicabut eksplisit (hanya bila pemanggil pemilik skema atau superuser; selain itu REVOKE tidak berefek).
    IF pg_has_role(current_user, (SELECT nspowner FROM pg_namespace WHERE nspname = 'public'), 'USAGE') THEN
        REVOKE CREATE ON SCHEMA public FROM PUBLIC;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
        RAISE NOTICE 'peran rme_app tidak ada; hak tidak diberikan';
        RETURN;
    END IF;
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO rme_app', current_database());
    REVOKE ALL ON SCHEMA public FROM rme_app;
    GRANT USAGE ON SCHEMA public TO rme_app;
    REVOKE ALL ON ALL TABLES IN SCHEMA public FROM rme_app;
    REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM rme_app;
    GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA public TO rme_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO rme_app;
    GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO rme_app;
    -- Fungsi pengelola hak ini bukan untuk aplikasi (GRANT di atas ikut memberinya).
    REVOKE EXECUTE ON FUNCTION rme_terapkan_hak() FROM rme_app;
    -- Riwayat migrasi hanya dibaca aplikasi: baris versi palsu dapat membuat migrasi keamanan dilewati.
    IF to_regclass('goose_db_version') IS NOT NULL THEN
        REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON goose_db_version FROM rme_app;
        IF pg_get_serial_sequence('goose_db_version', 'id') IS NOT NULL THEN
            EXECUTE format('REVOKE ALL ON SEQUENCE %s FROM rme_app', pg_get_serial_sequence('goose_db_version', 'id'));
        END IF;
    END IF;
    -- Tabel yang secara desain tidak pernah di-UPDATE oleh aplikasi (trigger juga menolaknya).
    FOREACH t IN ARRAY ARRAY['audit_logs', 'mutasi_stok', 'penyerahan_obat'] LOOP
        IF to_regclass(t) IS NOT NULL THEN
            EXECUTE format('REVOKE UPDATE ON %I FROM rme_app', t);
        END IF;
    END LOOP;
    IF to_regclass('audit_logs') IS NOT NULL THEN
        FOR t IN SELECT relid::regclass::text FROM pg_partition_tree('audit_logs') LOOP
            EXECUTE format('REVOKE UPDATE ON %s FROM rme_app', t);
        END LOOP;
    END IF;
    -- DELETE hanya untuk tabel ephemeral yang memang dihapus aplikasi (db/queries: sesi.sql, akun.sql, housekeeping.sql).
    FOREACH t IN ARRAY ARRAY['sesi', 'user_recovery_codes'] LOOP
        IF to_regclass(t) IS NOT NULL THEN
            EXECUTE format('GRANT DELETE ON %I TO rme_app', t);
        END IF;
    END LOOP;
    -- Tabel, partisi, dan sequence baru yang dibuat peran ini otomatis memberi hak yang sama.
    EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT SELECT, INSERT, UPDATE ON TABLES TO rme_app', current_user);
    EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO rme_app', current_user);
END;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION rme_terapkan_hak() FROM PUBLIC;

SELECT rme_terapkan_hak();

-- +goose Down
-- Down tidak mengembalikan isi fungsi partisi ke versi lama (batas argumen dan pencabutan UPDATE tetap); hanya
-- mengembalikan SECURITY INVOKER dan hak default.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
        EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public REVOKE ALL ON TABLES FROM rme_app', current_user);
        EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public REVOKE ALL ON SEQUENCES FROM rme_app', current_user);
    END IF;
END
$$;
-- +goose StatementEnd

DROP FUNCTION IF EXISTS rme_terapkan_hak();

-- +goose StatementBegin
DO $$
DECLARE
    f text;
BEGIN
    FOREACH f IN ARRAY ARRAY['ensure_audit_partitions(integer)', 'ensure_encounter_partitions(integer)', 'ensure_outbox_partitions(integer)'] LOOP
        IF to_regprocedure(f) IS NOT NULL THEN
            EXECUTE format('ALTER FUNCTION %s SECURITY INVOKER RESET search_path', f);
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd
