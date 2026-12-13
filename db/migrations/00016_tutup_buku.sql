-- +goose Up
-- Tutup buku laporan bulanan per Puskesmas (AGENTS Bagian 2). Status VERIFIED_ON_TIME bila disahkan Kapus tanggal
-- 1–5 bulan berikutnya, AUTO_LOCKED_SYSTEM bila sampai tanggal 5 pukul 23.59 WIB belum disahkan. Baris tidak dapat
-- diubah atau dihapus; ringkasan angka saat dikunci disimpan di isi (snapshot) sebagai pembanding addendum.
CREATE TABLE tutup_buku (
    facility_id text NOT NULL,
    periode     text NOT NULL CHECK (periode ~ '^[0-9]{4}-[0-9]{2}$'),
    status      text NOT NULL CHECK (status IN ('VERIFIED_ON_TIME', 'AUTO_LOCKED_SYSTEM')),
    oleh        text NOT NULL,
    dikunci_at  timestamptz NOT NULL,
    isi         jsonb NOT NULL,
    PRIMARY KEY (facility_id, periode)
);

-- +goose StatementBegin
CREATE FUNCTION tutup_buku_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'tutup buku % % sudah terkunci', OLD.facility_id, OLD.periode USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER tutup_buku_kunci BEFORE UPDATE ON tutup_buku FOR EACH ROW EXECUTE FUNCTION tutup_buku_tolak_ubah();
CREATE TRIGGER tutup_buku_tanpa_hapus BEFORE DELETE ON tutup_buku FOR EACH ROW EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS tutup_buku;
DROP FUNCTION IF EXISTS tutup_buku_tolak_ubah();
