-- name: SimpanOutbox :exec
-- Menyisipkan pekerjaan baru atau memperbarui status dan isinya (kunci utama memuat created_at).
INSERT INTO outbox_jobs (id, created_at, facility_id, jenis, kunci, status, berikut_at, isi)
VALUES (@id, @created_at, @facility_id, @jenis, @kunci, @status, @berikut_at, @isi)
ON CONFLICT (id, created_at) DO UPDATE SET
    status = EXCLUDED.status, berikut_at = EXCLUDED.berikut_at, isi = EXCLUDED.isi, updated_at = now();

-- name: OutboxDimuat :many
-- Pekerjaan yang belum final, ditambah semua yang dibuat sejak batas jendela.
SELECT id, isi FROM outbox_jobs WHERE status <> 'BERHASIL' OR created_at >= @sejak ORDER BY created_at, id;
