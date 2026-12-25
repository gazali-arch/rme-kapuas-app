-- Server LAMA: memindahkan kepemilikan semua objek skema public dari superuser lama ke rme_pemilik.
-- Dijalankan oleh deploy/migrasi-peran-database.sh sebagai superuser, SETELAH deploy/peran-database.sql dan
-- setelah aplikasi dihentikan. Satu transaksi: gagal di tengah = tidak ada yang berubah.
-- Objek milik ekstensi (pg_trgm, btree_gist) dilewati. Data tidak disentuh.
\set ON_ERROR_STOP on
BEGIN;

DO $$
DECLARE
    r record;
    sisa integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_pemilik') THEN
        RAISE EXCEPTION 'peran rme_pemilik belum ada; jalankan peran-database.sql dulu';
    END IF;

    IF (SELECT pg_get_userbyid(nspowner) FROM pg_namespace WHERE nspname = 'public') NOT IN ('rme_pemilik', 'pg_database_owner') THEN
        ALTER SCHEMA public OWNER TO rme_pemilik;
    END IF;

    -- Tabel, partisi, view, sequence mandiri. Sequence milik kolom (serial/identity) ikut pindah bersama tabelnya.
    FOR r IN
        SELECT c.oid::regclass::text AS nama,
               CASE c.relkind WHEN 'v' THEN 'VIEW' WHEN 'm' THEN 'MATERIALIZED VIEW' WHEN 'S' THEN 'SEQUENCE'
                              WHEN 'f' THEN 'FOREIGN TABLE' ELSE 'TABLE' END AS jenis
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public'
          AND c.relkind IN ('r', 'p', 'v', 'm', 'S', 'f')
          AND pg_get_userbyid(c.relowner) <> 'rme_pemilik'
          AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
          AND NOT (c.relkind = 'S' AND EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype IN ('a', 'i')))
        ORDER BY (c.relkind = 'S'), c.relname
    LOOP
        EXECUTE format('ALTER %s %s OWNER TO rme_pemilik', r.jenis, r.nama);
    END LOOP;

    -- Fungsi dan prosedur (termasuk fungsi trigger dan pembuat partisi), di luar ekstensi.
    FOR r IN
        SELECT p.oid::regprocedure::text AS nama, CASE p.prokind WHEN 'p' THEN 'PROCEDURE' ELSE 'FUNCTION' END AS jenis
        FROM pg_proc p
        JOIN pg_namespace n ON n.oid = p.pronamespace
        WHERE n.nspname = 'public'
          AND p.prokind IN ('f', 'p')
          AND pg_get_userbyid(p.proowner) <> 'rme_pemilik'
          AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
    LOOP
        EXECUTE format('ALTER %s %s OWNER TO rme_pemilik', r.jenis, r.nama);
    END LOOP;

    -- Tipe enum, domain, range buatan (tipe array dan tipe baris mengikuti induknya).
    FOR r IN
        SELECT t.oid::regtype::text AS nama
        FROM pg_type t
        JOIN pg_namespace n ON n.oid = t.typnamespace
        WHERE n.nspname = 'public'
          AND t.typtype IN ('e', 'd', 'r')
          AND pg_get_userbyid(t.typowner) <> 'rme_pemilik'
          AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_type'::regclass AND d.objid = t.oid AND d.deptype = 'e')
    LOOP
        EXECUTE format('ALTER TYPE %s OWNER TO rme_pemilik', r.nama);
    END LOOP;

    -- Pemeriksaan akhir: tidak boleh ada objek tabel/fungsi non-ekstensi yang bukan milik rme_pemilik.
    SELECT (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
             WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v', 'm', 'S', 'f')
               AND pg_get_userbyid(c.relowner) <> 'rme_pemilik'
               AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e'))
         + (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
             WHERE n.nspname = 'public' AND p.prokind IN ('f', 'p') AND pg_get_userbyid(p.proowner) <> 'rme_pemilik'
               AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e'))
      INTO sisa;
    IF sisa > 0 THEN
        RAISE EXCEPTION '% objek di skema public belum dimiliki rme_pemilik; transaksi dibatalkan', sisa;
    END IF;
END
$$;

COMMIT;
