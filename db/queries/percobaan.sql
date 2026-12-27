-- name: BacaPercobaan :one
SELECT jumlah, sampai FROM percobaan_gagal WHERE jenis = @jenis AND kunci_hash = @kunci_hash;

-- name: CatatPercobaan :one
-- Atomik: satu kegagalan lagi. Baris yang jendelanya sudah lewat (sampai < @sekarang) mulai lagi dari 1, sama dengan
-- pembatas di memori. Jendela diperpanjang pada setiap kegagalan.
INSERT INTO percobaan_gagal (jenis, kunci_hash, jumlah, sampai, diubah_at)
VALUES (@jenis, @kunci_hash, 1, @sampai::timestamptz, @sekarang::timestamptz)
ON CONFLICT (jenis, kunci_hash) DO UPDATE
   SET jumlah = CASE WHEN percobaan_gagal.sampai < @sekarang::timestamptz THEN 1 ELSE percobaan_gagal.jumlah + 1 END,
       sampai = @sampai::timestamptz,
       diubah_at = @sekarang::timestamptz
RETURNING jumlah;

-- name: ResetPercobaan :exec
-- Setelah berhasil: hitungan dikosongkan dan jendela ditutup (tanpa DELETE agar tidak membuka hak hapus lebih luas).
UPDATE percobaan_gagal SET jumlah = 0, sampai = @sekarang::timestamptz, diubah_at = @sekarang::timestamptz
 WHERE jenis = @jenis AND kunci_hash = @kunci_hash;

-- name: BersihkanPercobaan :one
-- Fungsi SECURITY DEFINER menghapus paling banyak 1000 baris yang jendelanya lewat sebelum @sebelum (dan lebih dari satu jam
-- yang lalu). Mengembalikan jumlah baris yang dihapus; panggil lagi selama hasilnya 1000.
SELECT percobaan_gagal_bersihkan(@sebelum::timestamptz)::bigint AS dihapus;
