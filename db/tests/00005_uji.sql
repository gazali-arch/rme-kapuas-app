-- Uji migrasi 00005: master tarif berversi.
\set ON_ERROR_STOP on

DO $$
DECLARE n integer;
BEGIN
    SELECT count(*) INTO n FROM tarif_layanan WHERE berlaku @> current_date;
    IF n <> 144 THEN RAISE EXCEPTION 'tarif berlaku = %, seharusnya 144', n; END IF;
    SELECT tarif INTO n FROM tarif_layanan WHERE kode = 'A.1' AND berlaku @> current_date;
    IF n <> 10000 THEN RAISE EXCEPTION 'tarif A.1 = %, seharusnya 10000', n; END IF;
    SELECT count(*) INTO n FROM tarif_layanan WHERE berlaku @> '2023-12-31'::date;
    IF n <> 0 THEN RAISE EXCEPTION 'sebelum Perda berlaku tidak boleh ada tarif (%)', n; END IF;
    BEGIN
        INSERT INTO tarif_layanan (kode, urutan, kelompok, uraian, satuan, tarif, berlaku, sumber)
        VALUES ('A.1', 1, 'Rawat Jalan', 'Ganda', 'Per Kunjungan', 15000, daterange('2027-01-01', NULL), 'uji');
        RAISE EXCEPTION 'dua tarif A.1 pada tanggal yang sama seharusnya ditolak';
    EXCEPTION WHEN exclusion_violation THEN NULL; END;
END;
$$;
