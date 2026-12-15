-- +goose Up
-- GFK Kabupaten tahap 1 (PRD 3.4): Gudang Farmasi Kabupaten sebagai unit stok, dan SBBK (Surat Bukti Barang Keluar) yang
-- memindahkan obat dari GFK ke Apotek Puskesmas. Tidak ada data pasien di tabel ini.
INSERT INTO facilities (id, nama, jenis, kecamatan, alamat)
VALUES ('gfk-kapuas', 'Gudang Farmasi Kabupaten Kapuas', 'GFK', 'Selat', 'Kabupaten Kapuas, Kalimantan Tengah')
ON CONFLICT (id) DO NOTHING;

ALTER TABLE mutasi_stok DROP CONSTRAINT mutasi_stok_jenis_check;
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_jenis_check CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI', 'KELUAR_ED', 'PINDAH', 'KELUAR_SBBK'));

-- SBBK bersifat append-only: salah input diperbaiki dengan SBBK koreksi, bukan mengubah atau menghapus (AGENTS 3.3).
CREATE TABLE sbbk (
    id        bigserial   PRIMARY KEY,
    nomor     text        NOT NULL UNIQUE,
    tahun     integer     NOT NULL,
    urut      integer     NOT NULL CHECK (urut >= 1),
    asal      text        NOT NULL REFERENCES facilities (id),
    tujuan    text        NOT NULL REFERENCES facilities (id),
    dibuat_at timestamptz NOT NULL,
    oleh      text        NOT NULL,
    item      jsonb       NOT NULL,
    UNIQUE (tahun, urut),
    CHECK (asal <> tujuan)
);
CREATE INDEX sbbk_dibuat ON sbbk (dibuat_at);
CREATE INDEX sbbk_tujuan ON sbbk (tujuan, dibuat_at);

-- +goose StatementBegin
CREATE FUNCTION sbbk_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'SBBK % tidak dapat diubah; buat SBBK koreksi', OLD.nomor USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER sbbk_kunci BEFORE UPDATE ON sbbk FOR EACH ROW EXECUTE FUNCTION sbbk_tolak_ubah();
CREATE TRIGGER sbbk_tanpa_hapus BEFORE DELETE ON sbbk FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER sbbk_tanpa_truncate BEFORE TRUNCATE ON sbbk FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS sbbk;
DROP FUNCTION IF EXISTS sbbk_tolak_ubah();
ALTER TABLE mutasi_stok DROP CONSTRAINT mutasi_stok_jenis_check;
-- Membatalkan fitur SBBK juga membuang mutasi KELUAR_SBBK (jenis ini tidak ada sebelum migrasi ini); pemicu append-only
-- dimatikan sebentar hanya untuk itu.
ALTER TABLE mutasi_stok DISABLE TRIGGER mutasi_stok_tetap;
DELETE FROM mutasi_stok WHERE jenis = 'KELUAR_SBBK';
ALTER TABLE mutasi_stok ENABLE TRIGGER mutasi_stok_tetap;
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_jenis_check CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI', 'KELUAR_ED', 'PINDAH'));
DELETE FROM facilities WHERE id = 'gfk-kapuas' AND NOT EXISTS (SELECT 1 FROM stok_obat WHERE facility_id = 'gfk-kapuas');
