-- +goose Up
-- e-Posyandu: rekap mingguan kunjungan rumah dari kader ke Pustu (Pedoman Kerja Pustu 2024 hlm. 378-380). Hanya angka
-- agregat tanpa identitas. Kiriman ulang untuk minggu yang sama menjadi baris baru; tidak dapat diubah atau dihapus.
CREATE TABLE posyandu_rekap_mingguan (
    id                 text        PRIMARY KEY,
    client_mutation_id text        NOT NULL UNIQUE,
    facility_id        text        NOT NULL REFERENCES facilities (id),
    posyandu_id        text        NOT NULL,
    minggu             date        NOT NULL,
    submitted_at       timestamptz NOT NULL,
    isi                jsonb       NOT NULL,
    oleh               text        NOT NULL
);
CREATE INDEX posyandu_rekap_mingguan_waktu ON posyandu_rekap_mingguan (facility_id, submitted_at);

CREATE TRIGGER posyandu_rekap_mingguan_tetap BEFORE UPDATE OR DELETE ON posyandu_rekap_mingguan FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER posyandu_rekap_mingguan_tanpa_truncate BEFORE TRUNCATE ON posyandu_rekap_mingguan FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS posyandu_rekap_mingguan;
