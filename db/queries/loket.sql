-- name: SimpanPasien :exec
-- Pasien hanya disisipkan atau diperbarui; DELETE ditolak database.
INSERT INTO patients (id, no_rm, nik, nama, jk, tempat_lahir, tgl_lahir, umur_perkiraan, alamat, desa, telepon,
                      wa_opt_in, no_bpjs, status_bpjs, darurat, verifikasi, nik_ibu, nama_ibu, nama_wali)
VALUES (@id, @no_rm, @nik, @nama, @jk, @tempat_lahir, @tgl_lahir, @umur_perkiraan, @alamat, @desa, @telepon,
        @wa_opt_in, @no_bpjs, @status_bpjs, @darurat, @verifikasi, @nik_ibu, @nama_ibu, @nama_wali)
ON CONFLICT (id) DO UPDATE SET
    nik = EXCLUDED.nik, nama = EXCLUDED.nama, jk = EXCLUDED.jk, tempat_lahir = EXCLUDED.tempat_lahir,
    tgl_lahir = EXCLUDED.tgl_lahir, umur_perkiraan = EXCLUDED.umur_perkiraan, alamat = EXCLUDED.alamat,
    desa = EXCLUDED.desa, telepon = EXCLUDED.telepon, wa_opt_in = EXCLUDED.wa_opt_in, no_bpjs = EXCLUDED.no_bpjs,
    status_bpjs = EXCLUDED.status_bpjs, darurat = EXCLUDED.darurat, verifikasi = EXCLUDED.verifikasi,
    nik_ibu = EXCLUDED.nik_ibu, nama_ibu = EXCLUDED.nama_ibu, nama_wali = EXCLUDED.nama_wali,
    updated_at = now();

-- name: SemuaPasien :many
SELECT * FROM patients ORDER BY id;

-- name: SimpanKunjungan :exec
-- Rincian pembayaran disimpan sebagai jsonb. Batal memakai status, bukan DELETE.
INSERT INTO encounters (id, visited_at, facility_id, patient_id, tanggal, poli_kode, nakes, penjamin, jenis,
                        nomor_antrean, status, prioritas, pembayaran, titik_layanan, layanan,
                        persetujuan_admin, persetujuan_hubungan)
VALUES (@id, @visited_at, @facility_id, @patient_id, @tanggal, @poli_kode, @nakes, @penjamin, @jenis,
        @nomor_antrean, @status, @prioritas, @pembayaran, @titik_layanan, @layanan,
        @persetujuan_admin, @persetujuan_hubungan)
ON CONFLICT (id, visited_at) DO UPDATE SET
    nakes = EXCLUDED.nakes, status = EXCLUDED.status, prioritas = EXCLUDED.prioritas,
    pembayaran = EXCLUDED.pembayaran, updated_at = now();

-- name: KunjunganSejak :many
-- Filter tanggal wajib agar partition pruning bekerja (AGENTS 1).
SELECT id, visited_at, facility_id, patient_id, to_char(tanggal, 'YYYY-MM-DD')::text AS tanggal, poli_kode,
       coalesce(nakes, '')::text AS nakes, penjamin, jenis, nomor_antrean, status, prioritas, pembayaran, titik_layanan, layanan,
       persetujuan_admin, persetujuan_hubungan
  FROM encounters
 WHERE visited_at >= @sejak
 ORDER BY visited_at, id;

-- name: TarifBerlaku :many
SELECT kode, kelompok, uraian, satuan, tarif, coalesce(catatan, '')::text AS catatan,
       to_char(lower(berlaku), 'YYYY-MM-DD')::text AS berlaku_sejak
  FROM tarif_layanan
 WHERE berlaku @> @tanggal::date
 ORDER BY urutan;
