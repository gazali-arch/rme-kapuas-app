-- name: SimpanRawatInap :exec
-- Database menolak perubahan setelah pasien pulang (trigger rawat_inap_kunci).
INSERT INTO rawat_inap (id, nomor, facility_id, patient_id, asal_encounter_id, masuk_at, isi, pulang, pulang_at)
VALUES (@id, @nomor, @facility_id, @patient_id, @asal_encounter_id, @masuk_at, @isi, @pulang, @pulang_at)
ON CONFLICT (id) DO UPDATE SET
    isi = EXCLUDED.isi, pulang = EXCLUDED.pulang, pulang_at = EXCLUDED.pulang_at, updated_at = now();

-- name: RawatInapSejak :many
-- Pasien yang masih dirawat, ditambah yang masuk sejak batas jendela memori.
SELECT id, isi FROM rawat_inap WHERE pulang = false OR masuk_at >= @sejak ORDER BY masuk_at, id;

-- name: NomorRawatInapTerakhir :one
SELECT coalesce(max(nomor), 0)::integer AS terakhir FROM rawat_inap;
