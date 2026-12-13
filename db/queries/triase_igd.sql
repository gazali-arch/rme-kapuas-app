-- name: SimpanTriaseIGD :exec
INSERT INTO triase_igd (encounter_id, visited_at, facility_id, isi)
VALUES (@encounter_id, @visited_at, @facility_id, @isi)
ON CONFLICT (encounter_id) DO UPDATE SET isi = EXCLUDED.isi, updated_at = now();

-- name: TriaseIGDSejak :many
SELECT encounter_id, isi FROM triase_igd WHERE visited_at >= @sejak ORDER BY visited_at;
