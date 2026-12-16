-- +goose Up
-- Layanan siklus hidup Pustu (Pedoman Kerja Puskesmas Pembantu 2024; docs/catatan-pustu-pedoman.md): pengobatan, mtbs,
-- ckg, kia_kb, bayi_balita, remaja, ptm, lansia, sehat. Kosong untuk kunjungan di gedung Puskesmas dan data lama.
ALTER TABLE encounters ADD COLUMN layanan text NOT NULL DEFAULT ''
    CHECK (layanan IN ('', 'pengobatan', 'mtbs', 'ckg', 'kia_kb', 'bayi_balita', 'remaja', 'ptm', 'lansia', 'sehat'));

-- +goose Down
ALTER TABLE encounters DROP COLUMN IF EXISTS layanan;
