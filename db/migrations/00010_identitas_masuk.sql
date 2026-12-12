-- +goose Up
-- Identitas masuk tambahan selain nama pengguna: NIP (18 digit) dan email dinas. Keduanya opsional, diisi Admin
-- Puskesmas atau Tim IT, dan unik agar satu identitas hanya menunjuk satu akun. NIK sengaja tidak dipakai untuk masuk:
-- NIK tercetak di banyak dokumen sehingga mudah ditebak, dan termasuk data pribadi yang perlu diminimalkan (UU PDP).
ALTER TABLE users ADD COLUMN nip text CHECK (nip IS NULL OR nip ~ '^[0-9]{18}$');
ALTER TABLE users ADD COLUMN email text CHECK (email IS NULL OR (email = lower(email) AND email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'));
CREATE UNIQUE INDEX users_nip_unik ON users (nip) WHERE nip IS NOT NULL;
CREATE UNIQUE INDEX users_email_unik ON users (email) WHERE email IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS users_email_unik;
DROP INDEX IF EXISTS users_nip_unik;
ALTER TABLE users DROP COLUMN IF EXISTS email;
ALTER TABLE users DROP COLUMN IF EXISTS nip;
