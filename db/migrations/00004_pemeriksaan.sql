-- +goose Up
-- Isi pemeriksaan Rawat Jalan (anamnesis, fisik, penunjang, SOAP, diagnosis, resep, tatalaksana) per kunjungan.
-- Tanpa foreign key ke encounters karena tabel itu berpartisi (AGENTS); visited_at disimpan untuk filter tanggal.
-- Setelah selesai (ditandatangani) baris terkunci: UPDATE ditolak, perubahan nanti lewat addendum. DELETE ditolak.
-- Catatan: diagnosis dan resep masih di dalam jsonb; dipecah ke tabel sendiri saat laporan (LB1, SATUSEHAT) dibangun.

CREATE TABLE pemeriksaan (
    encounter_id text PRIMARY KEY,
    visited_at   timestamptz NOT NULL,
    isi          jsonb NOT NULL DEFAULT '{}'::jsonb,
    selesai      boolean NOT NULL DEFAULT false,
    selesai_at   timestamptz,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT selesai_bertanggal CHECK (selesai = (selesai_at IS NOT NULL))
);
CREATE INDEX pemeriksaan_waktu ON pemeriksaan (visited_at);

-- +goose StatementBegin
CREATE FUNCTION pemeriksaan_tolak_ubah_terkunci() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.selesai THEN
        RAISE EXCEPTION 'pemeriksaan % sudah selesai dan terkunci; gunakan addendum', OLD.encounter_id
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER pemeriksaan_kunci BEFORE UPDATE ON pemeriksaan FOR EACH ROW EXECUTE FUNCTION pemeriksaan_tolak_ubah_terkunci();
CREATE TRIGGER pemeriksaan_tanpa_hapus BEFORE DELETE ON pemeriksaan FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER pemeriksaan_tanpa_truncate BEFORE TRUNCATE ON pemeriksaan FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS pemeriksaan;
DROP FUNCTION IF EXISTS pemeriksaan_tolak_ubah_terkunci();
