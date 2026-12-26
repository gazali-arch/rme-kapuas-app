-- name: TambahSuratSakit :exec
-- Append-only: database menolak UPDATE, DELETE, dan TRUNCATE. Nomor ganda per (facility_id, tahun, urut) ditolak UNIQUE.
INSERT INTO surat_sakit (nomor, facility_id, tahun, urut, encounter_id, visited_at, pasien_id, lama_hari, mulai, cantum_dx,
    dokter_id, dokter_nama, dokter_peran, terbit_at, sidik)
VALUES (@nomor, @facility_id, @tahun, @urut, @encounter_id, @visited_at, @pasien_id, @lama_hari, @mulai, @cantum_dx,
    @dokter_id, @dokter_nama, @dokter_peran, @terbit_at, @sidik);

-- name: SuratSakitSemua :many
SELECT nomor, facility_id, tahun, urut, encounter_id, visited_at, pasien_id, lama_hari, mulai, cantum_dx,
    dokter_id, dokter_nama, dokter_peran, terbit_at, sidik
  FROM surat_sakit ORDER BY id;
