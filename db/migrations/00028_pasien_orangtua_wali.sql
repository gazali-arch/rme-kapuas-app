-- +goose Up
-- Data orang tua/wali sasaran (ASIK 3.5.0, Update Pencatatan Data Orangtua/Wali): sasaran tanpa NIK wajib mengisi
-- salah satu data ibu kandung atau wali; NIK ibu kandung dipakai juga untuk mencari anak-anaknya.
ALTER TABLE patients
    ADD COLUMN nik_ibu text CHECK (nik_ibu IS NULL OR nik_ibu ~ '^[0-9]{16}$'),
    ADD COLUMN nama_ibu text,
    ADD COLUMN nama_wali text;
CREATE INDEX patients_nik_ibu ON patients (nik_ibu) WHERE nik_ibu IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS patients_nik_ibu;
ALTER TABLE patients DROP COLUMN IF EXISTS nama_wali, DROP COLUMN IF EXISTS nama_ibu, DROP COLUMN IF EXISTS nik_ibu;
