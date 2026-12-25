-- name: SimpanPemeriksaan :exec
-- Database menolak perubahan setelah selesai (trigger pemeriksaan_kunci).
INSERT INTO pemeriksaan (encounter_id, visited_at, isi, selesai, selesai_at)
VALUES (@encounter_id, @visited_at, @isi, @selesai, @selesai_at)
ON CONFLICT (encounter_id) DO UPDATE SET
    isi = EXCLUDED.isi, selesai = EXCLUDED.selesai, selesai_at = EXCLUDED.selesai_at, updated_at = now();

-- name: PemeriksaanSejak :many
SELECT encounter_id, isi, selesai, selesai_at FROM pemeriksaan WHERE visited_at >= @sejak ORDER BY visited_at;

-- name: RiwayatKunjunganPasien :many
-- Arsip rekam medis satu pasien (semua Puskesmas) dalam rentang tanggal; filter visited_at wajib agar partition
-- pruning bekerja (AGENTS 1). Kunjungan batal tidak disertakan.
SELECT e.id, e.visited_at, e.facility_id, to_char(e.tanggal, 'YYYY-MM-DD')::text AS tanggal, e.poli_kode,
       coalesce(e.nakes, '')::text AS nakes, e.penjamin, e.jenis, e.nomor_antrean, e.status,
       coalesce(p.isi, '{}'::jsonb)::jsonb AS isi, coalesce(p.selesai, false)::bool AS selesai, p.selesai_at
  FROM encounters e
  LEFT JOIN pemeriksaan p ON p.encounter_id = e.id
 WHERE e.patient_id = @patient_id AND e.visited_at >= @sejak AND e.visited_at < @sampai AND e.status <> 'BATAL'
 ORDER BY e.visited_at DESC
 LIMIT @batas;

-- name: TambahAddendum :one
-- Append-only: database menolak UPDATE, DELETE, dan TRUNCATE (trigger addendum_tanpa_*). Kiriman ulang dengan token
-- formulir yang sama tidak menambah baris (tanpa baris kembali: pgx.ErrNoRows).
INSERT INTO medical_record_amendments (encounter_id, visited_at, facility_id, pasien_id, dibuat_oleh, nama, peran, waktu,
    alasan, isi, bagian, ttd_metode, ttd_sidik, token_formulir)
VALUES (@encounter_id, @visited_at, @facility_id, @pasien_id, @dibuat_oleh, @nama, @peran, @waktu,
    @alasan, @isi, @bagian, @ttd_metode, @ttd_sidik, @token_formulir)
ON CONFLICT (encounter_id, token_formulir) DO NOTHING
RETURNING id;

-- name: AddendumByToken :one
-- Baris yang sudah ada untuk token formulir itu (kiriman ulang); visited_at menjaga partition pruning.
SELECT id, encounter_id, visited_at, facility_id, pasien_id, dibuat_oleh, nama, peran, waktu, alasan, isi, bagian, ttd_metode, ttd_sidik, token_formulir
  FROM medical_record_amendments WHERE encounter_id = @encounter_id AND token_formulir = @token_formulir AND visited_at = @visited_at;

-- name: AddendumSejak :many
SELECT id, encounter_id, visited_at, facility_id, pasien_id, dibuat_oleh, nama, peran, waktu, alasan, isi, bagian, ttd_metode, ttd_sidik, token_formulir
  FROM medical_record_amendments WHERE visited_at >= @sejak ORDER BY id;

-- name: AddendumPasien :many
-- Addendum satu pasien untuk arsip rekam medis; filter visited_at wajib agar partition pruning bekerja (AGENTS 1).
SELECT id, encounter_id, visited_at, facility_id, pasien_id, dibuat_oleh, nama, peran, waktu, alasan, isi, bagian, ttd_metode, ttd_sidik, token_formulir
  FROM medical_record_amendments WHERE pasien_id = @pasien_id AND visited_at >= @sejak AND visited_at < @sampai ORDER BY id;

-- name: UnitKunjunganArsip :one
-- Unit kunjungan yang sudah di luar jendela memori (visited_at < @sebelum); dipakai untuk pesan addendum arsip.
SELECT facility_id FROM encounters WHERE id = @id AND visited_at < @sebelum LIMIT 1;
