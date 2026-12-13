-- +goose Up
-- Rawat inap Puskesmas (PRD 4.C): satu baris per episode rawat (Encounter class IMP). Isi klinis (persetujuan,
-- asesmen, penilaian, observasi/EWS, CPPT, pemberian obat, resume pulang) di jsonb; dipecah ke tabel sendiri saat
-- pengiriman SATUSEHAT dibangun. Tanpa foreign key ke encounters karena tabel itu berpartisi (AGENTS 1).
-- Setelah pasien dipulangkan baris terkunci (UPDATE ditolak); DELETE dan TRUNCATE ditolak (AGENTS 3.3).
CREATE TABLE rawat_inap (
    id                text PRIMARY KEY,
    nomor             integer NOT NULL UNIQUE CHECK (nomor > 0),
    facility_id       text NOT NULL,
    patient_id        text NOT NULL,
    asal_encounter_id text NOT NULL UNIQUE,
    masuk_at          timestamptz NOT NULL,
    isi               jsonb NOT NULL,
    pulang            boolean NOT NULL DEFAULT false,
    pulang_at         timestamptz,
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT rawat_inap_pulang_bertanggal CHECK (pulang = (pulang_at IS NOT NULL))
);
CREATE INDEX rawat_inap_unit_masuk ON rawat_inap (facility_id, masuk_at);

-- +goose StatementBegin
CREATE FUNCTION rawat_inap_tolak_ubah_terkunci() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.pulang THEN
        RAISE EXCEPTION 'rawat inap % sudah pulang dan terkunci; gunakan addendum', OLD.id
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER rawat_inap_kunci BEFORE UPDATE ON rawat_inap FOR EACH ROW EXECUTE FUNCTION rawat_inap_tolak_ubah_terkunci();
CREATE TRIGGER rawat_inap_tanpa_hapus BEFORE DELETE ON rawat_inap FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER rawat_inap_tanpa_truncate BEFORE TRUNCATE ON rawat_inap FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS rawat_inap;
DROP FUNCTION IF EXISTS rawat_inap_tolak_ubah_terkunci();
