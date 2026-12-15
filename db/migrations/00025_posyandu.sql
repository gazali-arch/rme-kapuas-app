-- +goose Up
-- e-Posyandu tahap 1 (PRD 3.3): kader dicatat per Posyandu, dan hasil kegiatan Posyandu (penimbangan dan pengukuran
-- balita, ibu hamil, remaja, lansia) disimpan per sasaran. Catatan tidak dapat diubah atau dihapus (AGENTS 3.3);
-- client_mutation_id unik mencegah catatan ganda saat formulir terkirim ulang atau sinkronisasi offline (AGENTS 7.3).
ALTER TABLE user_roles ADD COLUMN posyandu_id text NOT NULL DEFAULT '';

CREATE TABLE posyandu_catatan (
    id                 text        PRIMARY KEY,
    client_mutation_id text        NOT NULL UNIQUE,
    facility_id        text        NOT NULL REFERENCES facilities (id),
    posyandu_id        text        NOT NULL,
    patient_id         text        NOT NULL REFERENCES patients (id),
    kelompok           text        NOT NULL CHECK (kelompok IN ('BALITA', 'BUMIL', 'REMAJA', 'LANSIA')),
    visited_at         timestamptz NOT NULL,
    isi                jsonb       NOT NULL,
    oleh               text        NOT NULL
);
CREATE INDEX posyandu_catatan_waktu ON posyandu_catatan (facility_id, visited_at);
CREATE INDEX posyandu_catatan_pasien ON posyandu_catatan (patient_id, visited_at);

CREATE TRIGGER posyandu_catatan_tetap BEFORE UPDATE OR DELETE ON posyandu_catatan FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER posyandu_catatan_tanpa_truncate BEFORE TRUNCATE ON posyandu_catatan FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS posyandu_catatan;
ALTER TABLE user_roles DROP COLUMN IF EXISTS posyandu_id;
