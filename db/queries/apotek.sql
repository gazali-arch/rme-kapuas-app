-- name: SemuaStokObat :many
SELECT id, facility_id, kfa_kode, nama, batch, ed, jumlah, lokasi FROM stok_obat ORDER BY facility_id, kfa_kode, ed, id;

-- name: AdaStokObat :one
SELECT EXISTS (SELECT 1 FROM stok_obat)::bool;

-- name: TambahStokObat :one
-- Penerimaan stok (dan data contoh). Mutasi MASUK dicatat terpisah.
INSERT INTO stok_obat (facility_id, kfa_kode, nama, batch, ed, jumlah, lokasi)
VALUES (@facility_id, @kfa_kode, @nama, @batch, @ed, @jumlah, @lokasi)
RETURNING id;

-- name: KurangiStokObat :one
-- Memotong stok satu batch di satu lokasi bila cukup; baris terkunci sampai transaksi selesai.
UPDATE stok_obat SET jumlah = jumlah - @jumlah, updated_at = now()
 WHERE id = @id AND facility_id = @facility_id AND lokasi = @lokasi AND jumlah >= @jumlah
RETURNING jumlah;

-- name: KunciBatchStok :many
-- Mengunci beberapa batch satu lokasi menurut urutan baku ED lalu ID sebelum dipotong. Jalur yang mengunci lebih dari satu batch
-- stok Puskesmas (penyerahan, penerimaan retur, SBBK masuk dan koreksinya, kirim distribusi) memakai urutan ini, sehingga dua
-- transaksi tidak saling menunggu dalam lingkaran. Jalur stok GFK dan sub-stok desa tidak termasuk.
SELECT id FROM stok_obat WHERE id = ANY(@ids::bigint[]) AND facility_id = @facility_id AND lokasi = @lokasi ORDER BY ed, id FOR UPDATE;

-- name: KunciBatchPasangan :many
-- Mengunci batch yang sudah ada (pasangan kode KFA dan nomor batch, ditulis "kfa|batch") di satu lokasi menurut urutan baku
-- ED lalu ID. Dipakai penerimaan SBBK agar tidak saling menunggu dengan penyerahan dan penerimaan retur yang mengunci batch
-- yang sama menurut urutan itu.
SELECT id FROM stok_obat
 WHERE facility_id = @facility_id AND lokasi = @lokasi AND kfa_kode || '|' || batch = ANY(@kunci::text[])
 ORDER BY ed, id FOR UPDATE;

-- name: CatatMutasiStok :exec
INSERT INTO mutasi_stok (stok_id, facility_id, encounter_id, jumlah, jenis, oleh, keterangan)
VALUES (@stok_id, @facility_id, @encounter_id, @jumlah, @jenis, @oleh, @keterangan);

-- name: SimpanPenyerahanObat :exec
INSERT INTO penyerahan_obat (encounter_id, visited_at, facility_id, isi, diserahkan_oleh, diserahkan_at)
VALUES (@encounter_id, @visited_at, @facility_id, @isi, @diserahkan_oleh, @diserahkan_at);

-- name: PenyerahanObatSejak :many
SELECT encounter_id, isi FROM penyerahan_obat WHERE visited_at >= @sejak;

-- name: CariBatchObat :one
-- Mengunci batch yang sama (Puskesmas, lokasi, obat, nomor batch) selama transaksi penerimaan atau perpindahan.
SELECT id, nama, ed, jumlah FROM stok_obat
 WHERE facility_id = @facility_id AND lokasi = @lokasi AND kfa_kode = @kfa_kode AND batch = @batch FOR UPDATE;

-- name: TambahJumlahStok :one
UPDATE stok_obat SET jumlah = jumlah + @tambah, updated_at = now() WHERE id = @id AND facility_id = @facility_id
RETURNING jumlah;

-- name: SetJumlahStok :one
-- Koreksi stok opname dengan penguncian optimis: hanya berhasil bila jumlah di database masih sama dengan yang dilihat.
UPDATE stok_obat SET jumlah = @baru, updated_at = now() WHERE id = @id AND facility_id = @facility_id AND jumlah = @lama
RETURNING id;

-- name: EditCepatStokObat :one
-- Edit cepat nama obat, kode KFA, dan jumlah fisik dengan penguncian optimis pada jumlah lama (khusus stok utama, bukan Pustu/transit).
UPDATE stok_obat SET nama = @nama, kfa_kode = @kfa_kode, jumlah = @baru, updated_at = now()
 WHERE id = @id AND facility_id = @facility_id AND lokasi = '' AND jumlah = @lama
