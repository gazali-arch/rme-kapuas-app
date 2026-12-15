-- name: SemuaKonfigurasi :many
SELECT jenis, kunci, versi, berlaku_mulai, nilai, alasan, dibuat_oleh, dibuat_at FROM konfigurasi_berversi ORDER BY jenis, kunci, versi;

-- name: SimpanKonfigurasi :one
-- Versi berikutnya dihitung di database; bentrok dua penyimpan bersamaan ditolak oleh kunci utama.
INSERT INTO konfigurasi_berversi (jenis, kunci, versi, berlaku_mulai, nilai, alasan, dibuat_oleh)
SELECT @jenis::text, @kunci::text, coalesce(max(versi), 0) + 1, @berlaku_mulai::date, @nilai::jsonb, @alasan::text, @dibuat_oleh::text
  FROM konfigurasi_berversi WHERE jenis = @jenis::text AND kunci = @kunci::text
RETURNING versi;