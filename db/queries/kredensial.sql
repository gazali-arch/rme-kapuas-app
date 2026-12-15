-- name: SimpanKredensialBridging :exec
-- Satu baris per Puskesmas dan jenis; menyimpan ulang mengganti sandi lama (riwayat di audit_logs).
INSERT INTO kredensial_bridging (facility_id, jenis, sandi, diubah_at, diubah_oleh, berlaku_sampai)
VALUES (@facility_id, @jenis, @sandi, @diubah_at, @diubah_oleh, @berlaku_sampai)
ON CONFLICT (facility_id, jenis) DO UPDATE
   SET sandi = EXCLUDED.sandi, diubah_at = EXCLUDED.diubah_at, diubah_oleh = EXCLUDED.diubah_oleh, berlaku_sampai = EXCLUDED.berlaku_sampai;

-- name: SemuaKredensialBridging :many
SELECT facility_id, jenis, sandi, diubah_at, diubah_oleh, berlaku_sampai
  FROM kredensial_bridging ORDER BY facility_id, jenis;
