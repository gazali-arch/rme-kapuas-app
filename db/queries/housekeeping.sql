-- name: HapusSesiKedaluwarsa :exec
DELETE FROM sesi WHERE terakhir < @sebelum;

-- name: PastikanPartisiEncounter :exec
SELECT ensure_encounter_partitions(@bulan_depan)::integer;
