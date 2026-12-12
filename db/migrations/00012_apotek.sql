-- +goose Up
-- Farmasi Puskesmas tahap 1: stok obat per batch per Puskesmas, mutasi stok append-only, dan penyerahan obat per
-- kunjungan. Stok dipotong dengan UPDATE bersyarat (jumlah >= diminta) di dalam satu transaksi, sehingga baris
-- terkunci dan dua penyerahan bersamaan tidak dapat memotong stok yang sama (AGENTS 7.3). Tanpa DELETE.

CREATE TABLE stok_obat (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    facility_id text NOT NULL REFERENCES facilities (id),
    kfa_kode    text NOT NULL,
    nama        text NOT NULL,
    batch       text NOT NULL,
    ed          date NOT NULL,
    jumlah      integer NOT NULL CHECK (jumlah >= 0),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (facility_id, kfa_kode, batch)
);
CREATE INDEX stok_obat_fefo ON stok_obat (facility_id, kfa_kode, ed);

CREATE TABLE mutasi_stok (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    stok_id      bigint NOT NULL REFERENCES stok_obat (id),
    facility_id  text NOT NULL,
    encounter_id text,
    jumlah       integer NOT NULL CHECK (jumlah <> 0), -- negatif = keluar
    jenis        text NOT NULL CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI')),
    oleh         text NOT NULL,
    waktu        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mutasi_stok_waktu ON mutasi_stok (facility_id, waktu);

CREATE TABLE penyerahan_obat (
    encounter_id   text PRIMARY KEY,
    visited_at     timestamptz NOT NULL,
    facility_id    text NOT NULL,
    isi            jsonb NOT NULL,
    diserahkan_oleh text NOT NULL,
    diserahkan_at  timestamptz NOT NULL
);
CREATE INDEX penyerahan_obat_waktu ON penyerahan_obat (visited_at);

CREATE TRIGGER stok_obat_tanpa_hapus BEFORE DELETE ON stok_obat FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER mutasi_stok_tetap BEFORE UPDATE OR DELETE ON mutasi_stok FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER penyerahan_obat_tetap BEFORE UPDATE OR DELETE ON penyerahan_obat FOR EACH ROW EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS penyerahan_obat;
DROP TABLE IF EXISTS mutasi_stok;
DROP TABLE IF EXISTS stok_obat;
