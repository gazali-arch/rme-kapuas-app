-- Pustu/UPKDK tahap 1 (PRD 3.2): kunjungan di titik layanan jejaring desa dan penugasan nakes Pustu ke satu desa.
-- +goose Up
-- ID titik layanan (Pustu, Polindes, Poskesdes; data/wilayah/upkdk.csv). Kosong untuk layanan di gedung Puskesmas.
ALTER TABLE encounters ADD COLUMN titik_layanan text NOT NULL DEFAULT '';
-- Kode desa penugasan untuk peran nakes_pustu (satu akun per nakes, ditugaskan ke satu desa). Kosong untuk peran lain.
ALTER TABLE user_roles ADD COLUMN desa_kode text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE user_roles DROP COLUMN IF EXISTS desa_kode;
ALTER TABLE encounters DROP COLUMN IF EXISTS titik_layanan;
