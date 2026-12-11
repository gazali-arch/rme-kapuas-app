-- Uji migrasi 00002: master wilayah, Puskesmas, dan wilayah kerja.
\set ON_ERROR_STOP on

DO $$
DECLARE n integer;
BEGIN
    SELECT count(*) INTO n FROM kecamatan;
    IF n <> 17 THEN RAISE EXCEPTION 'kecamatan = %, seharusnya 17', n; END IF;
    SELECT count(*) INTO n FROM desa;
    IF n <> 231 THEN RAISE EXCEPTION 'desa = %, seharusnya 231', n; END IF;
    SELECT count(*) INTO n FROM desa WHERE jenis = 'Kelurahan';
    IF n <> 16 THEN RAISE EXCEPTION 'kelurahan = %, seharusnya 16', n; END IF;
    SELECT count(*) INTO n FROM facilities WHERE jenis = 'PUSKESMAS' AND id <> 'pkm-uji';
    IF n <> 26 THEN RAISE EXCEPTION 'Puskesmas = %, seharusnya 26', n; END IF;
    SELECT count(*) INTO n FROM facilities WHERE jenis = 'PUSKESMAS' AND kemampuan = 'Rawat Inap' AND id <> 'pkm-uji';
    IF n <> 14 THEN RAISE EXCEPTION 'Puskesmas Rawat Inap = %, seharusnya 14 (KMK 1206/2026)', n; END IF;
    SELECT count(*) INTO n FROM facilities WHERE jenis = 'PUSKESMAS' AND id <> 'pkm-uji' AND (lat IS NULL OR lon IS NULL);
    IF n <> 0 THEN RAISE EXCEPTION '% Puskesmas tanpa koordinat', n; END IF;

    -- setiap desa tepat satu Puskesmas hari ini
    SELECT count(*) INTO n FROM desa d
     WHERE (SELECT count(*) FROM wilayah_kerja w WHERE w.desa_kode = d.kode AND w.berlaku @> current_date) <> 1;
    IF n <> 0 THEN RAISE EXCEPTION '% desa tidak tepat satu Puskesmas', n; END IF;
    SELECT count(*) INTO n FROM facilities f
     WHERE f.jenis = 'PUSKESMAS' AND f.id <> 'pkm-uji' AND NOT EXISTS (SELECT 1 FROM wilayah_kerja w WHERE w.facility_id = f.id);
    IF n <> 0 THEN RAISE EXCEPTION '% Puskesmas tanpa wilayah kerja', n; END IF;

    -- rentang tumpang tindih ditolak
    BEGIN
        INSERT INTO wilayah_kerja (desa_kode, facility_id, berlaku)
        SELECT kode, 'pkm-palingkau', daterange('2027-01-01', NULL) FROM desa LIMIT 1;
        RAISE EXCEPTION 'desa dengan dua Puskesmas pada tanggal yang sama seharusnya ditolak';
    EXCEPTION WHEN exclusion_violation THEN NULL; END;

    -- kode desa harus cocok dengan kecamatannya
    BEGIN
        INSERT INTO desa (kode, nama, jenis, kecamatan_kode) VALUES ('62.03.01.2999', 'Uji', 'Desa', '62.03.02');
        RAISE EXCEPTION 'kode desa beda kecamatan seharusnya ditolak';
    EXCEPTION WHEN check_violation THEN NULL; END;
END;
$$;
