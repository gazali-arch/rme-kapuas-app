-- +goose Up
-- P1 Perencanaan Puskesmas (Juknis ILP Klaster 1 Manajemen): identifikasi dan prioritas masalah, akar penyebab,
-- matriks pemecahan, dan RUK per Puskesmas per tahun rencana. Setiap perubahan adalah revisi baru (AGENTS 11.9:
-- tabel revisi append-only, revisi lama tidak ditimpa). Isi hanya agregat, tanpa identitas pasien (AGENTS 8.3).
CREATE TABLE rencana_puskesmas_revisi (
    facility_id text        NOT NULL REFERENCES facilities (id),
    tahun       integer     NOT NULL CHECK (tahun BETWEEN 2000 AND 2100),
    versi       integer     NOT NULL CHECK (versi >= 1),
    status      text        NOT NULL CHECK (status IN ('DRAF', 'DITETAPKAN')),
    isi         jsonb       NOT NULL,
    oleh        text        NOT NULL,
    dibuat_at   timestamptz NOT NULL,
    PRIMARY KEY (facility_id, tahun, versi)
);

-- +goose StatementBegin
CREATE FUNCTION rencana_revisi_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'revisi perencanaan % % versi % tidak dapat diubah; simpan sebagai revisi baru',
        OLD.facility_id, OLD.tahun, OLD.versi USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER rencana_revisi_kunci BEFORE UPDATE ON rencana_puskesmas_revisi FOR EACH ROW EXECUTE FUNCTION rencana_revisi_tolak_ubah();
CREATE TRIGGER rencana_revisi_tanpa_hapus BEFORE DELETE ON rencana_puskesmas_revisi FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER rencana_revisi_tanpa_truncate BEFORE TRUNCATE ON rencana_puskesmas_revisi FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS rencana_puskesmas_revisi;
DROP FUNCTION IF EXISTS rencana_revisi_tolak_ubah();
