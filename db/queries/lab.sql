-- name: SimpanHasilLab :exec
-- Database menolak perubahan setelah divalidasi (trigger hasil_lab_kunci).
INSERT INTO hasil_lab (encounter_id, visited_at, facility_id, isi, divalidasi, divalidasi_at)
VALUES (@encounter_id, @visited_at, @facility_id, @isi, @divalidasi, @divalidasi_at)
ON CONFLICT (encounter_id) DO UPDATE SET
    isi = EXCLUDED.isi, divalidasi = EXCLUDED.divalidasi, divalidasi_at = EXCLUDED.divalidasi_at, updated_at = now();

-- name: HasilLabSejak :many
SELECT encounter_id, isi FROM hasil_lab WHERE visited_at >= @sejak;
