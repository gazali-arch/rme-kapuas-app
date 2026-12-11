-- name: SimpanPemeriksaan :exec
-- Database menolak perubahan setelah selesai (trigger pemeriksaan_kunci).
INSERT INTO pemeriksaan (encounter_id, visited_at, isi, selesai, selesai_at)
VALUES (@encounter_id, @visited_at, @isi, @selesai, @selesai_at)
ON CONFLICT (encounter_id) DO UPDATE SET
    isi = EXCLUDED.isi, selesai = EXCLUDED.selesai, selesai_at = EXCLUDED.selesai_at, updated_at = now();

-- name: PemeriksaanSejak :many
SELECT encounter_id, isi, selesai, selesai_at FROM pemeriksaan WHERE visited_at >= @sejak ORDER BY visited_at;
