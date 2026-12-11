-- name: SimpanSesi :exec
-- Kunci baris adalah SHA-256 token; token asli hanya di cookie.
INSERT INTO sesi (id_hash, user_id, data, dibuat, terakhir) VALUES (@id_hash, @user_id, @data, @dibuat, @terakhir)
ON CONFLICT (id_hash) DO UPDATE SET data = EXCLUDED.data, terakhir = EXCLUDED.terakhir;

-- name: MuatSesi :one
SELECT s.data, s.terakhir FROM sesi s JOIN users u ON u.id = s.user_id
 WHERE s.id_hash = @id_hash AND u.status = 'active';

-- name: SentuhSesi :execrows
UPDATE sesi SET terakhir = @terakhir WHERE id_hash = @id_hash
   AND EXISTS (SELECT 1 FROM users u WHERE u.id = sesi.user_id AND u.status = 'active');

-- name: HapusSesi :exec
DELETE FROM sesi WHERE id_hash = @id_hash;

-- name: HapusSesiAkun :exec
DELETE FROM sesi WHERE user_id = @user_id;

-- name: HapusSesiNama :exec
DELETE FROM sesi WHERE user_id = (SELECT id FROM users WHERE lower(username) = lower(@username));

-- name: HapusSesiKedaluwarsa :exec
DELETE FROM sesi WHERE terakhir < @sebelum;
