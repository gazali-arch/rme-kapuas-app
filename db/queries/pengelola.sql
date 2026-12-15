-- name: DaftarAkunUnit :many
-- Akun yang punya peran aktif di Puskesmas, beserta perannya di sini dan tanda bertugas di tempat lain.
SELECT u.id, u.username, u.nama_lengkap,
       coalesce(u.nip, '')::text                  AS nip,
       coalesce(u.email, '')::text                AS email,
       (u.status = 'active')::bool                AS aktif,
       (u.totp_secret IS NOT NULL)::bool          AS punya_totp,
       u.wajib_ganti_sandi,
       coalesce(array_agg(r.role_kode ORDER BY r.role_kode) FILTER (WHERE r.facility_id = @facility_id::text), '{}')::text[] AS peran,
       bool_or(r.facility_id IS DISTINCT FROM @facility_id::text)::bool AS tempat_lain,
       coalesce(max(r.desa_kode) FILTER (WHERE r.facility_id = @facility_id::text AND r.role_kode = 'nakes_pustu'), '')::text AS desa_pustu,
       coalesce(max(r.posyandu_id) FILTER (WHERE r.facility_id = @facility_id::text AND r.role_kode = 'kader_posyandu'), '')::text AS posyandu_kader
  FROM users u JOIN user_roles r ON r.user_id = u.id AND r.revoked_at IS NULL
 WHERE u.id IN (SELECT ur.user_id FROM user_roles ur WHERE ur.facility_id = @facility_id::text AND ur.revoked_at IS NULL)
 GROUP BY u.id
 ORDER BY lower(u.nama_lengkap);

-- name: AkunSasaran :one
-- Mengunci baris akun selama transaksi pengelolaan.
SELECT u.id,
       EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.revoked_at IS NULL AND r.facility_id = @facility_id::text)::bool AS di_unit,
       EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.revoked_at IS NULL AND r.facility_id IS DISTINCT FROM @facility_id::text)::bool AS luar
  FROM users u
 WHERE lower(u.username) = lower(@username) AND u.username <> ALL (@sistem::text[])
   FOR UPDATE OF u;

-- name: NamaPenggunaDipakai :one
SELECT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower(@username))::bool;

-- name: PeranSudahAda :one
SELECT EXISTS (SELECT 1 FROM user_roles WHERE user_id = @user_id AND role_kode = @role_kode AND facility_id = @facility_id::text AND revoked_at IS NULL)::bool;

-- name: CabutPeranDiUnit :execrows
UPDATE user_roles SET revoked_at = now() WHERE user_id = @user_id AND role_kode = @role_kode AND facility_id = @facility_id::text AND revoked_at IS NULL;

-- name: CabutSemuaPeranDiUnit :exec
UPDATE user_roles SET revoked_at = now() WHERE user_id = @user_id AND facility_id = @facility_id::text AND revoked_at IS NULL;

-- name: SetSandiSementara :exec
UPDATE users SET password_hash = @password_hash, wajib_ganti_sandi = true, updated_at = now() WHERE id = @id;

-- name: NonaktifBilaTanpaPeran :exec
-- Pegawai mutasi: akun tanpa peran aktif menjadi nonaktif, tidak dihapus.
UPDATE users u SET status = 'inactive', updated_at = now() WHERE u.id = @user_id
   AND NOT EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = u.id AND r.revoked_at IS NULL);

-- name: KatalogPeran :many
SELECT kode, nama FROM roles;

-- name: SetIdentitasMasuk :exec
-- NIP dan email kosong disimpan sebagai NULL (tidak dipakai untuk masuk).
UPDATE users SET nip = nullif(@nip::text, ''), email = nullif(lower(@email::text), ''), updated_at = now() WHERE id = @id;

-- name: IdentitasDipakai :one
-- NIP atau email yang sudah dipakai akun lain.
SELECT EXISTS (SELECT 1 FROM users WHERE id <> @id AND ((@nip::text <> '' AND nip = @nip::text) OR (@email::text <> '' AND email = lower(@email::text))))::bool;

-- name: TetapkanDesaPustu :execrows
-- Desa penugasan nakes Pustu di Puskesmas ini.
UPDATE user_roles SET desa_kode = @desa_kode::text
 WHERE user_id = @user_id AND role_kode = 'nakes_pustu' AND facility_id = @facility_id::text AND revoked_at IS NULL;

-- name: TetapkanPosyanduKader :execrows
-- Posyandu tempat kader bertugas di Puskesmas ini.
UPDATE user_roles SET posyandu_id = @posyandu_id::text
 WHERE user_id = @user_id AND role_kode = 'kader_posyandu' AND facility_id = @facility_id::text AND revoked_at IS NULL;
