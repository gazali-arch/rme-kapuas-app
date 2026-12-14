-- name: HapusSesiKedaluwarsa :exec
DELETE FROM sesi WHERE terakhir < @sebelum;

-- name: PastikanPartisiEncounter :exec
SELECT ensure_encounter_partitions(@bulan_depan)::integer;

-- name: PastikanPartisiAudit :exec
SELECT ensure_audit_partitions(@bulan_depan)::integer;

-- name: PastikanPartisiOutbox :exec
SELECT ensure_outbox_partitions(@bulan_depan)::integer;

-- name: CekPartisiBulanDepan :one
SELECT count(*)::bigint
FROM (
    SELECT to_regclass(
        'encounters_' || to_char(
            (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '1 month')::date,
            'YYYY_MM'
        )
    ) AS partition_name
    UNION ALL
    SELECT to_regclass(
        'audit_logs_' || to_char(
            (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '1 month')::date,
            'YYYY_MM'
        )
    )
    UNION ALL
    SELECT to_regclass(
        'outbox_jobs_' || to_char(
            (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '1 month')::date,
            'YYYY_MM'
        )
    )
) AS next_month_partitions
WHERE partition_name IS NULL;
