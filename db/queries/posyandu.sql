-- name: SimpanCatatanPosyandu :execrows
-- Sekali saja per client_mutation_id: kiriman ulang tidak menggandakan catatan (AGENTS 7.3).
INSERT INTO posyandu_catatan (id, client_mutation_id, facility_id, posyandu_id, patient_id, kelompok, visited_at, isi, oleh)
VALUES (@id, @client_mutation_id, @facility_id, @posyandu_id, @patient_id, @kelompok, @visited_at, @isi, @oleh)
ON CONFLICT (client_mutation_id) DO NOTHING;

-- name: CatatanPosyanduSejak :many
-- Filter tanggal wajib.
SELECT isi FROM posyandu_catatan WHERE visited_at >= @sejak ORDER BY visited_at, id;

-- name: SimpanKunjunganRumah :execrows
-- Sekali saja per client_mutation_id (AGENTS 7.3).
INSERT INTO posyandu_kunjungan_rumah (id, client_mutation_id, facility_id, posyandu_id, patient_id, kode, hasil, visited_at, isi, oleh)
VALUES (@id, @client_mutation_id, @facility_id, @posyandu_id, @patient_id, @kode, @hasil, @visited_at, @isi, @oleh)
ON CONFLICT (client_mutation_id) DO NOTHING;

-- name: KunjunganRumahSejak :many
-- Filter tanggal wajib.
SELECT isi FROM posyandu_kunjungan_rumah WHERE visited_at >= @sejak ORDER BY visited_at, id;

-- name: SimpanRekapMingguan :execrows
-- Sekali saja per client_mutation_id (AGENTS 7.3).
INSERT INTO posyandu_rekap_mingguan (id, client_mutation_id, facility_id, posyandu_id, minggu, submitted_at, isi, oleh)
VALUES (@id, @client_mutation_id, @facility_id, @posyandu_id, @minggu, @submitted_at, @isi, @oleh)
ON CONFLICT (client_mutation_id) DO NOTHING;

-- name: RekapMingguanSejak :many
-- Filter tanggal wajib.
SELECT isi FROM posyandu_rekap_mingguan WHERE submitted_at >= @sejak ORDER BY submitted_at, id;
