-- name: CatatAudit :exec
-- Jejak aktivitas (audit_logs) hanya disisipkan: tabel menolak UPDATE dan DELETE.
INSERT INTO audit_logs (occurred_at, user_id, facility_id, active_role, action, target, detail)
VALUES (@occurred_at, sqlc.narg(user_id), sqlc.narg(facility_id), @active_role, @action, @target, @detail);

-- name: AuditTerbaru :many
-- Filter tanggal wajib agar partition pruning bekerja (AGENTS 1).
SELECT occurred_at,
       coalesce(user_id::text, '')::text            AS user_id,
       coalesce(detail ->> 'username', '')::text    AS username,
       coalesce(facility_id, '')::text              AS facility_id,
       coalesce(active_role, '')::text              AS active_role,
       action,
       coalesce(target, '')::text                   AS target
  FROM audit_logs
 WHERE facility_id = @facility_id
   AND occurred_at >= now() - interval '90 days'
 ORDER BY occurred_at DESC, id DESC
 LIMIT @batas;

-- name: AuditTerbaruPeran :many
-- Jejak terbaru satu peran aktif lintas unit (layar jejak A-Dinkes). Filter tanggal wajib agar partition pruning bekerja
-- (AGENTS 1). facility_id boleh NULL (aksi lingkup kabupaten) dan dibaca sebagai string kosong. @awalan opsional
-- (NULL = semua aksi) sudah di-escape pemanggil untuk LIKE (\\, %, _); sebaiknya hanya dari daftar putih.
SELECT occurred_at,
       coalesce(user_id::text, '')::text            AS user_id,
       coalesce(detail ->> 'username', '')::text    AS username,
       coalesce(facility_id, '')::text              AS facility_id,
       coalesce(active_role, '')::text              AS active_role,
       action,
       coalesce(target, '')::text                   AS target
  FROM audit_logs
 WHERE active_role = @peran
   AND occurred_at >= now() - interval '90 days'
   AND (sqlc.narg(awalan)::text IS NULL OR action LIKE sqlc.narg(awalan)::text || '%')
 ORDER BY occurred_at DESC, id DESC
 LIMIT @batas;
