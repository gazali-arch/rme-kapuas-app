-- name: SimpanKlaimRanap :exec
-- Database menolak perubahan setelah klaim ditandai siap (trigger klaim_ranap_kunci).
INSERT INTO klaim_ranap (rawat_id, facility_id, isi, siap, siap_at)
VALUES (@rawat_id, @facility_id, @isi, @siap, @siap_at)
ON CONFLICT (rawat_id) DO UPDATE SET
    isi = EXCLUDED.isi, siap = EXCLUDED.siap, siap_at = EXCLUDED.siap_at, updated_at = now();

-- name: KlaimRanapSemua :many
SELECT rawat_id, isi FROM klaim_ranap ORDER BY rawat_id;
