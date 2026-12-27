-- +goose Up
-- Hitungan percobaan gagal (masuk, PIN tanda tangan, kode TOTP, kode pasang TOTP) yang tahan restart server dan dibagi antar
-- instance (PRD v4.0, aturan PostgreSQL-first). Kunci asli (IP, nama pengguna, ID akun) tidak disimpan: hanya HMAC-SHA256 (atau SHA-256 bila kunci aplikasi tidak ada).
-- jenis: masuk_user, masuk_ip, pin, totp, totp_kode. Baris kedaluwarsa dihapus aplikasi lewat percobaan_gagal_bersihkan(), paling sering sekali per jam.
CREATE TABLE percobaan_gagal (
    jenis      text        NOT NULL CHECK (jenis IN ('masuk_user', 'masuk_ip', 'pin', 'totp', 'totp_kode')),
    kunci_hash text        NOT NULL CHECK (length(kunci_hash) = 64),
    jumlah     integer     NOT NULL CHECK (jumlah >= 0),
    sampai     timestamptz NOT NULL,
    diubah_at  timestamptz NOT NULL,
    PRIMARY KEY (jenis, kunci_hash)
);
CREATE INDEX percobaan_gagal_sampai ON percobaan_gagal (sampai);

-- Pembersihan lewat fungsi SECURITY DEFINER (pola partisi audit, 00041), bukan DELETE langsung: rme_terapkan_hak() mencabut
-- DELETE dari semua tabel kecuali daftar tetapnya, dan dijalankan ulang oleh CI (out-of-order) serta pemasangan server lama.
-- Fungsi hanya menghapus baris yang jendela blokirnya sudah lewat lebih dari satu jam, paling banyak p_batas baris sekali
-- panggil. Catatan: rme_app tetap memegang UPDATE pada tabel ini (perlu untuk Reset dan penambahan), jadi aplikasi yang
-- diretas masih dapat mengosongkan hitungan aktif; fungsi ini hanya menghindari hak DELETE langsung.
-- +goose StatementBegin
CREATE FUNCTION percobaan_gagal_bersihkan(p_sebelum timestamptz, p_batas integer DEFAULT 1000) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
    n bigint;
BEGIN
    IF p_sebelum IS NULL OR p_batas IS NULL OR p_batas < 1 OR p_batas > 10000 THEN
        RAISE EXCEPTION 'batas waktu wajib diisi dan jumlah pembersihan harus 1..10000';
    END IF;
    WITH hapus AS (
        DELETE FROM percobaan_gagal
         WHERE ctid IN (SELECT ctid FROM percobaan_gagal
                         WHERE sampai < LEAST(p_sebelum, now() - interval '1 hour') LIMIT p_batas)
        RETURNING 1)
    SELECT count(*) INTO n FROM hapus;
    RETURN n;
END;
$$;
-- +goose StatementEnd

REVOKE EXECUTE ON FUNCTION percobaan_gagal_bersihkan(timestamptz, integer) FROM PUBLIC;

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
        GRANT SELECT, INSERT, UPDATE ON percobaan_gagal TO rme_app;
        GRANT EXECUTE ON FUNCTION percobaan_gagal_bersihkan(timestamptz, integer) TO rme_app;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS percobaan_gagal_bersihkan(timestamptz, integer);
DROP TABLE IF EXISTS percobaan_gagal;
