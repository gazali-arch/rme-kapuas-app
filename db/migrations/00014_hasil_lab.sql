-- +goose Up
-- Hasil laboratorium per kunjungan. Boleh diubah selama belum divalidasi analis; setelah divalidasi terkunci
-- (perubahan lewat addendum). DELETE ditolak. Tanpa foreign key ke encounters (berpartisi); visited_at untuk filter tanggal.
CREATE TABLE hasil_lab (
    encounter_id  text PRIMARY KEY,
    visited_at    timestamptz NOT NULL,
    facility_id   text NOT NULL,
    isi           jsonb NOT NULL,
    divalidasi    boolean NOT NULL DEFAULT false,
    divalidasi_at timestamptz,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT validasi_bertanggal CHECK (divalidasi = (divalidasi_at IS NOT NULL))
);
CREATE INDEX hasil_lab_waktu ON hasil_lab (visited_at);

-- +goose StatementBegin
CREATE FUNCTION hasil_lab_tolak_ubah_tervalidasi() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.divalidasi THEN
        RAISE EXCEPTION 'hasil lab % sudah divalidasi dan terkunci; gunakan addendum', OLD.encounter_id
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER hasil_lab_kunci BEFORE UPDATE ON hasil_lab FOR EACH ROW EXECUTE FUNCTION hasil_lab_tolak_ubah_tervalidasi();
CREATE TRIGGER hasil_lab_tanpa_hapus BEFORE DELETE ON hasil_lab FOR EACH ROW EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS hasil_lab;
DROP FUNCTION IF EXISTS hasil_lab_tolak_ubah_tervalidasi();
