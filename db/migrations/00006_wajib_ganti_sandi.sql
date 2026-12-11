-- +goose Up
-- Akun baru atau yang sandinya direset Tim IT wajib mengganti kata sandi sementara saat masuk pertama.
ALTER TABLE users ADD COLUMN wajib_ganti_sandi boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS wajib_ganti_sandi;
