-- name: QueryLambat :many
-- Query paling lambat dari pg_stat_statements; kosong bila ekstensi tidak tersedia.
SELECT * FROM kesehatan_query_lambat(@batas::int);

-- name: CatatUjiRestore :exec
INSERT INTO uji_restore_backup (diuji_pada, hasil, catatan, dicatat_oleh) VALUES (@diuji_pada, @hasil, @catatan, @dicatat_oleh);

-- name: UjiRestoreTerbaru :many
SELECT diuji_pada, hasil, catatan, dicatat_oleh, dicatat_at FROM uji_restore_backup ORDER BY diuji_pada DESC, id DESC LIMIT @batas;