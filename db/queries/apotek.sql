-- name: SemuaStokObat :many
SELECT id, facility_id, kfa_kode, nama, batch, ed, jumlah FROM stok_obat ORDER BY facility_id, kfa_kode, ed, id;

-- name: AdaStokObat :one
SELECT EXISTS (SELECT 1 FROM stok_obat)::bool;

-- name: TambahStokObat :one
-- Penerimaan stok (dan data contoh). Mutasi MASUK dicatat terpisah.
INSERT INTO stok_obat (facility_id, kfa_kode, nama, batch, ed, jumlah)
VALUES (@facility_id, @kfa_kode, @nama, @batch, @ed, @jumlah)
RETURNING id;

-- name: KurangiStokObat :one
-- Memotong stok satu batch bila cukup; baris terkunci sampai transaksi selesai.
UPDATE stok_obat SET jumlah = jumlah - @jumlah, updated_at = now()
 WHERE id = @id AND facility_id = @facility_id AND jumlah >= @jumlah
RETURNING jumlah;

-- name: CatatMutasiStok :exec
INSERT INTO mutasi_stok (stok_id, facility_id, encounter_id, jumlah, jenis, oleh)
VALUES (@stok_id, @facility_id, @encounter_id, @jumlah, @jenis, @oleh);

-- name: SimpanPenyerahanObat :exec
INSERT INTO penyerahan_obat (encounter_id, visited_at, facility_id, isi, diserahkan_oleh, diserahkan_at)
VALUES (@encounter_id, @visited_at, @facility_id, @isi, @diserahkan_oleh, @diserahkan_at);

-- name: PenyerahanObatSejak :many
SELECT encounter_id, isi FROM penyerahan_obat WHERE visited_at >= @sejak;
