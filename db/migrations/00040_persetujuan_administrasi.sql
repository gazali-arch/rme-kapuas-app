-- +goose Up
-- Persetujuan administrasi/asuransi pasien JKN/BPJS yang diambil di loket saat registrasi (Permenkes 24/2022 Pasal 34 ayat 7;
-- docs/catatan-consent-loket.md). Hanya kode baku, tanpa teks bebas. Kosong untuk kunjungan lama, kunjungan Umum, dan
-- kunjungan yang tidak didaftarkan lewat formulir Loket; UI menampilkannya sebagai "belum dicatat".
--   persetujuan_admin     : '' | PASIEN_TERTULIS | PASIEN_ELEKTRONIK | KELUARGA_TERTULIS | KELUARGA_ELEKTRONIK
--   persetujuan_hubungan  : '' | SUAMI_ISTRI | ANAK_DEWASA | ORANG_TUA | SAUDARA_KANDUNG | AHLI_WARIS (wajib bila KELUARGA_*)
ALTER TABLE encounters
    ADD COLUMN persetujuan_admin text NOT NULL DEFAULT ''
        CHECK (persetujuan_admin IN ('', 'PASIEN_TERTULIS', 'PASIEN_ELEKTRONIK', 'KELUARGA_TERTULIS', 'KELUARGA_ELEKTRONIK')),
    ADD COLUMN persetujuan_hubungan text NOT NULL DEFAULT ''
        CHECK (persetujuan_hubungan IN ('', 'SUAMI_ISTRI', 'ANAK_DEWASA', 'ORANG_TUA', 'SAUDARA_KANDUNG', 'AHLI_WARIS')),
    ADD CONSTRAINT encounters_persetujuan_keluarga_hubungan
        CHECK ((persetujuan_admin LIKE 'KELUARGA\_%') = (persetujuan_hubungan <> ''));

-- +goose Down
-- Menghapus kolom ini juga menghapus catatan persetujuan yang sudah tersimpan; gunakan hanya pada lingkungan uji.
ALTER TABLE encounters DROP CONSTRAINT IF EXISTS encounters_persetujuan_keluarga_hubungan;
ALTER TABLE encounters DROP COLUMN IF EXISTS persetujuan_hubungan;
ALTER TABLE encounters DROP COLUMN IF EXISTS persetujuan_admin;
