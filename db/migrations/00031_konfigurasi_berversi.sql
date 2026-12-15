-- +goose Up
-- Konfigurasi Berversi A-Dinkes (AGENTS 8.2, 10.3, 11.3): rasio sasaran dan CBR, indikator dan target PWS, bank pertanyaan
-- SMD, jadwal siklus P1, dan versi terminologi. Setiap perubahan adalah versi baru; versi lama tidak dapat diubah atau
-- dihapus, sehingga laporan lama dapat dihitung ulang dengan nilai yang berlaku pada waktunya. Tidak ada data pasien.
CREATE TABLE konfigurasi_berversi (
    jenis         text        NOT NULL CHECK (jenis IN ('sasaran', 'indikator_pws', 'smd_pertanyaan', 'terminologi', 'jadwal_p1')),
    kunci         text        NOT NULL CHECK (kunci ~ '^[a-z0-9_]{2,40}$'),
    versi         integer     NOT NULL CHECK (versi >= 1),
    berlaku_mulai date        NOT NULL,
    nilai         jsonb       NOT NULL,
    alasan        text        NOT NULL,
    dibuat_oleh   text        NOT NULL,
    dibuat_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (jenis, kunci, versi)
);
CREATE INDEX konfigurasi_berlaku ON konfigurasi_berversi (jenis, kunci, berlaku_mulai);

CREATE TRIGGER konfigurasi_tetap BEFORE UPDATE OR DELETE ON konfigurasi_berversi FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER konfigurasi_tanpa_truncate BEFORE TRUNCATE ON konfigurasi_berversi FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Seed hanya untuk nilai yang tertulis eksplisit di PRD/AGENTS: Sasaran Bumil Risti = 20% x Sasaran Bumil (PRD 4.D.6) dan
-- pengingat siklus P1 default Juli sampai Agustus (AGENTS 8.1). CBR dan pengali lain menunggu penetapan Dinkes.
INSERT INTO konfigurasi_berversi (jenis, kunci, versi, berlaku_mulai, nilai, alasan, dibuat_oleh) VALUES
    ('sasaran', 'persen_bumil_risti', 1, DATE '2026-01-01', '{"nilai": "20", "satuan": "persen"}', 'PRD 4.D.6: Sasaran Bumil Risti = 20% x Sasaran Bumil', 'seed'),
    ('jadwal_p1', 'siklus_p1', 1, DATE '2026-01-01', '{"bulan_mulai": "7", "bulan_selesai": "8"}', 'AGENTS 8.1: pengingat siklus P1 default Juli sampai Agustus', 'seed');

-- +goose Down
DROP TABLE IF EXISTS konfigurasi_berversi;