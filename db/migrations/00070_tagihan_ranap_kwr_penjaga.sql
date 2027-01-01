-- +goose Up
-- Tagihan rawat inap, tahap 2a-2: kuitansi KWR ber-QR, rekap kas, dan penjaga dokumen yatim. Tidak mengubah struktur tabel.
--
-- 1. Tiga indeks parsial untuk rekap kas harian (semua filter facility_id):
--      LUNAS menurut dibayar_at; baris yang punya riwayat batal (jarang); DITANGGUNG_JKN menurut dibuka_at.
-- 2. Penjaga dokumen yatim (constraint trigger, diperiksa saat COMMIT): registri QR dan tagihan berubah dalam satu transaksi
--    (aplikasi), dan database menolak transaksi yang meninggalkan
--      - tagihan LUNAS tanpa baris dokumen_terbit jenis KWR berstatus SAH untuk nomor kuitansinya, atau
--      - baris dokumen_terbit KWR berstatus SAH untuk nomor yang ada di riwayat batal (semua versi cetak/kunci HMAC).
--    Sengaja tidak mewajibkan adanya baris DIBATALKAN: tagihan LUNAS dari 2a-1 (sebelum registri) boleh dibatalkan.
CREATE INDEX tagihan_ranap_lunas_hari ON tagihan_ranap (facility_id, dibayar_at) WHERE status = 'LUNAS';
CREATE INDEX tagihan_ranap_ada_batal ON tagihan_ranap (facility_id) WHERE batal <> '[]'::jsonb;
CREATE INDEX tagihan_ranap_jkn_hari ON tagihan_ranap (facility_id, dibuka_at) WHERE status = 'DITANGGUNG_JKN';

-- Ada catatan batal berwaktu dalam [dari, sampai). Dipakai rekap kas (sqlc tidak dapat mengurai subkueri jsonb_array_elements).
CREATE FUNCTION tagihan_ranap_ada_batal_antara(batal jsonb, dari timestamptz, sampai timestamptz) RETURNS boolean LANGUAGE sql STABLE AS
    'SELECT EXISTS (SELECT 1 FROM jsonb_array_elements(batal) e WHERE (e->>''waktu'')::timestamptz >= dari AND (e->>''waktu'')::timestamptz < sampai)';

-- +goose StatementBegin
CREATE FUNCTION tagihan_ranap_cek_dokumen() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    b jsonb;
BEGIN
    IF NEW.status = 'LUNAS' AND NOT EXISTS (
        SELECT 1 FROM dokumen_terbit d
         WHERE d.jenis = 'KWR' AND d.facility_id = NEW.facility_id AND d.nomor = NEW.nomor_kuitansi AND d.status = 'SAH') THEN
        RAISE EXCEPTION 'tagihan rawat inap % lunas tanpa dokumen KWR sah untuk nomor %', NEW.rawat_id, NEW.nomor_kuitansi
            USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    FOR b IN SELECT e FROM jsonb_array_elements(NEW.batal) e LOOP
        IF EXISTS (
            SELECT 1 FROM dokumen_terbit d
             WHERE d.jenis = 'KWR' AND d.facility_id = NEW.facility_id AND d.nomor = b->>'nomor_kuitansi' AND d.status = 'SAH') THEN
            RAISE EXCEPTION 'dokumen KWR nomor % masih sah padahal kuitansinya dibatalkan (tagihan %)', b->>'nomor_kuitansi', NEW.rawat_id
                USING ERRCODE = 'integrity_constraint_violation';
        END IF;
    END LOOP;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER tagihan_ranap_cek_dokumen AFTER INSERT OR UPDATE ON tagihan_ranap
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION tagihan_ranap_cek_dokumen();

-- +goose Down
DROP TRIGGER IF EXISTS tagihan_ranap_cek_dokumen ON tagihan_ranap;
DROP FUNCTION IF EXISTS tagihan_ranap_cek_dokumen();
DROP FUNCTION IF EXISTS tagihan_ranap_ada_batal_antara(jsonb, timestamptz, timestamptz);
DROP INDEX IF EXISTS tagihan_ranap_jkn_hari;
DROP INDEX IF EXISTS tagihan_ranap_ada_batal;
DROP INDEX IF EXISTS tagihan_ranap_lunas_hari;
