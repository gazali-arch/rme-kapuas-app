-- Uji migrasi 00003: pasien dan kunjungan.
\set ON_ERROR_STOP on

DO $$
DECLARE n integer;
BEGIN
    SELECT count(*) INTO n FROM pg_inherits WHERE inhparent = 'encounters'::regclass;
    IF n < 5 THEN RAISE EXCEPTION 'partisi encounters = % (4 bulan + default), kurang', n; END IF;
    IF ensure_encounter_partitions(3) <> 0 THEN RAISE EXCEPTION 'ensure_encounter_partitions tidak idempoten'; END IF;

    INSERT INTO patients (id, no_rm, nik, nama, jk) VALUES ('P-UJI1', 'RM-UJI1', '9999000000009991', 'Pasien Uji', 'P');
    BEGIN
        INSERT INTO patients (id, no_rm, nik, nama) VALUES ('P-UJI2', 'RM-UJI2', '9999000000009991', 'Ganda');
        RAISE EXCEPTION 'NIK ganda seharusnya ditolak';
    EXCEPTION WHEN unique_violation THEN NULL; END;
    BEGIN
        INSERT INTO patients (id, no_rm, nik, nama) VALUES ('P-UJI3', 'RM-UJI3', '12345', 'NIK pendek');
        RAISE EXCEPTION 'NIK bukan 16 digit seharusnya ditolak';
    EXCEPTION WHEN check_violation THEN NULL; END;

    INSERT INTO encounters (id, visited_at, facility_id, patient_id, tanggal, poli_kode, penjamin, jenis, nomor_antrean, status)
    VALUES ('V-UJI1', now(), 'pkm-mantangai', 'P-UJI1', current_date, 'UMUM', 'UMUM', 'Sakit', 'A-001', 'MENUNGGU');
    SELECT count(*) INTO n FROM ONLY encounters_default WHERE id = 'V-UJI1';
    IF n <> 0 THEN RAISE EXCEPTION 'kunjungan bulan ini masuk partisi default, seharusnya partisi bulanan'; END IF;
    UPDATE encounters SET status = 'BATAL' WHERE id = 'V-UJI1';

    BEGIN
        DELETE FROM encounters WHERE id = 'V-UJI1';
        RAISE EXCEPTION 'DELETE encounters seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        DELETE FROM patients WHERE id = 'P-UJI1';
        RAISE EXCEPTION 'DELETE patients seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        INSERT INTO encounters (id, visited_at, facility_id, patient_id, tanggal, poli_kode, penjamin, jenis, nomor_antrean, status)
        VALUES ('V-UJI2', now(), 'pkm-mantangai', 'P-UJI1', current_date, 'UMUM', 'ASURANSI', 'Sakit', 'A-002', 'MENUNGGU');
        RAISE EXCEPTION 'penjamin tidak dikenal seharusnya ditolak';
    EXCEPTION WHEN check_violation THEN NULL; END;
END;
$$;
