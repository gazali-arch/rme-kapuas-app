-- +goose Up
-- Percobaan salah PIN verifikasi dokumen publik (cek QR, tanpa login) ikut disimpan di percobaan_gagal (00065).
ALTER TABLE percobaan_gagal DROP CONSTRAINT percobaan_gagal_jenis_check;
ALTER TABLE percobaan_gagal ADD CONSTRAINT percobaan_gagal_jenis_check
    CHECK (jenis IN ('masuk_user', 'masuk_ip', 'pin', 'totp', 'totp_kode', 'pin_dokumen'));

-- +goose Down
DELETE FROM percobaan_gagal WHERE jenis = 'pin_dokumen';
ALTER TABLE percobaan_gagal DROP CONSTRAINT percobaan_gagal_jenis_check;
ALTER TABLE percobaan_gagal ADD CONSTRAINT percobaan_gagal_jenis_check
    CHECK (jenis IN ('masuk_user', 'masuk_ip', 'pin', 'totp', 'totp_kode'));
