-- +goose Up
-- Fondasi Fase 0 (PRD Bagian 7, AGENTS Bagian 2, 3, 7): fasilitas, katalog peran, pengguna, penugasan peran,
-- dan audit_logs berpartisi bulanan yang tidak dapat diubah. Data pasien belum ada pada migrasi ini.

CREATE TABLE facilities (
    id            text PRIMARY KEY,
    kode          text UNIQUE,
    nama          text NOT NULL,
    jenis         text NOT NULL CHECK (jenis IN ('PUSKESMAS', 'PUSTU', 'DINKES', 'GFK', 'LABKESDA')),
    kemampuan     text CHECK (kemampuan IN ('Rawat Inap', 'Non Rawat Inap')),
    karakteristik text,
    kecamatan     text,
    alamat        text,
    aktif         boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- Katalog peran dikunci oleh tim IT Dinkes (AGENTS 3.6, Lapis 1). Tidak ada antarmuka untuk mengubahnya.
CREATE TABLE roles (
    kode      text PRIMARY KEY,
    nama      text NOT NULL,
    workspace text NOT NULL CHECK (workspace IN ('rme', 'pustu', 'posyandu', 'gfk', 'labkesda', 'dinkes')),
    sensitif  boolean NOT NULL DEFAULT false
);

INSERT INTO roles (kode, nama, workspace, sensitif) VALUES
    ('loket_kasir', 'Loket dan Kasir', 'rme', false),
    ('dokter', 'Dokter', 'rme', false),
    ('dokter_gigi', 'Dokter Gigi', 'rme', false),
    ('perawat', 'Perawat', 'rme', false),
    ('bidan', 'Bidan', 'rme', false),
    ('apoteker_unit', 'Apoteker Unit', 'rme', false),
    ('lab_analyst', 'Analis Laboratorium', 'rme', false),
    ('pj_klaster', 'Penanggung Jawab Klaster', 'rme', false),
    ('koordinator_program', 'Koordinator Program', 'rme', false),
    ('kapus', 'Kepala Puskesmas', 'rme', false),
    ('admin_puskesmas', 'Admin Puskesmas', 'rme', false),
    ('nakes_pustu', 'Tenaga Kesehatan Pustu', 'pustu', false),
    ('kader_posyandu', 'Kader Posyandu', 'posyandu', false),
    ('gfk', 'Gudang Farmasi Kabupaten', 'gfk', true),
    ('dinkes_bidang', 'Dinas Kesehatan (Bidang)', 'dinkes', true),
    ('superadmin_it', 'Superadmin IT', 'dinkes', true);

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    username      text NOT NULL,
    nama_lengkap  text NOT NULL,
    password_hash text NOT NULL,                 -- Argon2id; tidak pernah menyimpan kata sandi asli
    totp_secret   bytea,                         -- terenkripsi AES-256-GCM oleh aplikasi
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_username_unik ON users (lower(username));

-- Pegawai yang mutasi dinonaktifkan (status inactive), tidak dihapus.
CREATE TABLE user_roles (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES users (id),
    role_kode   text NOT NULL REFERENCES roles (kode),
    facility_id text REFERENCES facilities (id),   -- kosong untuk peran tingkat kabupaten (A-Dinkes, GFK)
    assigned_by uuid NOT NULL REFERENCES users (id),
    assigned_at timestamptz NOT NULL DEFAULT now(),
    revoked_at  timestamptz,
    CONSTRAINT tanpa_penugasan_diri_sendiri CHECK (assigned_by <> user_id)
);
CREATE UNIQUE INDEX user_roles_aktif_unik
    ON user_roles (user_id, role_kode, COALESCE(facility_id, '')) WHERE revoked_at IS NULL;

-- audit_logs: partisi per bulan (WIB). Kunci utama menyertakan kolom partisi.
CREATE SEQUENCE audit_logs_id_seq;
CREATE TABLE audit_logs (
    id          bigint NOT NULL DEFAULT nextval('audit_logs_id_seq'),
    occurred_at timestamptz NOT NULL DEFAULT now(),
    user_id     uuid,
    facility_id text,
    active_role text,
    action      text NOT NULL,
    target      text,
    detail      jsonb,
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);
ALTER SEQUENCE audit_logs_id_seq OWNED BY audit_logs.id;
CREATE TABLE audit_logs_default PARTITION OF audit_logs DEFAULT;
CREATE INDEX audit_logs_user_waktu ON audit_logs (user_id, occurred_at);
CREATE INDEX audit_logs_fasilitas_waktu ON audit_logs (facility_id, occurred_at);

-- +goose StatementBegin
CREATE FUNCTION audit_logs_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs tidak dapat diubah atau dihapus (%)', TG_OP USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER audit_logs_tanpa_ubah_hapus BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_tolak_ubah();
CREATE TRIGGER audit_logs_tanpa_truncate BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_tolak_ubah();

-- Membuat partisi bulan ini sampai n bulan ke depan (WIB). Dipanggil Housekeeping Worker tiap pekan.
-- Mengembalikan jumlah partisi yang baru dibuat.
-- +goose StatementBegin
CREATE FUNCTION ensure_audit_partitions(bulan_depan integer DEFAULT 3) RETURNS integer LANGUAGE plpgsql AS $$
DECLARE
    i      integer;
    awal   date;
    akhir  date;
    nama   text;
    dibuat integer := 0;
BEGIN
    FOR i IN 0..bulan_depan LOOP
        awal  := (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + make_interval(months => i))::date;
        akhir := (awal + interval '1 month')::date;
        nama  := format('audit_logs_%s', to_char(awal, 'YYYY_MM'));
        IF to_regclass(nama) IS NULL THEN
            EXECUTE format('CREATE TABLE %I PARTITION OF audit_logs FOR VALUES FROM (%L) TO (%L)',
                nama, (awal::timestamp AT TIME ZONE 'Asia/Jakarta'), (akhir::timestamp AT TIME ZONE 'Asia/Jakarta'));
            dibuat := dibuat + 1;
        END IF;
    END LOOP;
    RETURN dibuat;
END;
$$;
-- +goose StatementEnd

SELECT ensure_audit_partitions(3);

-- +goose Down
DROP TABLE IF EXISTS audit_logs CASCADE;
DROP FUNCTION IF EXISTS ensure_audit_partitions(integer);
DROP FUNCTION IF EXISTS audit_logs_tolak_ubah();
DROP SEQUENCE IF EXISTS audit_logs_id_seq;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS facilities;
