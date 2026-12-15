-- +goose Up
-- Brankas Arsip Terpadu A-Dinkes (AGENTS 8B.A): metadata berkas arsip administrasi dan ruang lingkup bidang petugas Dinkes.
-- Isi berkas disimpan di luar static/ dengan nama UUID; tabel ini hanya metadata. Tidak ada data pasien.
ALTER TABLE user_roles ADD COLUMN bidang text CHECK (bidang IS NULL OR bidang IN ('kepegawaian', 'perencanaan', 'logistik'));

CREATE TABLE brankas_dokumen (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    kategori       text        NOT NULL CHECK (kategori IN ('absensi', 'kak_tor_rab_bok', 'mmd', 'berita_acara_stok_opname', 'laporan_terkunci')),
    nama_berkas    text        NOT NULL,
    tipe           text        NOT NULL CHECK (tipe IN ('pdf', 'xlsx', 'docx')),
    ukuran         integer     NOT NULL CHECK (ukuran BETWEEN 1 AND 5242880),
    sha256         text        NOT NULL,
    periode        text        NOT NULL DEFAULT '',
    diunggah_oleh  text        NOT NULL,
    diunggah_at    timestamptz NOT NULL,
    dibatalkan_at  timestamptz,
    dibatalkan_oleh text,
    alasan_batal   text
);
CREATE INDEX brankas_dokumen_kategori ON brankas_dokumen (kategori, diunggah_at DESC);

-- Berkas tidak dihapus (AGENTS 3.3): hanya boleh dibatalkan satu kali dengan alasan; kolom lain tidak berubah.
-- +goose StatementBegin
CREATE FUNCTION brankas_dokumen_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.dibatalkan_at IS NOT NULL
       OR (NEW.id, NEW.kategori, NEW.nama_berkas, NEW.tipe, NEW.ukuran, NEW.sha256, NEW.periode, NEW.diunggah_oleh, NEW.diunggah_at)
          IS DISTINCT FROM (OLD.id, OLD.kategori, OLD.nama_berkas, OLD.tipe, OLD.ukuran, OLD.sha256, OLD.periode, OLD.diunggah_oleh, OLD.diunggah_at)
       OR NEW.dibatalkan_at IS NULL OR coalesce(NEW.alasan_batal, '') = '' THEN
        RAISE EXCEPTION 'dokumen brankas % hanya dapat dibatalkan satu kali dengan alasan' , OLD.id USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER brankas_dokumen_ubah BEFORE UPDATE ON brankas_dokumen FOR EACH ROW EXECUTE FUNCTION brankas_dokumen_jaga();
CREATE TRIGGER brankas_dokumen_tanpa_hapus BEFORE DELETE ON brankas_dokumen FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER brankas_dokumen_tanpa_truncate BEFORE TRUNCATE ON brankas_dokumen FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS brankas_dokumen;
DROP FUNCTION IF EXISTS brankas_dokumen_jaga();
ALTER TABLE user_roles DROP COLUMN IF EXISTS bidang;