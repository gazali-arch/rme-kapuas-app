-- Jejak aktivitas (audit_logs). Hanya INSERT dan SELECT: tabel menolak UPDATE dan DELETE.

-- name: CatatAudit :exec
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
