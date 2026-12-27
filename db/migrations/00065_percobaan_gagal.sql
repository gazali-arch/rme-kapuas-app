-- +goose Up
-- Hitungan percobaan gagal (masuk, PIN tanda tangan, kode TOTP, kode pasang TOTP) yang tahan restart server dan dibagi antar
-- instance (PRD v4.0, aturan PostgreSQL-first). Kunci asli (IP, nama pengguna, ID akun) tidak disimpan: hanya SHA-256-nya.
-- jenis: masuk_user, masuk_ip, pin, totp, totp_kode. Baris kedaluwarsa dihapus aplikasi paling sering sekali per jam.
CREATE TABLE percobaan_gagal (
    jenis      text        NOT NULL CHECK (jenis IN ('masuk_user', 'masuk_ip', 'pin', 'totp', 'totp_kode')),
    kunci_hash text        NOT NULL CHECK (length(kunci_hash) = 64),
    jumlah     integer     NOT NULL CHECK (jumlah >= 0),
    sampai     timestamptz NOT NULL,
    diubah_at  timestamptz NOT NULL,
    PRIMARY KEY (jenis, kunci_hash)
);
CREATE INDEX percobaan_gagal_sampai ON percobaan_gagal (sampai);

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
        -- DELETE hanya untuk pembersihan baris kedaluwarsa; tabel ini bukan data klinis atau audit.
        GRANT SELECT, INSERT, UPDATE, DELETE ON percobaan_gagal TO rme_app;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS percobaan_gagal;
