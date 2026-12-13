-- +goose Up
-- Berkas klaim non-kapitasi JKN untuk rawat inap dan persalinan (PRD 4.C Tab 6). Dipisah dari rawat_inap karena
-- baris rawat_inap terkunci setelah pasien pulang, sedangkan berkas klaim disusun sesudahnya. Isi (nomor SEP, nilai klaim,
-- rincian pembanding tarif, tanda berkas) di jsonb. DELETE dan TRUNCATE ditolak (AGENTS 3.3); klaim yang sudah
-- ditandai siap terkunci.
CREATE TABLE klaim_ranap (
    rawat_id    text PRIMARY KEY,
    facility_id text NOT NULL,
    isi         jsonb NOT NULL,
    siap        boolean NOT NULL DEFAULT false,
    siap_at     timestamptz,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT klaim_ranap_siap_bertanggal CHECK (siap = (siap_at IS NOT NULL))
);

-- +goose StatementBegin
CREATE FUNCTION klaim_ranap_tolak_ubah_siap() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.siap THEN
        RAISE EXCEPTION 'klaim rawat inap % sudah ditandai siap dan terkunci', OLD.rawat_id
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER klaim_ranap_kunci BEFORE UPDATE ON klaim_ranap FOR EACH ROW EXECUTE FUNCTION klaim_ranap_tolak_ubah_siap();
CREATE TRIGGER klaim_ranap_tanpa_hapus BEFORE DELETE ON klaim_ranap FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER klaim_ranap_tanpa_truncate BEFORE TRUNCATE ON klaim_ranap FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS klaim_ranap;
DROP FUNCTION IF EXISTS klaim_ranap_tolak_ubah_siap();
