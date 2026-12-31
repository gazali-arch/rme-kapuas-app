-- name: DaftarkanDokumenTerbit :exec
-- Mencatat ringkasan publik dokumen yang QR-nya dicetak. Idempoten per kode: cetak ulang tidak mengubah ringkasan.
-- Dua perubahan yang diizinkan pada kode yang sudah ada: status SAH menjadi DIBATALKAN/DIGANTI (dokumen dicetak ulang
-- setelah dibatalkan; tidak pernah kembali ke SAH), dan tanda tangan dilengkapi sekali (dicetak sebelum ditandatangani).
INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, nama_samar, ditandatangani, penandatangan,
                            peran, waktu, sidik_sah, kunci_versi, status, status_at, alasan_status)
VALUES (@kode, @jenis, @nomor, @facility_id, @judul, @faskes, @terbit_at, @nama_samar, @ditandatangani, @penandatangan,
        @peran, @waktu, @sidik_sah, @kunci_versi, @status, @status_at, @alasan_status)
ON CONFLICT (kode) DO UPDATE SET
    status = CASE WHEN dokumen_terbit.status = 'SAH' THEN EXCLUDED.status ELSE dokumen_terbit.status END,
    status_at = CASE WHEN dokumen_terbit.status = 'SAH' AND EXCLUDED.status <> 'SAH' THEN EXCLUDED.status_at ELSE dokumen_terbit.status_at END,
    alasan_status = CASE WHEN dokumen_terbit.status = 'SAH' AND EXCLUDED.status <> 'SAH' THEN EXCLUDED.alasan_status ELSE dokumen_terbit.alasan_status END,
    ditandatangani = dokumen_terbit.ditandatangani OR EXCLUDED.ditandatangani,
    penandatangan = CASE WHEN NOT dokumen_terbit.ditandatangani AND EXCLUDED.ditandatangani THEN EXCLUDED.penandatangan ELSE dokumen_terbit.penandatangan END,
    peran = CASE WHEN NOT dokumen_terbit.ditandatangani AND EXCLUDED.ditandatangani THEN EXCLUDED.peran ELSE dokumen_terbit.peran END,
    waktu = CASE WHEN NOT dokumen_terbit.ditandatangani AND EXCLUDED.ditandatangani THEN EXCLUDED.waktu ELSE dokumen_terbit.waktu END,
    sidik_sah = CASE WHEN NOT dokumen_terbit.ditandatangani AND EXCLUDED.ditandatangani THEN EXCLUDED.sidik_sah ELSE dokumen_terbit.sidik_sah END
 WHERE (dokumen_terbit.status = 'SAH' AND EXCLUDED.status <> 'SAH')
    OR (NOT dokumen_terbit.ditandatangani AND EXCLUDED.ditandatangani);

-- name: CariDokumenTerbit :one
SELECT kode, jenis, nomor, facility_id, judul, faskes, terbit_at, nama_samar, ditandatangani, penandatangan, peran, waktu,
       sidik_sah, kunci_versi, status, status_at, alasan_status
  FROM dokumen_terbit
 WHERE kode = @kode;

-- name: UbahStatusDokumenTerbit :execrows
-- Berlaku untuk semua kode (versi cetak) milik dokumen itu. Nol baris (dokumen belum pernah dicetak, atau sudah tidak
-- SAH) bukan galat.
UPDATE dokumen_terbit
   SET status = @status, status_at = @status_at, alasan_status = @alasan_status
 WHERE jenis = @jenis AND nomor = @nomor AND facility_id = @facility_id AND status = 'SAH';
