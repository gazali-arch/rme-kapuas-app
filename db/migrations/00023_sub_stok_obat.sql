-- +goose Up
-- Sub-stok obat (AGENTS 8B.F; PRD 3.2): stok dicatat per lokasi di dalam Puskesmas. Lokasi kosong adalah Apotek
-- Puskesmas (stok yang sudah ada), "desa:<kode desa>" adalah sub-stok Pustu/UPKDK satu desa, dan "kirim:<kode desa>"
-- adalah obat yang sedang dalam perjalanan ke desa itu (belum diterima nakes Pustu). Perpindahan antarlokasi dicatat
-- sebagai pasangan mutasi PINDAH (keluar dan masuk pada saat yang sama, jumlahnya nol bila dijumlahkan), sehingga
-- LPLPO gabungan Puskesmas tidak berubah.
ALTER TABLE stok_obat ADD COLUMN lokasi text NOT NULL DEFAULT '';
ALTER TABLE stok_obat DROP CONSTRAINT stok_obat_facility_id_kfa_kode_batch_key;
ALTER TABLE stok_obat ADD CONSTRAINT stok_obat_lokasi_batch_unik UNIQUE (facility_id, lokasi, kfa_kode, batch);
ALTER TABLE mutasi_stok DROP CONSTRAINT mutasi_stok_jenis_check;
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_jenis_check CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI', 'KELUAR_ED', 'PINDAH'));

-- Distribusi obat Apotek Puskesmas ke Pustu dengan serah terima dua langkah: dikirim apoteker, diterima nakes Pustu.
CREATE TABLE distribusi_obat (
    id           text        PRIMARY KEY,
    facility_id  text        NOT NULL REFERENCES facilities (id),
    desa_kode    text        NOT NULL,
    status       text        NOT NULL CHECK (status IN ('DIKIRIM', 'DITERIMA')),
    isi          jsonb       NOT NULL,
    dikirim_oleh text        NOT NULL,
    dikirim_at   timestamptz NOT NULL,
    diterima_oleh text,
    diterima_at  timestamptz
);
CREATE INDEX distribusi_obat_waktu ON distribusi_obat (facility_id, dikirim_at);

-- +goose StatementBegin
CREATE FUNCTION distribusi_obat_hanya_terima() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status <> 'DIKIRIM' OR NEW.status <> 'DITERIMA' OR NEW.isi IS DISTINCT FROM OLD.isi
       OR NEW.facility_id <> OLD.facility_id OR NEW.desa_kode <> OLD.desa_kode OR NEW.dikirim_at <> OLD.dikirim_at THEN
        RAISE EXCEPTION 'distribusi obat % hanya dapat diubah dari DIKIRIM menjadi DITERIMA', OLD.id USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER distribusi_obat_terima BEFORE UPDATE ON distribusi_obat FOR EACH ROW EXECUTE FUNCTION distribusi_obat_hanya_terima();
CREATE TRIGGER distribusi_obat_tanpa_hapus BEFORE DELETE ON distribusi_obat FOR EACH ROW EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS distribusi_obat;
DROP FUNCTION IF EXISTS distribusi_obat_hanya_terima();
ALTER TABLE mutasi_stok DROP CONSTRAINT mutasi_stok_jenis_check;
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_jenis_check CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI', 'KELUAR_ED'));
ALTER TABLE stok_obat DROP CONSTRAINT stok_obat_lokasi_batch_unik;
ALTER TABLE stok_obat ADD CONSTRAINT stok_obat_facility_id_kfa_kode_batch_key UNIQUE (facility_id, kfa_kode, batch);
ALTER TABLE stok_obat DROP COLUMN IF EXISTS lokasi;
