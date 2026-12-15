-- +goose Up
-- e-Posyandu tahap 3 (PRD 12.6, AGENTS 11.7): kader mencatat hasil kunjungan rumah untuk daftar tindak lanjut
-- generik (mis. ingatkan ke Pustu/Puskesmas, ajak ke Posyandu). Tanpa diagnosis; tidak dapat diubah atau dihapus.
CREATE TABLE posyandu_kunjungan_rumah (
    id                 text        PRIMARY KEY,
    client_mutation_id text        NOT NULL UNIQUE,
    facility_id        text        NOT NULL REFERENCES facilities (id),
    posyandu_id        text        NOT NULL,
    patient_id         text        NOT NULL REFERENCES patients (id),
    kode               text        NOT NULL,
    hasil              text        NOT NULL,
    visited_at         timestamptz NOT NULL,
    isi                jsonb       NOT NULL,
    oleh               text        NOT NULL
);
CREATE INDEX posyandu_kunjungan_rumah_waktu ON posyandu_kunjungan_rumah (facility_id, visited_at);

CREATE TRIGGER posyandu_kunjungan_rumah_tetap BEFORE UPDATE OR DELETE ON posyandu_kunjungan_rumah FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER posyandu_kunjungan_rumah_tanpa_truncate BEFORE TRUNCATE ON posyandu_kunjungan_rumah FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS posyandu_kunjungan_rumah;
