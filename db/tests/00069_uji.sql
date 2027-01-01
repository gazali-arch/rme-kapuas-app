-- Uji migrasi 00069: tagihan rawat inap (trigger penjaga, pembatalan hari yang sama, penghitung nomor, CHECK dokumen_terbit).
\set ON_ERROR_STOP on

BEGIN;

DO $$
DECLARE
    item25 constant jsonb := '[{"kode":"E.1","uraian":"Administrasi","satuan":"Per Kunjungan","tarif":25000,"qty":1,"jumlah":25000,"asal":"OTOMATIS"}]';
    item100 constant jsonb := '[{"kode":"E.1","uraian":"Administrasi","satuan":"Per Kunjungan","tarif":25000,"qty":1,"jumlah":25000,"asal":"OTOMATIS"},
                                {"kode":"E.2","uraian":"Rawat inap","satuan":"Per Hari","tarif":75000,"qty":1,"jumlah":75000,"asal":"OTOMATIS"}]';
    n integer;
BEGIN
    -- TRUNCATE ditolak (dijalankan paling awal: PostgreSQL menolak TRUNCATE lebih dulu bila ada kejadian trigger tertunda,
    -- yang muncul setelah baris pertama disisipkan karena penjaga dokumen 00070 bersifat deferred).
    BEGIN
        TRUNCATE tagihan_ranap;
        RAISE EXCEPTION 'TRUNCATE tagihan diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    -- Hari yang sama menurut WIB, bukan UTC: 17.30 UTC tanggal 9 adalah 00.30 WIB tanggal 10.
    IF NOT tagihan_ranap_hari_sama('2026-03-09 17:30+00', '2026-03-10 10:00+07') THEN RAISE EXCEPTION '00.30 WIB dan 10.00 WIB tanggal 10 dianggap hari berbeda'; END IF;
    IF tagihan_ranap_hari_sama('2026-03-09 16:30+00', '2026-03-10 00:10+07') THEN RAISE EXCEPTION '23.30 WIB tanggal 9 dan 00.10 WIB tanggal 10 dianggap hari sama'; END IF;
    IF NOT tagihan_ranap_hari_sama('2026-03-09 00:00+07', '2026-03-09 23:59+07') THEN RAISE EXCEPTION 'awal dan akhir hari WIB dianggap hari berbeda'; END IF;

    -- Penyisipan: hanya BELUM atau DITANGGUNG_JKN; total harus sama dengan jumlah rincian; BPJS harus DITANGGUNG_JKN.
    BEGIN
        INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, status, items, total, metode, nomor_kuitansi, dibayar_at, dibuka_at, diubah_at)
        VALUES ('R-U0', 'pkm-mantangai', 'P-U', 'UMUM', 'LUNAS', item25, 25000, 'Tunai', 'KWR/MANTANGAI/2026/01/0001', now(), now(), now());
        RAISE EXCEPTION 'tagihan dibuka langsung LUNAS diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, items, total, dibuka_at, diubah_at)
        VALUES ('R-U0', 'pkm-mantangai', 'P-U', 'UMUM', item25, 99, now(), now());
        RAISE EXCEPTION 'total tidak sama dengan rincian diterima';
    EXCEPTION WHEN check_violation THEN NULL; END;
    BEGIN
        INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, items, total, dibuka_at, diubah_at)
        VALUES ('R-U0', 'pkm-mantangai', 'P-U', 'UMUM', '[{"kode":"E.1","tarif":25000,"qty":2,"jumlah":25000}]', 25000, now(), now());
        RAISE EXCEPTION 'jumlah baris tidak sama dengan tarif x qty diterima';
    EXCEPTION WHEN check_violation THEN NULL; END;
    BEGIN
        INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, dibuka_at, diubah_at)
        VALUES ('R-U0', 'pkm-mantangai', 'P-U', 'BPJS', now(), now());
        RAISE EXCEPTION 'BPJS berstatus BELUM diterima';
    EXCEPTION WHEN check_violation THEN NULL; END;
    INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, status, dibuka_at, diubah_at)
    VALUES ('R-JKN', 'pkm-mantangai', 'P-U', 'BPJS', 'DITANGGUNG_JKN', now(), now());
    BEGIN
        UPDATE tagihan_ranap SET versi = versi + 1, diubah_at = now() WHERE rawat_id = 'R-JKN';
        RAISE EXCEPTION 'tagihan DITANGGUNG_JKN dapat diubah';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    -- Tagihan Umum: BELUM -> rincian boleh berubah, versi harus naik satu, identitas terkunci.
    INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, items, total, dibuka_at, diubah_at)
    VALUES ('R-U1', 'pkm-mantangai', 'P-U', 'UMUM', item25, 25000, now(), now());
    UPDATE tagihan_ranap SET items = item100, total = 100000, versi = 2 WHERE rawat_id = 'R-U1';
    BEGIN
        UPDATE tagihan_ranap SET total = 100000, versi = 2 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'versi yang tidak naik diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET patient_id = 'P-LAIN', versi = 3 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'identitas tagihan dapat diubah';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET status = 'DITANGGUNG_JKN', versi = 3 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'BELUM berubah menjadi DITANGGUNG_JKN';
    EXCEPTION WHEN insufficient_privilege OR check_violation THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET batal = '[{"nomor_kuitansi":"KWR/X/9","total":1}]', versi = 3 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'riwayat batal diubah tanpa pembatalan';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    -- Bayar: nomor harus berformat, milik Puskesmas ini, dan sama dengan nilai penghitung bulannya.
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', versi = 3 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'LUNAS tanpa nomor kuitansi diterima';
    EXCEPTION WHEN check_violation THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KW/MANTANGAI/2026/01/0001', dibayar_at = now(), versi = 3 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'nomor kuitansi berformat lain diterima';
    EXCEPTION WHEN check_violation THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/BARIMBA/2026/01/0001', dibayar_at = now(), versi = 3 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'nomor kuitansi Puskesmas lain diterima';
    EXCEPTION WHEN check_violation THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/0001', dibayar_at = now(), versi = 3 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'nomor yang tidak dinaikkan penghitung diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    INSERT INTO nomor_kuitansi_ranap (facility_id, periode, terakhir) VALUES ('pkm-mantangai', '202601', 1);
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/0002', dibayar_at = now(), versi = 3 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'nomor di luar nilai penghitung diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    -- Waktu bayar dari aplikasi ditimpa jam database.
    UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/0001', dibayar_at = '2000-01-01 00:00+00', versi = 3
     WHERE rawat_id = 'R-U1';
    IF (SELECT abs(extract(epoch FROM now() - dibayar_at)) FROM tagihan_ranap WHERE rawat_id = 'R-U1') > 5 THEN
        RAISE EXCEPTION 'waktu bayar kiriman aplikasi tidak ditimpa jam database';
    END IF;

    -- Setelah LUNAS, rincian dan total terkunci dan setiap perubahan selain pembatalan ditolak.
    BEGIN
        UPDATE tagihan_ranap SET items = item25, total = 25000, versi = 4 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'rincian LUNAS dapat diubah';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET metode = 'QRIS (simulasi)', versi = 4 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'metode LUNAS dapat diubah';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET dibayar_at = now() + interval '1 day', versi = 4 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'waktu bayar LUNAS dapat diubah';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        DELETE FROM tagihan_ranap WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'DELETE tagihan diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    -- Pembatalan hari yang sama: LUNAS -> BELUM, kuitansi lama pindah ke riwayat batal, nomor aktif kosong, rincian tetap.
    BEGIN
        UPDATE tagihan_ranap SET status = 'BELUM', metode = '', nomor_kuitansi = '', dibayar_at = NULL, versi = 4 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'pembatalan tanpa catatan batal diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET status = 'BELUM', metode = '', nomor_kuitansi = '', dibayar_at = NULL, versi = 4,
               batal = '[{"nomor_kuitansi":"KWR/LAIN/1","total":100000}]' WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'catatan batal yang tidak cocok dengan kuitansi diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET status = 'BELUM', metode = '', nomor_kuitansi = '', dibayar_at = NULL, versi = 4,
               items = item25, total = 25000,
               batal = '[{"nomor_kuitansi":"KWR/MANTANGAI/2026/01/0001","total":100000}]' WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'rincian berubah saat pembatalan diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    UPDATE tagihan_ranap SET status = 'BELUM', metode = '', nomor_kuitansi = '', dibayar_at = NULL, versi = 4,
           batal = '[{"nomor_kuitansi":"KWR/MANTANGAI/2026/01/0001","total":100000,"alasan":"uji"}]' WHERE rawat_id = 'R-U1';
    -- Setelah dibatalkan, rincian dapat direvisi; riwayat batal tidak bisa dihapus.
    UPDATE tagihan_ranap SET items = item25, total = 25000, versi = 5 WHERE rawat_id = 'R-U1';
    BEGIN
        UPDATE tagihan_ranap SET batal = '[]', versi = 6 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'riwayat batal dapat dihapus';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    -- Nomor yang pernah dibatalkan tidak dapat dipakai lagi walau penghitung masih menunjuk nomor itu.
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/0001', dibayar_at = now(), versi = 6 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'nomor batal dipakai lagi';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    -- Varian berlapis nol dari nomor yang sama ("00001" vs "0001") tidak lolos sebagai nomor lain.
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/00001', dibayar_at = now(), versi = 6 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'nomor batal berlapis nol dipakai lagi';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/000001', dibayar_at = now(), versi = 6 WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'nomor batal berlapis enam digit dipakai lagi';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    -- Tagih ulang dengan nomor baru (penghitung naik satu).
    UPDATE nomor_kuitansi_ranap SET terakhir = 2 WHERE facility_id = 'pkm-mantangai' AND periode = '202601';
    UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'QRIS (simulasi)', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/0002', dibayar_at = now(), versi = 6
     WHERE rawat_id = 'R-U1';

    -- Nomor kuitansi aktif unik per Puskesmas: nomor yang sama di tagihan lain ditolak.
    INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, items, total, dibuka_at, diubah_at)
    VALUES ('R-U2', 'pkm-mantangai', 'P-U', 'UMUM', item25, 25000, now(), now());
    BEGIN
        UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/0002', dibayar_at = now(), versi = 2
         WHERE rawat_id = 'R-U2';
        RAISE EXCEPTION 'nomor kuitansi ganda diterima';
    EXCEPTION WHEN unique_violation THEN NULL; END;

    -- Pembatalan di hari lain ditolak: geser waktu bayar ke dua hari lalu dengan trigger dimatikan (session_replication_role, hanya di uji ini).
    SET LOCAL session_replication_role = replica;
    UPDATE tagihan_ranap SET dibayar_at = now() - interval '2 days' WHERE rawat_id = 'R-U1';
    SET LOCAL session_replication_role = origin;
    BEGIN
        UPDATE tagihan_ranap SET status = 'BELUM', metode = '', nomor_kuitansi = '', dibayar_at = NULL, versi = 7,
               batal = '[{"nomor_kuitansi":"KWR/MANTANGAI/2026/01/0001","total":100000,"alasan":"uji"},
                         {"nomor_kuitansi":"KWR/MANTANGAI/2026/01/0002","total":25000,"alasan":"uji"}]' WHERE rawat_id = 'R-U1';
        RAISE EXCEPTION 'pembatalan hari lain diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    -- Penghitung nomor: mulai dari 1, naik satu, tidak turun, tidak dihapus.
    BEGIN
        INSERT INTO nomor_kuitansi_ranap (facility_id, periode, terakhir) VALUES ('pkm-mantangai', '209912', 5);
        RAISE EXCEPTION 'penghitung dimulai dari selain 1';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    INSERT INTO nomor_kuitansi_ranap (facility_id, periode, terakhir) VALUES ('pkm-mantangai', '209912', 1);
    UPDATE nomor_kuitansi_ranap SET terakhir = 2 WHERE facility_id = 'pkm-mantangai' AND periode = '209912';
    BEGIN
        UPDATE nomor_kuitansi_ranap SET terakhir = 9 WHERE facility_id = 'pkm-mantangai' AND periode = '209912';
        RAISE EXCEPTION 'penghitung melompat';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;
    BEGIN
        DELETE FROM nomor_kuitansi_ranap;
        RAISE EXCEPTION 'DELETE penghitung diterima';
    EXCEPTION WHEN insufficient_privilege THEN NULL; END;

    -- Registri QR menerima jenis KWR dan tetap menolak jenis asing.
    INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, sidik_sah)
    VALUES ('KWRKWRKWRKWRKWRKWRKWRK', 'KWR', 'KWR/MANTANGAI/2026/01/0002', 'pkm-mantangai', 'Kuitansi Rawat Inap', 'Puskesmas Mantangai', now(), true);
    BEGIN
        INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, sidik_sah)
        VALUES ('ZZZZZZZZZZZZZZZZZZZZZZ', 'XYZ', 'X', 'pkm-mantangai', 'X', 'X', now(), true);
        RAISE EXCEPTION 'jenis dokumen_terbit asing diterima';
    EXCEPTION WHEN check_violation THEN NULL; END;
    SELECT count(*) INTO n FROM dokumen_terbit WHERE jenis = 'KWR';
    IF n <> 1 THEN RAISE EXCEPTION 'jenis KWR tidak tercatat'; END IF;
END;
$$;

ROLLBACK;
