-- +goose Up
-- SBBK Koreksi (jurnal balik stok atomik, append-only) untuk membatalkan SBBK salah kirim tanpa menghapus data (AGENTS 3.3).
-- Tidak ada data pasien di tabel ini.
CREATE TABLE sbbk_koreksi (
    id         bigserial   PRIMARY KEY,
    nomor      text        NOT NULL UNIQUE,
    tahun      integer     NOT NULL,
    urut       integer     NOT NULL CHECK (urut >= 1),
    sbbk_nomor text        NOT NULL UNIQUE REFERENCES sbbk (nomor),
    asal       text        NOT NULL REFERENCES facilities (id),
    tujuan     text        NOT NULL REFERENCES facilities (id),
    alasan     text        NOT NULL,
    dibuat_at  timestamptz NOT NULL,
    oleh       text        NOT NULL,
    item       jsonb       NOT NULL,
    UNIQUE (tahun, urut),
    CHECK (asal <> tujuan)
);
CREATE INDEX sbbk_koreksi_dibuat ON sbbk_koreksi (dibuat_at);

CREATE TRIGGER sbbk_koreksi_kunci BEFORE UPDATE ON sbbk_koreksi FOR EACH ROW EXECUTE FUNCTION sbbk_tolak_ubah();
CREATE TRIGGER sbbk_koreksi_tanpa_hapus BEFORE DELETE ON sbbk_koreksi FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER sbbk_koreksi_tanpa_truncate BEFORE TRUNCATE ON sbbk_koreksi FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS sbbk_koreksi;
