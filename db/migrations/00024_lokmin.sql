-- +goose Up
-- P2 Lokakarya Mini (Juknis ILP Klaster 1): notulen per Puskesmas. Setiap perubahan adalah revisi baru (AGENTS 11.9);
-- revisi lama tidak dapat diubah atau dihapus. Isi hanya data manajemen, tanpa identitas pasien (AGENTS 8.3).
CREATE TABLE lokmin_revisi (
    facility_id text        NOT NULL REFERENCES facilities (id),
    id          text        NOT NULL,
    versi       integer     NOT NULL CHECK (versi >= 1),
    status      text        NOT NULL CHECK (status IN ('DRAF', 'DITETAPKAN')),
    waktu       timestamptz NOT NULL, -- tanggal dan jam pelaksanaan lokakarya
    isi         jsonb       NOT NULL,
    oleh        text        NOT NULL,
    dibuat_at   timestamptz NOT NULL,
    PRIMARY KEY (facility_id, id, versi)
);
CREATE INDEX lokmin_revisi_waktu ON lokmin_revisi (facility_id, waktu);

-- +goose StatementBegin
CREATE FUNCTION lokmin_revisi_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'revisi notulen % % versi % tidak dapat diubah; simpan sebagai revisi baru',
        OLD.facility_id, OLD.id, OLD.versi USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER lokmin_revisi_kunci BEFORE UPDATE ON lokmin_revisi FOR EACH ROW EXECUTE FUNCTION lokmin_revisi_tolak_ubah();
CREATE TRIGGER lokmin_revisi_tanpa_hapus BEFORE DELETE ON lokmin_revisi FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER lokmin_revisi_tanpa_truncate BEFORE TRUNCATE ON lokmin_revisi FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS lokmin_revisi;
DROP FUNCTION IF EXISTS lokmin_revisi_tolak_ubah();
