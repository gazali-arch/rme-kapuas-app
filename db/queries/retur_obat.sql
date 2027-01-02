-- Retur obat rawat inap ke Apotek (migrasi 00071). Urutan kunci di semua jalur tulis: KunciReturSerah, lalu KunciReturObat,
-- lalu KunciBatchRetur. Batas jumlah dihitung database dari penyerahan_obat.isi (CekReturSerah).

-- name: KunciReturSerah :exec
-- Mengunci satu penyerahan sampai transaksi selesai.
SELECT retur_obat_ranap_kunci_ambil(@facility_id::text, @kunci_serah::text);

-- name: CekReturSerah :exec
-- Memeriksa batas jumlah penyerahan; galat check_violation bernama retur_obat_ranap_melebihi_serah atau _batch_melebihi_alokasi.
SELECT retur_obat_ranap_cek(@facility_id::text, @kunci_serah::text);

-- name: BuatReturObat :one
INSERT INTO retur_obat_ranap (facility_id, rawat_id, permintaan_id, kunci_serah, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh, diajukan_peran)
VALUES (@facility_id, @rawat_id, @permintaan_id, @kunci_serah, @alasan_kode, @alasan, @diajukan_oleh_id, @diajukan_oleh, @diajukan_peran)
RETURNING id, diajukan_at;

-- name: TambahBarisRetur :exec
INSERT INTO retur_obat_ranap_baris (retur_id, kfa_kode, nama, jumlah) VALUES (@retur_id, @kfa_kode, @nama, @jumlah);

-- name: KunciReturObat :one
-- Membaca dan mengunci satu retur (milik Puskesmas ini) untuk diputuskan.
SELECT id, facility_id, rawat_id, permintaan_id, kunci_serah, status, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh,
       diajukan_peran, diajukan_at, diputus_oleh_id, diputus_oleh, diputus_peran, diputus_at, catatan_putus
  FROM retur_obat_ranap WHERE id = @id AND facility_id = @facility_id FOR UPDATE;

-- name: BacaReturObat :one
SELECT id, facility_id, rawat_id, permintaan_id, kunci_serah, status, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh,
       diajukan_peran, diajukan_at, diputus_oleh_id, diputus_oleh, diputus_peran, diputus_at, catatan_putus
  FROM retur_obat_ranap WHERE id = @id AND facility_id = @facility_id;

-- name: ReturObatMenunggu :many
SELECT id, facility_id, rawat_id, permintaan_id, kunci_serah, status, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh,
       diajukan_peran, diajukan_at, diputus_oleh_id, diputus_oleh, diputus_peran, diputus_at, catatan_putus
  FROM retur_obat_ranap WHERE facility_id = @facility_id AND status = 'DIAJUKAN' ORDER BY diajukan_at, id LIMIT 200;

-- name: ReturObatRawat :many
SELECT id, facility_id, rawat_id, permintaan_id, kunci_serah, status, alasan_kode, alasan, diajukan_oleh_id, diajukan_oleh,
       diajukan_peran, diajukan_at, diputus_oleh_id, diputus_oleh, diputus_peran, diputus_at, catatan_putus
  FROM retur_obat_ranap WHERE facility_id = @facility_id AND rawat_id = @rawat_id ORDER BY id LIMIT 500;

-- name: BarisReturObat :many
SELECT retur_id, kfa_kode, nama, jumlah FROM retur_obat_ranap_baris WHERE retur_id = ANY(@retur_ids::bigint[]) ORDER BY retur_id, kfa_kode;

-- name: TerimaReturObat :many
SELECT id, retur_id, stok_id, kfa_kode, batch, ed, jumlah, kondisi_input, kondisi FROM retur_obat_ranap_terima
 WHERE retur_id = ANY(@retur_ids::bigint[]) ORDER BY retur_id, id;

-- name: KunciBatchRetur :many
-- Mengunci batch asal (stok Apotek) menurut urutan FEFO (ED lalu ID), sama dengan urutan penyerahan, agar tidak saling tunggu.
SELECT id, kfa_kode, batch, ed, jumlah FROM stok_obat
 WHERE id = ANY(@ids::bigint[]) AND facility_id = @facility_id AND lokasi = '' ORDER BY ed, id FOR UPDATE;

