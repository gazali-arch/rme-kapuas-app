-- name: SimpanTutupBuku :execrows
-- Sekali saja per Puskesmas dan periode; baris yang sudah ada tidak berubah (trigger menolak UPDATE).
INSERT INTO tutup_buku (facility_id, periode, status, oleh, dikunci_at, isi)
VALUES (@facility_id, @periode, @status, @oleh, @dikunci_at, @isi)
ON CONFLICT (facility_id, periode) DO NOTHING;

-- name: TutupBukuSejak :many
SELECT facility_id, periode, status, oleh, dikunci_at, isi FROM tutup_buku WHERE periode >= @periode;
