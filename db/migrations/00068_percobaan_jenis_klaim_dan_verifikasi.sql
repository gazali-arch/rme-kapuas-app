-- +goose Up
-- Jenis baru pada percobaan_gagal (00065, 00066):
--   totp_pakai       klaim kode TOTP 6 digit sekali pakai per akun (kunci: ID akun + kode, jendela 2 menit). Catat yang
--                    mengembalikan jumlah 1 adalah pemakai pertama; 2 atau lebih berarti kode dipakai ulang. Baris yang
--                    jendelanya sudah lewat dimulai lagi dari 1 (kode yang sama muncul lagi jauh kemudian bukan pakai ulang).
--   demo_ip          percobaan masuk portal prototipe per IP (menggantikan pembatas di memori portal publik).
--   verifikasi_gagal kode tidak ditemukan dan PIN salah pada verifikasi QR publik, per IP (batas 30 per 15 menit).
-- Kunci asli (ID akun, kode, IP) tidak disimpan: hanya HMAC-SHA256 (lihat auth.PgPercobaan). Pembersihan tetap lewat
-- percobaan_gagal_bersihkan() yang sudah ada; hak rme_app tidak berubah (SELECT, INSERT, UPDATE; tanpa DELETE).
ALTER TABLE percobaan_gagal DROP CONSTRAINT percobaan_gagal_jenis_check;
ALTER TABLE percobaan_gagal ADD CONSTRAINT percobaan_gagal_jenis_check
    CHECK (jenis IN ('masuk_user', 'masuk_ip', 'pin', 'totp', 'totp_kode', 'pin_dokumen', 'totp_pakai', 'demo_ip', 'verifikasi_gagal'));

-- +goose Down
DELETE FROM percobaan_gagal WHERE jenis IN ('totp_pakai', 'demo_ip', 'verifikasi_gagal');
ALTER TABLE percobaan_gagal DROP CONSTRAINT percobaan_gagal_jenis_check;
ALTER TABLE percobaan_gagal ADD CONSTRAINT percobaan_gagal_jenis_check
    CHECK (jenis IN ('masuk_user', 'masuk_ip', 'pin', 'totp', 'totp_kode', 'pin_dokumen'));
