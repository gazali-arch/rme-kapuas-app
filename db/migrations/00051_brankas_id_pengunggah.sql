-- +goose Up
-- ID akun pengunggah berkas Brankas (keputusan Zali, butir 33): pembatalan dicocokkan dengan ID akun, bukan nama tampil.
-- Tipe uuid mengikuti users.id. Tanpa FK: berkas arsip tidak boleh terhalang atau ikut berubah oleh pengelolaan akun.
-- Berkas lama tetap NULL (cadangan pencocokan nama dijelaskan di docs/catatan-brankas-pembatalan.md).
ALTER TABLE brankas_dokumen ADD COLUMN diunggah_oleh_id uuid;

-- Penjaga ikut melindungi kolom baru: hanya kolom pembatalan yang boleh berubah.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION brankas_dokumen_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.dibatalkan_at IS NOT NULL
       OR (NEW.id, NEW.kategori, NEW.nama_berkas, NEW.tipe, NEW.ukuran, NEW.sha256, NEW.periode, NEW.diunggah_oleh, NEW.diunggah_oleh_id, NEW.diunggah_at)
          IS DISTINCT FROM (OLD.id, OLD.kategori, OLD.nama_berkas, OLD.tipe, OLD.ukuran, OLD.sha256, OLD.periode, OLD.diunggah_oleh, OLD.diunggah_oleh_id, OLD.diunggah_at)
       OR NEW.dibatalkan_at IS NULL OR coalesce(NEW.alasan_batal, '') = '' THEN
        RAISE EXCEPTION 'dokumen brankas % hanya dapat dibatalkan satu kali dengan alasan' , OLD.id USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION brankas_dokumen_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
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
ALTER TABLE brankas_dokumen DROP COLUMN IF EXISTS diunggah_oleh_id;
