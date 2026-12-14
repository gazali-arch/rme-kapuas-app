-- name: SimpanRevisiRencana :exec
-- Revisi baru saja; revisi yang sudah ada ditolak oleh kunci utama dan trigger (append-only).
INSERT INTO rencana_puskesmas_revisi (facility_id, tahun, versi, status, isi, oleh, dibuat_at)
VALUES (@facility_id, @tahun, @versi, @status, @isi, @oleh, @dibuat_at);

-- name: RevisiRencanaTerakhir :many
-- Revisi terakhir setiap dokumen (satu Puskesmas, satu tahun rencana).
SELECT DISTINCT ON (facility_id, tahun) facility_id, tahun, versi, isi
  FROM rencana_puskesmas_revisi
 ORDER BY facility_id, tahun, versi DESC;

-- name: SimpanRevisiLokmin :exec
-- Revisi baru saja (append-only).
INSERT INTO lokmin_revisi (facility_id, id, versi, status, waktu, isi, oleh, dibuat_at)
VALUES (@facility_id, @id, @versi, @status, @waktu, @isi, @oleh, @dibuat_at);

-- name: RevisiLokminTerakhir :many
-- Revisi terakhir setiap notulen.
SELECT DISTINCT ON (facility_id, id) facility_id, id, isi
  FROM lokmin_revisi
 ORDER BY facility_id, id, versi DESC;
