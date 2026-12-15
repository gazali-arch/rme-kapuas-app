-- +goose Up
-- Ambang peringatan dini SKDR sebagai jenis Konfigurasi Berversi baru (A-Dinkes, Peringatan Dini). Ambang jumlah kasus atau
-- kematian per minggu per Puskesmas ditetapkan Dinkes dan berversi; tidak ditulis tetap di kode.
ALTER TABLE konfigurasi_berversi DROP CONSTRAINT konfigurasi_berversi_jenis_check;
ALTER TABLE konfigurasi_berversi ADD CONSTRAINT konfigurasi_berversi_jenis_check
    CHECK (jenis IN ('sasaran', 'indikator_pws', 'smd_pertanyaan', 'terminologi', 'jadwal_p1', 'ambang_skdr'));

-- +goose Down
ALTER TABLE konfigurasi_berversi DROP CONSTRAINT konfigurasi_berversi_jenis_check;
-- NOT VALID: versi ambang_skdr yang sudah tercatat (append-only) tidak dihapus saat turun.
ALTER TABLE konfigurasi_berversi ADD CONSTRAINT konfigurasi_berversi_jenis_check
    CHECK (jenis IN ('sasaran', 'indikator_pws', 'smd_pertanyaan', 'terminologi', 'jadwal_p1')) NOT VALID;