-- name: DaftarkanDokumenTerbit :exec
-- Mencatat ringkasan publik dokumen yang QR-nya dicetak. Idempoten per kode: cetak ulang tidak mengubah ringkasan.
-- Satu-satunya perubahan pada kode yang sudah ada: status SAH boleh menjadi DIBATALKAN/DIGANTI (misalnya dokumen
-- dicetak ulang setelah dibatalkan); status tidak pernah kembali ke SAH.
INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, nama_samar, ditandatangani, penandatangan,
                            peran, waktu, sidik_sah, kunci_versi, status, status_at, alasan_status)
VALUES (@kode, @jenis, @nomor, @facility_id, @judul, @faskes, @terbit_at, @nama_samar, @ditandatangani, @penandatangan,
        @peran, @waktu, @sidik_sah, @kunci_versi, @status, @status_at, @alasan_status)
ON CONFLICT (kode) DO UPDATE SET
    status = EXCLUDED.status, status_at = EXCLUDED.status_at, alasan_status = EXCLUDED.alasan_status
 WHERE dokumen_terbit.status = 'SAH' AND EXCLUDED.status <> 'SAH';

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
