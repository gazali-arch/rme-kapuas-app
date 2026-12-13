-- +goose Up
-- Isian manual Puskesmas untuk baris laporan yang belum tercatat di RME (mis. Formulir 10 rawat inap, rujuk balik).
-- Satu baris per Puskesmas, formulir, periode (YYYY-MM), dan kunci baris. Nilai kosong (NULL) berarti belum diisi.
-- Hanya angka agregat, tanpa identitas pasien. DELETE ditolak; perubahan tercatat di audit_logs.
CREATE TABLE isian_laporan (
    facility_id text NOT NULL,
    formulir    text NOT NULL,
    periode     text NOT NULL CHECK (periode ~ '^[0-9]{4}-[0-9]{2}$'),
    kunci       text NOT NULL,
    baru        integer CHECK (baru IS NULL OR baru BETWEEN 0 AND 1000000),
    lama        integer CHECK (lama IS NULL OR lama BETWEEN 0 AND 1000000),
    diisi_oleh  text NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (facility_id, formulir, periode, kunci)
);
CREATE TRIGGER isian_laporan_tanpa_hapus BEFORE DELETE ON isian_laporan FOR EACH ROW EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS isian_laporan;