RETURNING id;

-- name: MutasiStokTerbaru :many
SELECT m.id, s.kfa_kode, s.nama, s.batch, m.jumlah, m.jenis, m.oleh, coalesce(m.keterangan, '')::text AS keterangan,
       coalesce(m.encounter_id, '')::text AS encounter_id, m.waktu
  FROM mutasi_stok m JOIN stok_obat s ON s.id = m.stok_id
 WHERE m.facility_id = @facility_id AND m.waktu >= @sejak
 ORDER BY m.waktu DESC, m.id DESC
 LIMIT @batas;

-- name: RekapMutasiObat :many
-- Rekap LPLPO: mutasi per obat di dalam bulan laporan, dan jumlah mutasi sesudah bulan itu (untuk menghitung mundur
-- sisa stok akhir bulan dari stok sekarang). Filter waktu wajib.
SELECT s.kfa_kode, min(s.nama)::text AS nama,
       coalesce(sum(m.jumlah) FILTER (WHERE m.waktu < @akhir AND m.jenis = 'MASUK'), 0)::bigint AS masuk,
       coalesce(sum(m.jumlah) FILTER (WHERE m.waktu < @akhir AND m.jenis = 'KELUAR_RESEP'), 0)::bigint AS keluar_resep,
       coalesce(sum(m.jumlah) FILTER (WHERE m.waktu < @akhir AND m.jenis = 'KELUAR_ED'), 0)::bigint AS keluar_ed,
       coalesce(sum(m.jumlah) FILTER (WHERE m.waktu < @akhir AND m.jenis = 'KOREKSI'), 0)::bigint AS koreksi,
       coalesce(sum(m.jumlah) FILTER (WHERE m.waktu < @akhir AND m.jenis = 'MASUK_RETUR'), 0)::bigint AS masuk_retur,
       coalesce(sum(m.jumlah) FILTER (WHERE m.waktu >= @akhir), 0)::bigint AS sesudah
  FROM mutasi_stok m JOIN stok_obat s ON s.id = m.stok_id
 WHERE m.facility_id = @facility_id AND m.waktu >= @awal
 GROUP BY s.kfa_kode
 ORDER BY s.kfa_kode;

-- name: RekapPemakaianStok :many
-- Pemakaian bersih: obat keluar untuk resep dikurangi obat layak yang kembali lewat retur rawat inap (MASUK_RETUR) pada rentang
-- yang sama. Nilai bertanda dan tidak dipotong di 0, supaya jumlah dua rentang berurutan selalu sama dengan rentang gabungan
-- (retur awal bulan atas penyerahan akhir bulan lalu dapat membuat satu bulan bernilai negatif).
SELECT s.kfa_kode, min(s.nama)::text AS nama,
       (coalesce(sum(-m.jumlah) FILTER (WHERE m.jenis = 'KELUAR_RESEP' AND m.jumlah < 0), 0)
        - coalesce(sum(m.jumlah) FILTER (WHERE m.jenis = 'MASUK_RETUR' AND m.jumlah > 0), 0))::bigint AS jumlah
  FROM mutasi_stok m JOIN stok_obat s ON s.id = m.stok_id
 WHERE m.facility_id = @facility_id AND m.waktu >= @sejak AND m.waktu <= @sampai
   AND m.jenis IN ('KELUAR_RESEP', 'MASUK_RETUR')
 GROUP BY s.kfa_kode
 ORDER BY s.kfa_kode;

-- name: SimpanDistribusiObat :exec
INSERT INTO distribusi_obat (id, facility_id, desa_kode, status, isi, dikirim_oleh, dikirim_at)
VALUES (@id, @facility_id, @desa_kode, 'DIKIRIM', @isi, @dikirim_oleh, @dikirim_at);

-- name: TerimaDistribusiObat :execrows
-- Serah terima: hanya distribusi yang masih DIKIRIM.
UPDATE distribusi_obat SET status = 'DITERIMA', diterima_oleh = @diterima_oleh, diterima_at = @diterima_at
 WHERE id = @id AND facility_id = @facility_id AND desa_kode = @desa_kode AND status = 'DIKIRIM';

-- name: DistribusiObatSejak :many
SELECT id, facility_id, desa_kode, status, isi, dikirim_oleh, dikirim_at,
       coalesce(diterima_oleh, '')::text AS diterima_oleh, diterima_at
  FROM distribusi_obat WHERE dikirim_at >= @sejak ORDER BY dikirim_at, id;
