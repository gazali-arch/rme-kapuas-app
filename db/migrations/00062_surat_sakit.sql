-- +goose Up
-- Surat Keterangan Sakit/Istirahat (AGENTS 5; docs/catatan-cetak-dokumen.md). Satu surat per kunjungan, append-only:
-- lama istirahat, tanggal mulai, dan pilihan mencantumkan diagnosis ditetapkan dokter saat terbit dan tidak berubah.
-- Nomor berurutan per Puskesmas per tahun: UNIQUE (facility_id, tahun, urut) menolak nomor ganda walau dua proses
-- menulis bersamaan. Tidak ada isi klinis di tabel ini; diagnosis (bila dicantumkan) dibaca dari pemeriksaan terkunci.
-- Tanpa foreign key ke encounters (berpartisi); visited_at disalin dari kunjungan seperti 00042.
CREATE TABLE surat_sakit (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nomor        text        NOT NULL UNIQUE,
    facility_id  text        NOT NULL,
    tahun        integer     NOT NULL,
    urut         integer     NOT NULL CHECK (urut >= 1),
    encounter_id text        NOT NULL UNIQUE,
    visited_at   timestamptz NOT NULL,
    pasien_id    text        NOT NULL,
    lama_hari    integer     NOT NULL CHECK (lama_hari BETWEEN 1 AND 14),
    mulai        date        NOT NULL,
    cantum_dx    boolean     NOT NULL DEFAULT false,
    dokter_id    text        NOT NULL,
    dokter_nama  text        NOT NULL,
    dokter_peran text        NOT NULL CHECK (dokter_peran IN ('dokter', 'dokter_gigi')),
    terbit_at    timestamptz NOT NULL,
    sidik        text        NOT NULL,
    UNIQUE (facility_id, tahun, urut)
);
CREATE INDEX surat_sakit_terbit_at ON surat_sakit (terbit_at);

-- +goose StatementBegin
CREATE FUNCTION surat_sakit_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'surat sakit % tidak dapat diubah', OLD.nomor
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER surat_sakit_tanpa_ubah BEFORE UPDATE ON surat_sakit FOR EACH ROW EXECUTE FUNCTION surat_sakit_tolak_ubah();
CREATE TRIGGER surat_sakit_tanpa_hapus BEFORE DELETE ON surat_sakit FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER surat_sakit_tanpa_truncate BEFORE TRUNCATE ON surat_sakit FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS surat_sakit;
DROP FUNCTION IF EXISTS surat_sakit_tolak_ubah();
