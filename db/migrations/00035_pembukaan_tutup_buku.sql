-- +goose Up
-- Buka kunci tutup buku oleh Admin A-Dinkes (PRD 4.D.7): pembukaan sementara laporan bulanan yang sudah terkunci agar Puskesmas
-- dapat memperbaiki isian dalam jangka waktu terbatas. Snapshot resmi di tabel tutup_buku TIDAK berubah (AGENTS 2); setiap
-- pembukaan tercatat di sini dan di audit_logs. Tidak ada data pasien.
ALTER TABLE user_roles DROP CONSTRAINT user_roles_bidang_check;
ALTER TABLE user_roles ADD CONSTRAINT user_roles_bidang_check CHECK (bidang IS NULL OR bidang IN ('kepegawaian', 'perencanaan', 'logistik', 'admin'));

CREATE TABLE pembukaan_tutup_buku (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    facility_id    text        NOT NULL REFERENCES facilities (id),
    periode        text        NOT NULL CHECK (periode ~ '^[0-9]{4}-[0-9]{2}$'),
    alasan         text        NOT NULL CHECK (char_length(alasan) BETWEEN 10 AND 300),
    dibuka_oleh    text        NOT NULL,
    dibuka_at      timestamptz NOT NULL,
    berlaku_sampai timestamptz NOT NULL,
    ditutup_at     timestamptz,
    ditutup_oleh   text,
    CHECK (berlaku_sampai > dibuka_at AND berlaku_sampai <= dibuka_at + interval '7 days')
);
CREATE INDEX pembukaan_tutup_buku_unit ON pembukaan_tutup_buku (facility_id, periode, dibuka_at DESC);

-- Catatan pembukaan tidak diubah atau dihapus; satu-satunya perubahan yang boleh adalah menutup kembali (sekali).
-- +goose StatementBegin
CREATE FUNCTION pembukaan_tutup_buku_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.ditutup_at IS NOT NULL OR NEW.ditutup_at IS NULL
       OR (NEW.id, NEW.facility_id, NEW.periode, NEW.alasan, NEW.dibuka_oleh, NEW.dibuka_at, NEW.berlaku_sampai)
          IS DISTINCT FROM (OLD.id, OLD.facility_id, OLD.periode, OLD.alasan, OLD.dibuka_oleh, OLD.dibuka_at, OLD.berlaku_sampai) THEN
        RAISE EXCEPTION 'pembukaan tutup buku % hanya dapat ditutup kembali satu kali', OLD.id USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER pembukaan_tutup_buku_ubah BEFORE UPDATE ON pembukaan_tutup_buku FOR EACH ROW EXECUTE FUNCTION pembukaan_tutup_buku_jaga();
CREATE TRIGGER pembukaan_tutup_buku_tanpa_hapus BEFORE DELETE ON pembukaan_tutup_buku FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER pembukaan_tutup_buku_tanpa_truncate BEFORE TRUNCATE ON pembukaan_tutup_buku FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS pembukaan_tutup_buku;
DROP FUNCTION IF EXISTS pembukaan_tutup_buku_jaga();
ALTER TABLE user_roles DROP CONSTRAINT user_roles_bidang_check;
-- NOT VALID: petugas dengan bidang admin yang sudah tercatat tidak diubah saat turun.
ALTER TABLE user_roles ADD CONSTRAINT user_roles_bidang_check CHECK (bidang IS NULL OR bidang IN ('kepegawaian', 'perencanaan', 'logistik')) NOT VALID;