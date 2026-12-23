-- +goose Up
-- Alur pengajuan LPLPO dua langkah Puskesmas -> GFK (keputusan Zali #3B).
-- Apoteker Puskesmas mengajukan LPLPO bulanan (DIAJUKAN); GFK meninjau, menyesuaikan jumlah bila perlu,
-- lalu menyetujui (DISETUJUI) sebagai dasar pengisian otomatis SBBK. Tidak ada data pasien di tabel ini.
CREATE TABLE lplpo_pengajuan (
    id             bigserial   PRIMARY KEY,
    facility_id    text        NOT NULL REFERENCES facilities (id),
    bulan          text        NOT NULL CHECK (bulan ~ '^[0-9]{4}-[0-9]{2}$'),
    status         text        NOT NULL CHECK (status IN ('DIAJUKAN', 'DISETUJUI')),
    item           jsonb       NOT NULL,
    catatan_unit   text        NOT NULL DEFAULT '',
    catatan_gfk    text        NOT NULL DEFAULT '',
    diajukan_oleh  text        NOT NULL,
    diajukan_at    timestamptz NOT NULL,
    disetujui_oleh text        NOT NULL DEFAULT '',
    disetujui_at   timestamptz,
    UNIQUE (facility_id, bulan)
);
CREATE INDEX lplpo_pengajuan_bulan ON lplpo_pengajuan (bulan, status);

CREATE TRIGGER lplpo_pengajuan_tanpa_hapus BEFORE DELETE ON lplpo_pengajuan FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER lplpo_pengajuan_tanpa_truncate BEFORE TRUNCATE ON lplpo_pengajuan FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS lplpo_pengajuan;