-- name: CatatTerimaRetur :one
-- kfa_kode, batch, ed, dan kondisi diisi trigger (LAYAK menjadi KEDALUWARSA bila batch sudah lewat ED menurut tanggal WIB database).
INSERT INTO retur_obat_ranap_terima (retur_id, stok_id, jumlah, kondisi_input) VALUES (@retur_id, @stok_id, @jumlah, @kondisi_input)
RETURNING id, kfa_kode, batch, ed, kondisi;

-- name: PutusReturObat :one
-- Perpindahan status DIAJUKAN ke DITERIMA, DITOLAK, atau BATAL; waktu putusan diisi jam database oleh trigger.
UPDATE retur_obat_ranap SET status = @status, diputus_oleh_id = @diputus_oleh_id, diputus_oleh = @diputus_oleh,
       diputus_peran = @diputus_peran, catatan_putus = @catatan_putus
 WHERE id = @id AND facility_id = @facility_id AND status = 'DIAJUKAN'
RETURNING diputus_at;

-- name: IsiPenyerahanRetur :one
-- Catatan penyerahan Apotek untuk satu kunci serah (JSON apotek.Penyerahan); sumber tampilan sisa retur. Batas yang mengikat
-- tetap dihitung database di CekReturSerah.
SELECT isi FROM penyerahan_obat WHERE encounter_id = @kunci_serah AND facility_id = @facility_id;

-- name: ReturDiajukanKfa :many
-- Jumlah yang sedang diajukan (menunggu Apotek) per obat pada satu penyerahan.
SELECT bl.kfa_kode, sum(bl.jumlah)::bigint AS jumlah
  FROM retur_obat_ranap h JOIN retur_obat_ranap_baris bl ON bl.retur_id = h.id
 WHERE h.facility_id = @facility_id AND h.kunci_serah = @kunci_serah AND h.status = 'DIAJUKAN'
 GROUP BY bl.kfa_kode ORDER BY bl.kfa_kode;

-- name: ReturDiterimaBatch :many
-- Jumlah yang sudah diterima fisik per obat dan batch asal pada satu penyerahan.
SELECT t.kfa_kode, t.stok_id, sum(t.jumlah)::bigint AS jumlah
  FROM retur_obat_ranap h JOIN retur_obat_ranap_terima t ON t.retur_id = h.id
 WHERE h.facility_id = @facility_id AND h.kunci_serah = @kunci_serah AND h.status = 'DITERIMA'
 GROUP BY t.kfa_kode, t.stok_id ORDER BY t.kfa_kode, t.stok_id;

-- name: ReturLayakRawat :many
-- Jumlah obat LAYAK yang sudah diterima kembali per permintaan dan obat pada satu rawatan (masukan tagihan, tahap 2b-2).
SELECT h.permintaan_id, t.kfa_kode, sum(t.jumlah)::bigint AS jumlah
  FROM retur_obat_ranap h JOIN retur_obat_ranap_terima t ON t.retur_id = h.id
 WHERE h.facility_id = @facility_id AND h.rawat_id = @rawat_id AND h.status = 'DITERIMA' AND t.kondisi = 'LAYAK'
 GROUP BY h.permintaan_id, t.kfa_kode ORDER BY h.permintaan_id, t.kfa_kode;

-- name: BarisTidakLayakUnit :many
-- Obat retur yang diterima tetapi tidak layak (RUSAK, TERBUKA, KEDALUWARSA): bahan daftar pemusnahan (berita acara di luar 2b).
-- Berhalaman menurut retur (terbaru dulu): kirim sebelum_id 0 untuk halaman pertama, lalu ID retur terkecil halaman sebelumnya.
-- Satu retur tidak pernah terpotong di tengah halaman.
WITH terpilih AS (
    SELECT DISTINCT h.id FROM retur_obat_ranap h JOIN retur_obat_ranap_terima t ON t.retur_id = h.id
     WHERE h.facility_id = @facility_id AND h.status = 'DITERIMA' AND t.kondisi <> 'LAYAK'
       AND (@sebelum_id::bigint = 0 OR h.id < @sebelum_id::bigint)
     ORDER BY h.id DESC LIMIT @batas::int
)
SELECT h.id AS retur_id, h.rawat_id, h.permintaan_id, h.diputus_at, t.kfa_kode, t.batch, t.ed, t.jumlah, t.kondisi
  FROM retur_obat_ranap h JOIN retur_obat_ranap_terima t ON t.retur_id = h.id
 WHERE h.id IN (SELECT id FROM terpilih) AND t.kondisi <> 'LAYAK'
 ORDER BY h.id DESC, t.id;
