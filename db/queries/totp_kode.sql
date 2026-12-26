-- name: CabutKodePasangAktif :exec
-- Kode baru menggantikan yang lama: kode aktif lama ditandai selesai (dipakai_at terisi) sebelum kode baru dimasukkan.
UPDATE totp_kode_pasang SET dipakai_at = @sekarang::timestamptz WHERE user_id = @user_id AND dipakai_at IS NULL;

-- name: TambahKodePasang :exec
INSERT INTO totp_kode_pasang (user_id, kode_hash, dibuat_at, kedaluwarsa_at, diterbitkan_oleh)
VALUES (@user_id, @kode_hash, @dibuat_at::timestamptz, @kedaluwarsa_at::timestamptz, @diterbitkan_oleh);

-- name: KodePasangAktif :one
-- Satu kode yang belum dipakai dan belum kedaluwarsa pada waktu @sekarang (indeks unik menjamin paling banyak satu).
SELECT id, kode_hash, kedaluwarsa_at
  FROM totp_kode_pasang
 WHERE user_id = @user_id AND dipakai_at IS NULL AND kedaluwarsa_at > @sekarang::timestamptz
 ORDER BY id DESC
 LIMIT 1;

-- name: PakaiKodePasang :execrows
-- Sekali pakai atomik: hanya satu permintaan serentak yang mendapat satu baris.
UPDATE totp_kode_pasang SET dipakai_at = @sekarang::timestamptz
 WHERE id = @id AND dipakai_at IS NULL AND kedaluwarsa_at > @sekarang::timestamptz;

-- name: CatatGagalKodePasang :exec
UPDATE totp_kode_pasang SET gagal_hitung = gagal_hitung + 1 WHERE id = @id AND dipakai_at IS NULL;
