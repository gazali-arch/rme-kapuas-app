-- +goose Up
-- Panel Kesehatan Sistem A-Dinkes (AGENTS 6): catatan uji restore backup bulanan (append-only) dan fungsi pembaca query lambat
-- dari pg_stat_statements. Tidak ada data pasien di sini.
CREATE TABLE uji_restore_backup (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    diuji_pada  date        NOT NULL,
    hasil       text        NOT NULL CHECK (hasil IN ('BERHASIL', 'GAGAL')),
    catatan     text        NOT NULL,
    dicatat_oleh text       NOT NULL,
    dicatat_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX uji_restore_backup_diuji ON uji_restore_backup (diuji_pada DESC, id DESC);

-- Catatan uji restore tidak boleh diubah atau dihapus; koreksi dicatat sebagai uji baru.
CREATE TRIGGER uji_restore_tetap BEFORE UPDATE OR DELETE ON uji_restore_backup FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER uji_restore_tanpa_truncate BEFORE TRUNCATE ON uji_restore_backup FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Membaca query paling lambat dari pg_stat_statements pada database ini. Ekstensi itu opsional (butuh
-- shared_preload_libraries): bila tidak ada atau tidak boleh dibaca, fungsi mengembalikan nol baris, tidak galat. Teks query
-- pg_stat_statements sudah berparameter ($1) sehingga tidak memuat nilai data pasien; hanya 160 karakter pertama diambil.
-- Tabel kosong hanya sebagai bentuk baris hasil fungsi di bawah (tidak pernah diisi).
CREATE TABLE kesehatan_query_baris (cuplikan text NOT NULL, panggilan bigint NOT NULL, rata_ms double precision NOT NULL, total_ms double precision NOT NULL);

-- +goose StatementBegin
CREATE FUNCTION kesehatan_query_lambat(batas integer)
RETURNS SETOF kesehatan_query_baris
LANGUAGE plpgsql AS $$
BEGIN
    RETURN QUERY EXECUTE
        'SELECT left(query, 160)::text, calls::bigint, mean_exec_time::double precision, total_exec_time::double precision '
        || 'FROM pg_stat_statements WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database()) '
        || 'ORDER BY mean_exec_time DESC LIMIT ' || greatest(1, least(batas, 50))::text;
EXCEPTION WHEN OTHERS THEN
    RETURN;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS kesehatan_query_lambat(integer);
DROP TABLE IF EXISTS kesehatan_query_baris;
DROP TABLE IF EXISTS uji_restore_backup;