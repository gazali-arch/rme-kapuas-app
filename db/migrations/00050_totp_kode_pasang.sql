-- +goose Up
-- Kode pasang TOTP sekali pakai (8 digit) yang diterbitkan Tim IT lewat perintah `akun`. Kode hanya disimpan sebagai
-- hash (Argon2id atas turunan HMAC dengan kunci aplikasi), tidak pernah dalam bentuk asli. Berlaku 24 jam dan wajib
-- dimasukkan petugas sebelum rahasia TOTP pertama (atau setelah reset) ditampilkan. Lihat docs/catatan-totp-kode-pasang.md.
-- Aditif: tidak mengubah tabel yang ada.
CREATE TABLE totp_kode_pasang (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid NOT NULL REFERENCES users (id),
    kode_hash       text NOT NULL,
    dibuat_at       timestamptz NOT NULL DEFAULT now(),
    kedaluwarsa_at  timestamptz NOT NULL,
    -- NULL: masih aktif. Terisi: sudah dipakai, atau dicabut karena Tim IT menerbitkan kode yang lebih baru.
    dipakai_at      timestamptz,
    diterbitkan_oleh text NOT NULL,
    gagal_hitung    integer NOT NULL DEFAULT 0 CHECK (gagal_hitung >= 0),
    CHECK (kedaluwarsa_at > dibuat_at)
);
-- Paling banyak satu kode aktif per akun; kode baru harus mencabut yang lama dalam transaksi yang sama.
CREATE UNIQUE INDEX totp_kode_pasang_aktif ON totp_kode_pasang (user_id) WHERE dipakai_at IS NULL;

-- rme_app (peran aplikasi terbatas) membaca, menerbitkan ulang lewat perintah akun, dan menandai terpakai; tanpa DELETE.
-- DEFAULT PRIVILEGES dari 00041 sudah memberi SELECT, INSERT, UPDATE untuk tabel baru; GRANT eksplisit ini memastikannya
-- bila migrasi dijalankan oleh peran lain. Tanpa peran rme_app (pengembangan lokal) tidak terjadi apa-apa.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
        GRANT SELECT, INSERT, UPDATE ON totp_kode_pasang TO rme_app;
        GRANT USAGE, SELECT ON SEQUENCE totp_kode_pasang_id_seq TO rme_app;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS totp_kode_pasang;
