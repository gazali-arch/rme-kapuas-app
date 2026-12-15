-- +goose Up
-- Idempoten (IF NOT EXISTS) karena migrasi ini sempat bernomor 00028 dan 00029 sebelum dipindah ke 00031.
-- Labkesda tahap 1 (PRD 3.5): rujukan spesimen dari laboratorium Puskesmas ke Labkesda Kabupaten dengan pelacakan status
-- DIKIRIM, DITERIMA, DIPERIKSA, SELESAI (atau DITOLAK). Spesimen memuat data minimum pasien (nama tersamar, jenis kelamin, umur).
INSERT INTO facilities (id, nama, jenis, kecamatan, alamat)
VALUES ('labkesda-kapuas', 'Labkesda Kabupaten Kapuas', 'LABKESDA', 'Selat', 'Kabupaten Kapuas, Kalimantan Tengah')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS spesimen (
    kode         text        PRIMARY KEY,
    tahun        integer     NOT NULL,
    urut         integer     NOT NULL CHECK (urut >= 1),
    unit_asal    text        NOT NULL REFERENCES facilities (id),
    encounter_id text        NOT NULL,
    dibuat_at    timestamptz NOT NULL,
    status       text        NOT NULL CHECK (status IN ('DIKIRIM', 'DITERIMA', 'DIPERIKSA', 'SELESAI', 'DITOLAK')),
    isi          jsonb       NOT NULL,
    diubah_at    timestamptz NOT NULL,
    UNIQUE (tahun, urut)
);
CREATE INDEX IF NOT EXISTS spesimen_dibuat ON spesimen (dibuat_at);
CREATE INDEX IF NOT EXISTS spesimen_asal ON spesimen (unit_asal, dibuat_at);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION spesimen_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status IN ('SELESAI', 'DITOLAK') THEN
        RAISE EXCEPTION 'spesimen % sudah % dan terkunci', OLD.kode, OLD.status USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS spesimen_kunci ON spesimen;
CREATE TRIGGER spesimen_kunci BEFORE UPDATE ON spesimen FOR EACH ROW EXECUTE FUNCTION spesimen_tolak_ubah();
DROP TRIGGER IF EXISTS spesimen_tanpa_hapus ON spesimen;
CREATE TRIGGER spesimen_tanpa_hapus BEFORE DELETE ON spesimen FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
DROP TRIGGER IF EXISTS spesimen_tanpa_truncate ON spesimen;
CREATE TRIGGER spesimen_tanpa_truncate BEFORE TRUNCATE ON spesimen FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS spesimen;
DROP FUNCTION IF EXISTS spesimen_tolak_ubah();
DELETE FROM facilities WHERE id = 'labkesda-kapuas' AND NOT EXISTS (SELECT 1 FROM user_roles WHERE facility_id = 'labkesda-kapuas');