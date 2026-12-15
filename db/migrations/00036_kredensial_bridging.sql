-- +goose Up
-- Kredensial bridging milik masing-masing Puskesmas (AGENTS 14): PCare/VCLAIM BPJS, SATUSEHAT, SISRUTE. Diisi Admin
-- Puskesmas. Seluruh isian disimpan sebagai satu sandi AES-256-GCM (nonce || ciphertext) yang terikat ke facility_id dan
-- jenis, sehingga tidak dapat dipindah ke Puskesmas lain. Tidak pernah ditampilkan ulang; A-Dinkes hanya melihat status.
-- Riwayat perubahan ada di audit_logs (tanpa isi rahasia).
CREATE TABLE kredensial_bridging (
    facility_id    text        NOT NULL REFERENCES facilities (id),
    jenis          text        NOT NULL CHECK (jenis IN ('pcare', 'satusehat', 'sisrute')),
    sandi          bytea       NOT NULL CHECK (octet_length(sandi) BETWEEN 29 AND 8192),
    diubah_at      timestamptz NOT NULL,
    diubah_oleh    text        NOT NULL,
    berlaku_sampai date,
    PRIMARY KEY (facility_id, jenis)
);

-- +goose Down
DROP TABLE IF EXISTS kredensial_bridging;
