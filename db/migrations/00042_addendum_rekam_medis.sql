-- +goose Up
-- Addendum rekam medis rawat jalan (AGENTS 3.3 dan 7.4; PMK 24/2022). Pemeriksaan yang sudah selesai dan ditandatangani
-- terkunci (trigger pemeriksaan_kunci, 00004); koreksi dan catatan tambahan ditulis sebagai baris baru di sini, tanpa
-- mengubah isi asli. Tabel ini append-only: UPDATE, DELETE, dan TRUNCATE ditolak database.
-- Tanpa foreign key ke encounters (berpartisi); visited_at disalin dari kunjungan untuk filter tanggal (pola 00014).
-- PIN tidak disimpan. ttd_sidik adalah SHA-256 dari isi addendum, penulis, dan waktunya; ttd_metode "PIN" berarti PIN
-- penulis diperiksa saat addendum dibuat.
CREATE TABLE medical_record_amendments (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    encounter_id text NOT NULL,
    visited_at   timestamptz NOT NULL,
    facility_id  text NOT NULL,
    pasien_id    text NOT NULL,
    dibuat_oleh  text NOT NULL,
    nama         text NOT NULL,
    peran        text NOT NULL,
    waktu        timestamptz NOT NULL,
    alasan       text NOT NULL,
    isi          text NOT NULL,
    bagian       text NOT NULL DEFAULT '',
    ttd_metode   text NOT NULL,
    ttd_sidik    text NOT NULL,
    CONSTRAINT addendum_alasan_wajib CHECK (char_length(btrim(alasan)) BETWEEN 1 AND 500),
    CONSTRAINT addendum_isi_wajib CHECK (char_length(btrim(isi)) BETWEEN 1 AND 4000),
    CONSTRAINT addendum_bagian_baku CHECK (bagian IN ('', 'anamnesis', 'diagnosis', 'resep', 'rencana', 'lain'))
);
CREATE INDEX medical_record_amendments_kunjungan ON medical_record_amendments (encounter_id, id);
CREATE INDEX medical_record_amendments_pasien ON medical_record_amendments (pasien_id, visited_at);
CREATE INDEX medical_record_amendments_waktu ON medical_record_amendments (visited_at);

-- +goose StatementBegin
CREATE FUNCTION addendum_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'addendum % tidak dapat diubah; tulis addendum baru', OLD.id
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER addendum_tanpa_ubah BEFORE UPDATE ON medical_record_amendments FOR EACH ROW EXECUTE FUNCTION addendum_tolak_ubah();
CREATE TRIGGER addendum_tanpa_hapus BEFORE DELETE ON medical_record_amendments FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER addendum_tanpa_truncate BEFORE TRUNCATE ON medical_record_amendments FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS medical_record_amendments;
DROP FUNCTION IF EXISTS addendum_tolak_ubah();
