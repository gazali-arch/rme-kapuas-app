-- Uji migrasi 00070: penjaga dokumen yatim (constraint trigger) dan fungsi pencarian batal untuk rekap kas.
\set ON_ERROR_STOP on

BEGIN;

DO $$
DECLARE
    item25 constant jsonb := '[{"kode":"E.1","uraian":"Administrasi","satuan":"Per Kunjungan","tarif":25000,"qty":1,"jumlah":25000,"asal":"OTOMATIS"}]';
    n integer;
BEGIN
    -- Fungsi pencarian batal: rentang [dari, sampai) menurut waktu catatan; beberapa catatan dalam satu tagihan.
    IF NOT tagihan_ranap_ada_batal_antara('[{"waktu":"2026-03-09T10:00:00+07:00"}]', '2026-03-09 00:00+07', '2026-03-10 00:00+07') THEN RAISE EXCEPTION 'batal dalam rentang tidak ditemukan'; END IF;
    IF tagihan_ranap_ada_batal_antara('[{"waktu":"2026-03-10T00:00:00+07:00"}]', '2026-03-09 00:00+07', '2026-03-10 00:00+07') THEN RAISE EXCEPTION 'batas atas rentang harus eksklusif'; END IF;
    IF NOT tagihan_ranap_ada_batal_antara('[{"waktu":"2026-03-01T10:00:00+07:00"},{"waktu":"2026-03-09T23:59:59+07:00"}]', '2026-03-09 00:00+07', '2026-03-10 00:00+07') THEN RAISE EXCEPTION 'catatan kedua dalam rentang tidak ditemukan'; END IF;
    IF NOT tagihan_ranap_ada_batal_antara('[{"waktu":"2026-03-09T17:30:00Z"}]', '2026-03-10 00:00+07', '2026-03-11 00:00+07') THEN RAISE EXCEPTION '17.30 UTC harus jatuh pada hari berikutnya menurut WIB'; END IF;
    IF tagihan_ranap_ada_batal_antara('[]', '2026-03-09 00:00+07', '2026-03-10 00:00+07') THEN RAISE EXCEPTION 'riwayat kosong dianggap ada batal'; END IF;

    -- Tagihan BELUM dan penghitung.
    INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, items, total, dibuka_at, diubah_at)
    VALUES ('R-W1', 'pkm-mantangai', 'P-W', 'UMUM', item25, 25000, now(), now());
    INSERT INTO nomor_kuitansi_ranap (facility_id, periode, terakhir) VALUES ('pkm-mantangai', '202601', 1);

    -- 1. LUNAS tanpa dokumen KWR sah ditolak saat commit.
    UPDATE tagihan_ranap SET status = 'LUNAS', metode = 'Tunai', nomor_kuitansi = 'KWR/MANTANGAI/2026/01/0001', dibayar_at = now(), versi = 2 WHERE rawat_id = 'R-W1';
    BEGIN
        SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
        RAISE EXCEPTION 'LUNAS tanpa dokumen KWR diterima';
    EXCEPTION WHEN integrity_constraint_violation THEN NULL; END;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;

    -- 2. Dokumen KWR untuk nomor lain (atau jenis lain, atau unit lain) tidak cukup.
    INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, sidik_sah)
    VALUES ('AAAAAAAAAAAAAAAAAAAAAA', 'KWR', 'KWR/MANTANGAI/2026/01/0009', 'pkm-mantangai', 'Kuitansi Rawat Inap', 'Puskesmas Mantangai', now(), true),
           ('BBBBBBBBBBBBBBBBBBBBBB', 'KWT', 'KWR/MANTANGAI/2026/01/0001', 'pkm-mantangai', 'Kuitansi Retribusi', 'Puskesmas Mantangai', now(), true),
           ('CCCCCCCCCCCCCCCCCCCCCC', 'KWR', 'KWR/MANTANGAI/2026/01/0001', 'pkm-palingkau', 'Kuitansi Rawat Inap', 'Puskesmas Palingkau', now(), true);
    BEGIN
        UPDATE tagihan_ranap SET versi = versi WHERE false;
        SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
        RAISE EXCEPTION 'dokumen nomor/jenis/unit lain dianggap cukup';
    EXCEPTION WHEN integrity_constraint_violation THEN NULL; END;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;

    -- 3. Dokumen yang tepat (dua versi cetak/kunci HMAC untuk nomor yang sama) memenuhi penjaga.
    INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, sidik_sah, kunci_versi)
    VALUES ('DDDDDDDDDDDDDDDDDDDDDD', 'KWR', 'KWR/MANTANGAI/2026/01/0001', 'pkm-mantangai', 'Kuitansi Rawat Inap', 'Puskesmas Mantangai', now(), true, 1),
           ('EEEEEEEEEEEEEEEEEEEEEE', 'KWR', 'KWR/MANTANGAI/2026/01/0001', 'pkm-mantangai', 'Kuitansi Rawat Inap', 'Puskesmas Mantangai', now(), true, 2);
    -- Pemicu dijalankan ulang oleh pembaruan baris tagihan (constraint trigger hanya memeriksa baris yang disentuh).
    UPDATE tagihan_ranap SET versi = versi WHERE rawat_id = 'R-W1' AND false;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;

    -- 4. Pembatalan: kuitansi pindah ke riwayat batal. Selama masih ada baris SAH untuk nomor itu (walau hanya satu versi kunci),
    --    transaksi ditolak; semua versi harus DIBATALKAN.
    UPDATE tagihan_ranap SET status = 'BELUM', metode = '', nomor_kuitansi = '', dibayar_at = NULL, versi = 3,
           batal = '[{"nomor_kuitansi":"KWR/MANTANGAI/2026/01/0001","total":25000,"alasan":"uji"}]' WHERE rawat_id = 'R-W1';
    BEGIN
        SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
        RAISE EXCEPTION 'batal dengan dokumen masih SAH diterima';
    EXCEPTION WHEN integrity_constraint_violation THEN NULL; END;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;
    UPDATE dokumen_terbit SET status = 'DIBATALKAN', status_at = now(), alasan_status = 'uji' WHERE kode = 'DDDDDDDDDDDDDDDDDDDDDD';
    BEGIN
        SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
        RAISE EXCEPTION 'batal dengan satu versi kunci masih SAH diterima (rotasi kunci HMAC)';
    EXCEPTION WHEN integrity_constraint_violation THEN NULL; END;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;
    UPDATE dokumen_terbit SET status = 'DIBATALKAN', status_at = now(), alasan_status = 'uji' WHERE kode = 'EEEEEEEEEEEEEEEEEEEEEE';
    SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;

    -- 5. Dokumen unit lain atau jenis lain dengan nomor yang sama (tetap SAH) tidak menghalangi pembatalan.
    SELECT count(*) INTO n FROM dokumen_terbit WHERE nomor = 'KWR/MANTANGAI/2026/01/0001' AND status = 'SAH';
    IF n <> 2 THEN RAISE EXCEPTION 'dokumen jenis/unit lain ikut terbatalkan (% SAH, want 2)', n; END IF;

    -- 6. Tagihan DITANGGUNG_JKN dan BELUM tidak memerlukan dokumen.
    INSERT INTO tagihan_ranap (rawat_id, facility_id, patient_id, penjamin, status, dibuka_at, diubah_at)
    VALUES ('R-W2', 'pkm-mantangai', 'P-W', 'BPJS', 'DITANGGUNG_JKN', now(), now());
    SET CONSTRAINTS tagihan_ranap_cek_dokumen IMMEDIATE;
    SET CONSTRAINTS tagihan_ranap_cek_dokumen DEFERRED;
END;
$$;

ROLLBACK;
