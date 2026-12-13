-- +goose Up
-- Antrean pengiriman ke SATUSEHAT (Transactional Outbox, AGENTS Bagian 2 dan 8B.D). Handler klinis hanya menulis ke
-- tabel ini; pekerja latar yang mengirim. Dipartisi bulanan menurut created_at (kunci utama memuat kolom partisi);
-- partisi bulan berjalan dan tiga bulan ke depan dibuat di sini, partisi default menampung sisanya. Isi lengkap pekerjaan
-- (payload FHIR, peringatan, galat, versi terminologi) ada di jsonb; kolom lain untuk penyaringan. Status berubah
-- (MENUNGGU, MENUNGGU_KONFIGURASI, GAGAL_SEMENTARA, BERHASIL, DEAD_LETTER) sehingga baris boleh di-UPDATE, tetapi tidak
-- boleh dihapus kecuali oleh pengarsipan terjadwal (belum ada); DELETE dan TRUNCATE ditolak.
CREATE TABLE outbox_jobs (
    id           text NOT NULL,
    created_at   timestamptz NOT NULL,
    facility_id  text NOT NULL,
    jenis        text NOT NULL,
    kunci        text NOT NULL,
    status       text NOT NULL CHECK (status IN ('MENUNGGU', 'MENUNGGU_KONFIGURASI', 'GAGAL_SEMENTARA', 'BERHASIL', 'DEAD_LETTER')),
    berikut_at   timestamptz NOT NULL,
    isi          jsonb NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);
CREATE TABLE outbox_jobs_default PARTITION OF outbox_jobs DEFAULT;
CREATE INDEX outbox_jobs_status ON outbox_jobs (status, berikut_at);
CREATE INDEX outbox_jobs_fasilitas ON outbox_jobs (facility_id, created_at);

-- +goose StatementBegin
CREATE FUNCTION ensure_outbox_partitions(bulan_depan integer DEFAULT 3) RETURNS integer LANGUAGE plpgsql AS $$
DECLARE
    i      integer;
    awal   date;
    akhir  date;
    nama   text;
    dibuat integer := 0;
BEGIN
    FOR i IN 0..bulan_depan LOOP
        awal  := (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + make_interval(months => i))::date;
        akhir := (awal + interval '1 month')::date;
        nama  := format('outbox_jobs_%s', to_char(awal, 'YYYY_MM'));
        IF to_regclass(nama) IS NULL THEN
            EXECUTE format('CREATE TABLE %I PARTITION OF outbox_jobs FOR VALUES FROM (%L) TO (%L)',
                nama, (awal::timestamp AT TIME ZONE 'Asia/Jakarta'), (akhir::timestamp AT TIME ZONE 'Asia/Jakarta'));
            dibuat := dibuat + 1;
        END IF;
    END LOOP;
    RETURN dibuat;
END;
$$;
-- +goose StatementEnd

SELECT ensure_outbox_partitions(3);

CREATE TRIGGER outbox_jobs_tanpa_hapus BEFORE DELETE ON outbox_jobs FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER outbox_jobs_tanpa_truncate BEFORE TRUNCATE ON outbox_jobs FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose Down
DROP TABLE IF EXISTS outbox_jobs CASCADE;
DROP FUNCTION IF EXISTS ensure_outbox_partitions(integer);
