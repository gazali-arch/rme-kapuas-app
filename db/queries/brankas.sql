-- name: TambahDokumenBrankas :exec
INSERT INTO brankas_dokumen (id, kategori, nama_berkas, tipe, ukuran, sha256, periode, diunggah_oleh, diunggah_oleh_id, diunggah_at)
VALUES (@id::uuid, @kategori, @nama_berkas, @tipe, @ukuran, @sha256, @periode, @diunggah_oleh, NULLIF(@diunggah_oleh_id::text, '')::uuid, @diunggah_at);

-- name: DaftarDokumenBrankas :many
SELECT id::text AS id, kategori, nama_berkas, tipe, ukuran, sha256, periode, diunggah_oleh, coalesce(diunggah_oleh_id::text, '')::text AS diunggah_oleh_id, diunggah_at, dibatalkan_at, coalesce(alasan_batal, '')::text AS alasan_batal
  FROM brankas_dokumen WHERE diunggah_at >= @sejak ORDER BY diunggah_at DESC, id;

-- name: BatalkanDokumenBrankas :execrows
UPDATE brankas_dokumen SET dibatalkan_at = @dibatalkan_at, dibatalkan_oleh = @dibatalkan_oleh, alasan_batal = @alasan_batal
 WHERE id = @id::uuid AND dibatalkan_at IS NULL;