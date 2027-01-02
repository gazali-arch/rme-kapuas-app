-- name: BukaTagihanRanap :execrows
-- Idempoten: tagihan yang sudah ada tidak berubah (nol baris bukan galat). Tagihan dibuka hanya oleh aplikasi setelah
-- pasien pulang; database menolak status selain BELUM atau DITANGGUNG_JKN saat penyisipan.
INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, status, items, total, dibuka_at, diubah_at)
VALUES (@rawat_id, @facility_id, @patient_id, @penjamin, @status, @items, @total, @dibuka_at, @dibuka_at)
ON CONFLICT (rawat_id) DO NOTHING;

-- name: TagihanRanapByID :one
SELECT rawat_id, facility_id, patient_id, penjamin, status, items, total, metode, nomor_kuitansi, dibayar_at, batal, versi, dibuka_at, diubah_at
  FROM tagihan_ranap
 WHERE rawat_id = @rawat_id;

-- name: KunciTagihanRanap :one
-- Membaca dan mengunci baris sampai transaksi selesai (baca-ubah-tulis tanpa balapan antarkasir).
SELECT rawat_id, facility_id, patient_id, penjamin, status, items, total, metode, nomor_kuitansi, dibayar_at, batal, versi, dibuka_at, diubah_at
  FROM tagihan_ranap
 WHERE rawat_id = @rawat_id
   FOR UPDATE;

-- name: TagihanRanapUnit :many
-- Tagihan milik satu Puskesmas menurut daftar ID rawat inap (daftar kerja Kasir). Filter facility_id menjaga isolasi antarunit.
SELECT rawat_id, facility_id, patient_id, penjamin, status, items, total, metode, nomor_kuitansi, dibayar_at, batal, versi, dibuka_at, diubah_at
  FROM tagihan_ranap
 WHERE facility_id = @facility_id
   AND rawat_id = ANY(@rawat_ids::text[]);

-- name: UbahTagihanRanap :one
-- Tanpa baris (ErrNoRows) berarti versi sudah berubah; pemanggil sudah memegang kunci baris, jadi itu hanya terjadi bila
-- versi yang dibaca tidak cocok. Mengembalikan dibayar_at karena trigger menimpanya dengan jam database saat LUNAS.
UPDATE tagihan_ranap
   SET status = @status, items = @items, total = @total, metode = @metode, nomor_kuitansi = @nomor_kuitansi,
       dibayar_at = @dibayar_at, batal = @batal, versi = @versi_baru, diubah_at = @diubah_at
 WHERE rawat_id = @rawat_id AND versi = @versi_lama
RETURNING dibayar_at;

-- name: NomorKuitansiRanapBerikut :one
-- Menaikkan penghitung nomor kuitansi atomik per Puskesmas dan bulan (periode yyyymm WIB). Dipanggil di dalam transaksi
-- pembayaran: bila transaksi dibatalkan, penghitung ikut kembali.
INSERT INTO nomor_kuitansi_ranap (facility_id, periode, terakhir)
VALUES (@facility_id, @periode, 1)
ON CONFLICT (facility_id, periode) DO UPDATE SET terakhir = nomor_kuitansi_ranap.terakhir + 1
RETURNING terakhir;

-- name: TagihanRanapByNomor :one
-- Tagihan LUNAS menurut nomor kuitansi aktif (verifikasi QR publik setelah PIN). Nomor yang sudah dibatalkan tidak ada di
-- kolom nomor_kuitansi, jadi tidak ditemukan.
SELECT rawat_id, facility_id, patient_id, penjamin, status, items, total, metode, nomor_kuitansi, dibayar_at, batal, versi, dibuka_at, diubah_at
  FROM tagihan_ranap
 WHERE facility_id = @facility_id AND nomor_kuitansi = @nomor_kuitansi AND nomor_kuitansi <> '';

-- name: TagihanRanapLunasHari :many
-- Rekap kas: tagihan LUNAS yang dibayar dalam rentang waktu [dari, sampai) (batas hari WIB dihitung pemanggil).
SELECT rawat_id, facility_id, patient_id, penjamin, status, items, total, metode, nomor_kuitansi, dibayar_at, batal, versi, dibuka_at, diubah_at
  FROM tagihan_ranap
 WHERE facility_id = @facility_id AND status = 'LUNAS' AND dibayar_at >= @dari AND dibayar_at < @sampai
 ORDER BY dibayar_at, nomor_kuitansi;

-- name: TagihanRanapBatalHari :many
-- Rekap kas: tagihan yang punya paling sedikit satu catatan batal berwaktu dalam [dari, sampai). Pemanggil menghitung SEMUA
-- catatan batal dalam rentang itu (satu tagihan dapat dibatalkan lebih dari sekali dalam sehari).
SELECT rawat_id, facility_id, patient_id, penjamin, status, items, total, metode, nomor_kuitansi, dibayar_at, batal, versi, dibuka_at, diubah_at
  FROM tagihan_ranap
 WHERE facility_id = @facility_id AND batal <> '[]'::jsonb
   AND tagihan_ranap_ada_batal_antara(batal, @dari, @sampai)
 ORDER BY rawat_id;

-- name: HitungTagihanRanapJKNHari :one
-- Rekap kas (baris informasi, bukan kas): tagihan DITANGGUNG_JKN menurut tanggal dibuka (saat pasien dipulangkan, atau saat Kasir membukanya bila hook gagal), dalam [dari, sampai).
SELECT count(*) FROM tagihan_ranap
 WHERE facility_id = @facility_id AND status = 'DITANGGUNG_JKN' AND dibuka_at >= @dari AND dibuka_at < @sampai;
