-- name: TambahKopSurat :exec
-- Append-only: database menolak UPDATE, DELETE, dan TRUNCATE. Versi ganda per Puskesmas ditolak UNIQUE.
INSERT INTO kop_surat (facility_id, versi, model, teks_pemerintah, teks_dinas, nama_tampil, alamat, telepon, email, situs,
    tampil_kode, logo_kiri, logo_kanan, logo, diubah_at, diubah_oleh)
VALUES (@facility_id, @versi, @model, @teks_pemerintah, @teks_dinas, @nama_tampil, @alamat, @telepon, @email, @situs,
    @tampil_kode, @logo_kiri, @logo_kanan, @logo, @diubah_at, @diubah_oleh);

-- name: KopSuratTerbaru :many
-- Versi tertinggi tiap Puskesmas = konfigurasi yang berlaku.
SELECT DISTINCT ON (facility_id) facility_id, versi, model, teks_pemerintah, teks_dinas, nama_tampil, alamat, telepon, email,
    situs, tampil_kode, logo_kiri, logo_kanan, logo, diubah_at, diubah_oleh
  FROM kop_surat ORDER BY facility_id, versi DESC;
