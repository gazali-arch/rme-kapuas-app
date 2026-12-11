-- +goose Up
-- Sesi petugas di database agar tidak hilang saat aplikasi dinyalakan ulang. Kunci baris adalah SHA-256 token sesi;
-- token asli hanya ada di cookie peramban. Sesi kedaluwarsa dihapus otomatis (data sementara, bukan rekam medis).
CREATE TABLE sesi (
    id_hash  text PRIMARY KEY CHECK (id_hash ~ '^[0-9a-f]{64}$'),
    user_id  uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    data     jsonb NOT NULL,
    dibuat   timestamptz NOT NULL,
    terakhir timestamptz NOT NULL
);
CREATE INDEX sesi_user ON sesi (user_id);
CREATE INDEX sesi_terakhir ON sesi (terakhir);

-- +goose Down
DROP TABLE IF EXISTS sesi;
