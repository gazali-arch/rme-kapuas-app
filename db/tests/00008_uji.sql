-- Uji migrasi 00008: penduduk per desa (KMK 920/2025).
\set ON_ERROR_STOP on

DO $$
DECLARE n integer; jiwa bigint;
BEGIN
    SELECT count(*) INTO n FROM penduduk_desa WHERE tahun = 2027;
    IF n <> 231 THEN RAISE EXCEPTION 'desa berpenduduk 2027 = %, seharusnya 231', n; END IF;
    SELECT sum(laki_laki + perempuan) INTO jiwa FROM penduduk_desa WHERE tahun = 2027;
    IF jiwa <> 443276 THEN RAISE EXCEPTION 'penduduk 2027 = %, seharusnya 443276', jiwa; END IF;
    SELECT count(DISTINCT tahun) INTO n FROM penduduk_desa;
    IF n <> 4 THEN RAISE EXCEPTION 'tahun = %, seharusnya 4 (2027-2030)', n; END IF;
    -- setiap desa berpenduduk punya Puskesmas wilayah kerja hari ini
    SELECT count(*) INTO n FROM penduduk_desa p WHERE p.tahun = 2027
       AND NOT EXISTS (SELECT 1 FROM wilayah_kerja w WHERE w.desa_kode = p.desa_kode AND w.berlaku @> current_date);
    IF n <> 0 THEN RAISE EXCEPTION '% desa berpenduduk tanpa Puskesmas', n; END IF;
END;
$$;
