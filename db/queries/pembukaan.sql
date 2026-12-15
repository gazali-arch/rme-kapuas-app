-- name: BukaTutupBuku :execrows
-- Satu pembukaan aktif per Puskesmas dan periode: ditolak (0 baris) bila masih ada pembukaan yang belum ditutup dan belum lewat batas.
INSERT INTO pembukaan_tutup_buku (facility_id, periode, alasan, dibuka_oleh, dibuka_at, berlaku_sampai)
SELECT @facility_id::text, @periode::text, @alasan::text, @dibuka_oleh::text, @dibuka_at::timestamptz, @berlaku_sampai::timestamptz
 WHERE NOT EXISTS (SELECT 1 FROM pembukaan_tutup_buku
                    WHERE facility_id = @facility_id::text AND periode = @periode::text AND ditutup_at IS NULL AND berlaku_sampai > @dibuka_at::timestamptz);

-- name: TutupKembaliBuku :execrows
UPDATE pembukaan_tutup_buku SET ditutup_at = @ditutup_at, ditutup_oleh = @ditutup_oleh
 WHERE facility_id = @facility_id AND periode = @periode AND ditutup_at IS NULL AND berlaku_sampai > @ditutup_at;

-- name: PembukaanTutupBukuSejak :many
SELECT id, facility_id, periode, alasan, dibuka_oleh, dibuka_at, berlaku_sampai, ditutup_at, ditutup_oleh
  FROM pembukaan_tutup_buku WHERE dibuka_at >= @sejak ORDER BY dibuka_at, id;