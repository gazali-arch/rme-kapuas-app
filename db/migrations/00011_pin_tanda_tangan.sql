-- +goose Up
-- PIN tanda tangan elektronik pemeriksa (6 digit), disimpan sebagai hash Argon2id dan terpisah dari kata sandi
-- (AGENTS 8B.E.1). Tanda tangan per pemeriksaan disimpan di pemeriksaan.isi (terkunci setelah selesai).
ALTER TABLE users ADD COLUMN pin_ttd_hash text;

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS pin_ttd_hash;
