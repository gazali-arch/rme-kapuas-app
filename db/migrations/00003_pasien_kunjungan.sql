-- +goose Up
-- Pasien dan kunjungan (encounters) dari Loket. encounters berpartisi bulanan menurut visited_at (AGENTS: PRIMARY KEY
-- menyertakan kolom partisi; setiap query wajib memakai filter tanggal). Pembatalan memakai status, bukan penghapusan:
-- DELETE dan TRUNCATE ditolak pada kedua tabel.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE patients (
    id             text PRIMARY KEY,
    no_rm          text NOT NULL UNIQUE,
    nik            text CHECK (nik IS NULL OR nik ~ '^[0-9]{16}$'),
    nama           text NOT NULL CHECK (length(trim(nama)) > 0),
    jk             text CHECK (jk IN ('L', 'P')),
    tempat_lahir   text,
    tgl_lahir      date,
    umur_perkiraan integer CHECK (umur_perkiraan IS NULL OR umur_perkiraan BETWEEN 0 AND 130),
    alamat         text,
    desa           text,
    telepon        text,
    wa_opt_in      boolean NOT NULL DEFAULT false,
    no_bpjs        text,
    status_bpjs    text NOT NULL DEFAULT '-' CHECK (status_bpjs IN ('AKTIF', 'NONAKTIF', '-')),
    darurat        boolean NOT NULL DEFAULT false,
    verifikasi     text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX patients_nik_unik ON patients (nik) WHERE nik IS NOT NULL;
CREATE INDEX patients_nama_trgm ON patients USING gin (lower(nama) gin_trgm_ops);

CREATE TABLE encounters (
    id            text NOT NULL,
    visited_at    timestamptz NOT NULL,
    facility_id   text NOT NULL REFERENCES facilities (id),
    patient_id    text NOT NULL REFERENCES patients (id),
    tanggal       date NOT NULL,
    poli_kode     text NOT NULL,
    nakes         text,
    penjamin      text NOT NULL CHECK (penjamin IN ('UMUM', 'BPJS')),
    jenis         text NOT NULL CHECK (jenis IN ('Sakit', 'Sehat', 'CKG', 'Lainnya')),
    nomor_antrean text NOT NULL,
    status        text NOT NULL CHECK (status IN ('MENUNGGU', 'DIPANGGIL', 'DIPERIKSA', 'SELESAI', 'BATAL')),
    prioritas     text NOT NULL DEFAULT '' CHECK (prioritas IN ('', 'MERAH')),
    pembayaran    jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id, visited_at)
) PARTITION BY RANGE (visited_at);
CREATE TABLE encounters_default PARTITION OF encounters DEFAULT;
CREATE INDEX encounters_fasilitas_tanggal ON encounters (facility_id, tanggal);
CREATE INDEX encounters_pasien ON encounters (patient_id, visited_at);

-- +goose StatementBegin
CREATE FUNCTION tolak_hapus() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% tidak dapat dihapus (%); batalkan dengan status', TG_TABLE_NAME, TG_OP USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER patients_tanpa_hapus BEFORE DELETE ON patients FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER patients_tanpa_truncate BEFORE TRUNCATE ON patients FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER encounters_tanpa_hapus BEFORE DELETE ON encounters FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER encounters_tanpa_truncate BEFORE TRUNCATE ON encounters FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Membuat partisi encounters bulan ini sampai n bulan ke depan (WIB). Mengembalikan jumlah partisi baru.
-- +goose StatementBegin
CREATE FUNCTION ensure_encounter_partitions(bulan_depan integer DEFAULT 3) RETURNS integer LANGUAGE plpgsql AS $$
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

SELECT ensure_encounter_partitions(3);

-- +goose Down
DROP TABLE IF EXISTS encounters CASCADE;
DROP FUNCTION IF EXISTS ensure_encounter_partitions(integer);
DROP TABLE IF EXISTS patients;
DROP FUNCTION IF EXISTS tolak_hapus();
