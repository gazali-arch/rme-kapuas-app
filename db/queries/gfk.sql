-- name: KunciNomorSBBK :exec
-- Menyerialkan pembuatan SBBK agar nomor urut tidak ganda; kunci dilepas saat transaksi selesai.
SELECT pg_advisory_xact_lock(740201);

-- name: NomorSBBKBerikut :one
SELECT (coalesce(max(urut), 0) + 1)::int AS urut FROM sbbk WHERE tahun = @tahun;

-- name: SimpanSBBK :exec
INSERT INTO sbbk (nomor, tahun, urut, asal, tujuan, dibuat_at, oleh, item)
VALUES (@nomor, @tahun, @urut, @asal, @tujuan, @dibuat_at, @oleh, @item);

-- name: SBBKSejak :many
SELECT nomor, asal, tujuan, dibuat_at, oleh, item FROM sbbk WHERE dibuat_at >= @sejak ORDER BY dibuat_at DESC, id DESC;

-- name: SBBKByNomor :one
SELECT nomor, asal, tujuan, dibuat_at, oleh, item FROM sbbk WHERE nomor = @nomor;
