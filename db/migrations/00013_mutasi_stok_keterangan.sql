-- +goose Up
-- Penerimaan stok dan stok opname: mutasi mencatat keterangan (sumber dan nomor dokumen penerimaan, atau alasan
-- koreksi) serta jenis KELUAR_ED untuk obat kedaluwarsa yang dikeluarkan dan dikembalikan ke GFK.
ALTER TABLE mutasi_stok ADD COLUMN keterangan text;
ALTER TABLE mutasi_stok DROP CONSTRAINT mutasi_stok_jenis_check;
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_jenis_check CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI', 'KELUAR_ED'));

-- +goose Down
ALTER TABLE mutasi_stok DROP CONSTRAINT mutasi_stok_jenis_check;
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_jenis_check CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI'));
ALTER TABLE mutasi_stok DROP COLUMN IF EXISTS keterangan;
