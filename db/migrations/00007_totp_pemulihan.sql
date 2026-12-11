-- +goose Up
-- Kode pemulihan TOTP (sekali pakai, disimpan sebagai hash Argon2id). Rahasia TOTP ada di users.totp_secret
-- dan dienkripsi AES-256-GCM oleh aplikasi (AGENTS 7.3).
CREATE TABLE user_recovery_codes (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    code_hash  text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at    timestamptz
);
CREATE INDEX user_recovery_codes_user ON user_recovery_codes (user_id) WHERE used_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS user_recovery_codes;
