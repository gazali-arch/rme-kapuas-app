-- +goose Up
-- Triase UGD per kunjungan (PRD 4.C, Postman SATUSEHAT "03 IGD"). Isi (transportasi, rujukan, kondisi tiba, ABCDE,
-- kategori warna) di jsonb; triase ulang menambah riwayat. Tanpa foreign key ke encounters (berpartisi, AGENTS 1).
-- DELETE dan TRUNCATE ditolak (AGENTS 3.3).
CREATE TABLE triase_igd (
    encounter_id text PRIMARY KEY,
    visited_at   timestamptz NOT NULL,
    facility_id  text NOT NULL,
    isi          jsonb NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX triase_igd_waktu ON triase_igd (visited_at);

CREATE TRIGGER triase_igd_tanpa_hapus BEFORE DELETE ON triase_igd FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER triase_igd_tanpa_truncate BEFORE TRUNCATE ON triase_igd FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS triase_igd;
