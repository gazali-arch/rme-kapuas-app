-- +goose Up
-- Hak peran aplikasi (rme_app) yang bukan superuser dan bukan pemilik tabel. Aditif dan aman dijalankan ulang.
-- Tanpa peran rme_app (pengembangan lokal, CI awal) migrasi ini tidak berbuat apa-apa dan tidak gagal.
-- Lihat docs/catatan-peran-database.md.

-- Fungsi pembuat partisi dijalankan dengan hak pemiliknya (SECURITY DEFINER) agar rme_app tidak perlu hak CREATE
-- pada skema. search_path dikunci supaya tidak dapat dibelokkan. Partisi baru dimiliki pemilik dan menerima hak
-- rme_app lewat DEFAULT PRIVILEGES di bawah.
-- +goose StatementBegin
DO $$
DECLARE
    f text;
BEGIN
    FOREACH f IN ARRAY ARRAY['ensure_audit_partitions(integer)', 'ensure_encounter_partitions(integer)', 'ensure_outbox_partitions(integer)'] LOOP
        IF to_regprocedure(f) IS NOT NULL THEN
            EXECUTE format('ALTER FUNCTION %s SECURITY DEFINER SET search_path = public, pg_temp', f);
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- Satu sumber kebenaran hak rme_app. Dipanggil di sini dan oleh deploy/migrasi-peran-database.sh (server lama).
-- Dijalankan oleh pemilik tabel (rme_pemilik); hak lama dicabut dulu sehingga hasilnya selalu sama.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION rme_terapkan_hak() RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    t text;
BEGIN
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
