-- Uji migrasi 00004: pemeriksaan terkunci setelah selesai.
\set ON_ERROR_STOP on

DO $$
BEGIN
    INSERT INTO pemeriksaan (encounter_id, visited_at, isi) VALUES ('V-UJI1', now(), '{"fields": {"keluhan_utama": "uji"}}');
    UPDATE pemeriksaan SET isi = '{"fields": {"keluhan_utama": "uji 2"}}' WHERE encounter_id = 'V-UJI1';
    BEGIN
        UPDATE pemeriksaan SET selesai = true WHERE encounter_id = 'V-UJI1';
        RAISE EXCEPTION 'selesai tanpa waktu seharusnya ditolak';
    EXCEPTION WHEN check_violation THEN NULL; END;
    UPDATE pemeriksaan SET selesai = true, selesai_at = now() WHERE encounter_id = 'V-UJI1';
    BEGIN
        UPDATE pemeriksaan SET isi = '{}' WHERE encounter_id = 'V-UJI1';
        RAISE EXCEPTION 'pemeriksaan terkunci seharusnya tidak bisa diubah';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        DELETE FROM pemeriksaan WHERE encounter_id = 'V-UJI1';
        RAISE EXCEPTION 'DELETE pemeriksaan seharusnya ditolak';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
END;
$$;
