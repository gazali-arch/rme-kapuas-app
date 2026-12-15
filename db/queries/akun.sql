-- name: CariAkun :one
-- Masuk dengan nama pengguna, NIP, atau email. Nama pengguna yang cocok persis didahulukan.
SELECT id, username, nama_lengkap, password_hash, status, wajib_ganti_sandi,
       (totp_secret IS NOT NULL)::bool AS punya_totp
  FROM users
 WHERE lower(username) = lower(@username) OR nip = @username OR email = lower(@username)
 ORDER BY (lower(username) = lower(@username)) DESC
 LIMIT 1;

-- name: PenugasanAktif :many
SELECT role_kode, coalesce(facility_id, '')::text AS facility_id, desa_kode, posyandu_id, coalesce(bidang, '')::text AS bidang
  FROM user_roles
 WHERE user_id = @user_id AND revoked_at IS NULL
 ORDER BY id;

-- name: SimpanSandiSendiri :execrows
UPDATE users SET password_hash = @password_hash, wajib_ganti_sandi = false, updated_at = now() WHERE id = @id;

-- name: RahasiaTOTP :one
SELECT totp_secret FROM users WHERE id = @id AND totp_secret IS NOT NULL;

-- name: SetRahasiaTOTP :exec
UPDATE users SET totp_secret = @totp_secret, updated_at = now() WHERE id = @id;

-- name: HapusKodePemulihan :exec
DELETE FROM user_recovery_codes WHERE user_id = @user_id;

-- name: TambahKodePemulihan :exec
INSERT INTO user_recovery_codes (user_id, code_hash) VALUES (@user_id, @code_hash);

-- name: KodePemulihanAktif :many
SELECT id, code_hash FROM user_recovery_codes WHERE user_id = @user_id AND used_at IS NULL;

-- name: PakaiKodePemulihan :execrows
UPDATE user_recovery_codes SET used_at = now() WHERE id = @id AND used_at IS NULL;

-- name: UpsertAkunSistem :one
-- Akun sistem nonaktif sebagai pemberi peran (aturan tanpa penugasan diri sendiri).
INSERT INTO users (username, nama_lengkap, password_hash, status) VALUES (@username, @nama_lengkap, '!', 'inactive')
ON CONFLICT ((lower(username))) DO UPDATE SET updated_at = now()
RETURNING id;

-- name: UpsertAkunContoh :one
INSERT INTO users (username, nama_lengkap, password_hash, status) VALUES (@username, @nama_lengkap, @password_hash, @status)
ON CONFLICT ((lower(username))) DO UPDATE
   SET nama_lengkap = EXCLUDED.nama_lengkap, password_hash = EXCLUDED.password_hash,
       status = EXCLUDED.status, updated_at = now()
RETURNING id;

-- name: TugaskanDiSemuaPuskesmas :exec
INSERT INTO user_roles (user_id, role_kode, facility_id, bidang, assigned_by)
SELECT @user_id::uuid, @role_kode::text, f.id, NULLIF(@bidang::text, ''), @assigned_by::uuid FROM facilities f
 WHERE f.jenis = 'PUSKESMAS' AND f.id <> 'pkm-uji'
ON CONFLICT (user_id, role_kode, COALESCE(facility_id, '')) WHERE revoked_at IS NULL DO UPDATE SET bidang = EXCLUDED.bidang;

-- name: BuatAkunBaru :one
INSERT INTO users (username, nama_lengkap, password_hash, wajib_ganti_sandi) VALUES (@username, @nama_lengkap, @password_hash, true)
RETURNING id;

-- name: TugaskanPeran :exec
INSERT INTO user_roles (user_id, role_kode, facility_id, assigned_by) VALUES (@user_id, @role_kode, @facility_id, @assigned_by);

-- name: IDAkunBukanSistem :one
SELECT id FROM users WHERE lower(username) = lower(@username) AND username <> @sistem;

-- name: NonaktifkanAkun :execrows
UPDATE users SET status = 'inactive', updated_at = now() WHERE lower(username) = lower(@username) AND username <> @sistem;

-- name: ResetSandiAkun :execrows
UPDATE users SET password_hash = @password_hash, wajib_ganti_sandi = true, updated_at = now()
 WHERE lower(username) = lower(@username) AND username <> @sistem;

-- name: CabutRahasiaTOTP :exec
UPDATE users SET totp_secret = NULL, updated_at = now() WHERE id = @id;

-- name: DaftarPeran :many
SELECT kode, nama FROM roles ORDER BY workspace, kode;

-- name: HapusSesiPengguna :exec
DELETE FROM sesi WHERE user_id = @user_id;

-- name: HashPINTTD :one
-- PIN tanda tangan elektronik pemeriksa (hash Argon2id, AGENTS 8B.E.1).
SELECT pin_ttd_hash::text FROM users WHERE id = @id AND pin_ttd_hash IS NOT NULL;

-- name: SetPINTTD :exec
UPDATE users SET pin_ttd_hash = @pin_ttd_hash::text, updated_at = now() WHERE id = @id;

-- name: TugaskanContohDiUnit :exec
-- Akun contoh yang terikat satu Puskesmas (mis. nakes Pustu di satu desa). Aman dijalankan berulang.
INSERT INTO user_roles (user_id, role_kode, facility_id, desa_kode, posyandu_id, assigned_by)
VALUES (@user_id::uuid, @role_kode::text, @facility_id::text, @desa_kode::text, @posyandu_id::text, @assigned_by::uuid)
ON CONFLICT (user_id, role_kode, COALESCE(facility_id, '')) WHERE revoked_at IS NULL
DO UPDATE SET desa_kode = EXCLUDED.desa_kode, posyandu_id = EXCLUDED.posyandu_id;

-- name: TetapkanBidangDinkes :execrows
-- Ruang lingkup bidang petugas Dinkes (kepegawaian, perencanaan, logistik, atau admin) menentukan berkas Brankas Arsip yang dapat dibuka.
UPDATE user_roles SET bidang = NULLIF(@bidang::text, '')
 WHERE user_id = (SELECT id FROM users WHERE lower(username) = lower(@username) AND username <> @sistem)
   AND role_kode = 'dinkes_bidang' AND revoked_at IS NULL;