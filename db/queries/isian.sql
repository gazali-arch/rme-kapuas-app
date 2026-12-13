-- name: SimpanIsianLaporan :exec
INSERT INTO isian_laporan (facility_id, formulir, periode, kunci, baru, lama, diisi_oleh)
VALUES (@facility_id, @formulir, @periode, @kunci, @baru, @lama, @diisi_oleh)
ON CONFLICT (facility_id, formulir, periode, kunci) DO UPDATE SET
    baru = EXCLUDED.baru, lama = EXCLUDED.lama, diisi_oleh = EXCLUDED.diisi_oleh, updated_at = now();

-- name: IsianLaporanSejak :many
SELECT facility_id, formulir, periode, kunci, baru, lama, diisi_oleh FROM isian_laporan WHERE periode >= @periode;
