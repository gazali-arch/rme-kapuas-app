-- +goose Up
-- Kop surat per Puskesmas (AGENTS 5; docs/catatan-kop-surat.md). Kop adalah data konteks cetak, bukan template bebas:
-- model baku, teks, dan logo diatur Admin Puskesmas; satu template per jenis surat tetap dipakai seragam.
-- Append-only: setiap perubahan menambah baris dengan versi berikutnya (riwayat tertelusur: siapa, kapan, isi apa);
-- konfigurasi berlaku adalah versi tertinggi tiap Puskesmas. Logo unggahan (PNG hasil encode ulang tanpa EXIF, <= 1 MB)
-- disimpan di baris yang sama, bukan di berkas statis. Tanpa baris = model Sederhana dari profil Puskesmas (CSV).
CREATE TABLE kop_surat (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    facility_id     text        NOT NULL,
    versi           integer     NOT NULL CHECK (versi >= 1),
    model           text        NOT NULL CHECK (model IN ('pemerintah', 'puskesmas', 'sederhana', 'dua_logo')),
    teks_pemerintah text        NOT NULL DEFAULT '' CHECK (char_length(teks_pemerintah) <= 60),
    teks_dinas      text        NOT NULL DEFAULT '' CHECK (char_length(teks_dinas) <= 60),
    nama_tampil     text        NOT NULL CHECK (char_length(nama_tampil) BETWEEN 1 AND 80),
    alamat          text        NOT NULL DEFAULT '' CHECK (char_length(alamat) <= 200),
    telepon         text        NOT NULL DEFAULT '' CHECK (char_length(telepon) <= 30),
    email           text        NOT NULL DEFAULT '' CHECK (char_length(email) <= 80),
    situs           text        NOT NULL DEFAULT '' CHECK (char_length(situs) <= 80),
    tampil_kode     boolean     NOT NULL DEFAULT true,
    logo_kiri       text        NOT NULL DEFAULT 'tanpa' CHECK (logo_kiri IN ('kabupaten', 'puskesmas', 'unggah', 'tanpa')),
    logo_kanan      text        NOT NULL DEFAULT 'tanpa' CHECK (logo_kanan IN ('kabupaten', 'puskesmas', 'unggah', 'tanpa')),
    logo            bytea       CHECK (logo IS NULL OR octet_length(logo) BETWEEN 1 AND 1048576),
    diubah_at       timestamptz NOT NULL,
    diubah_oleh     text        NOT NULL,
    UNIQUE (facility_id, versi)
);

-- +goose StatementBegin
CREATE FUNCTION kop_surat_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'kop surat % versi % tidak dapat diubah; tambahkan versi baru', OLD.facility_id, OLD.versi
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER kop_surat_tanpa_ubah BEFORE UPDATE ON kop_surat FOR EACH ROW EXECUTE FUNCTION kop_surat_tolak_ubah();
CREATE TRIGGER kop_surat_tanpa_hapus BEFORE DELETE ON kop_surat FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER kop_surat_tanpa_truncate BEFORE TRUNCATE ON kop_surat FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS kop_surat;
DROP FUNCTION IF EXISTS kop_surat_tolak_ubah();
