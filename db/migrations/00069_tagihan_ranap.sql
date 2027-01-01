-- +goose Up
-- Tagihan rawat inap di Kasir (Gelombang 2a): satu baris per rawatan (rawat_id = ID rawat inap), tanpa DELETE.
--   penjamin  UMUM atau BPJS, dibekukan saat tagihan dibuka (setelah pasien pulang). BPJS selalu DITANGGUNG_JKN: tanpa
--             rincian, tanpa kuitansi, tanpa pembayaran pasien. Kepesertaan yang tidak aktif diperlakukan sebagai UMUM.
--   items     rincian (jsonb): kode tarif Perda, tarif, jumlah, asal (OTOMATIS, OBAT, MANUAL), ref (ID permintaan obat).
--   total     rupiah bulat (integer), selalu sama dengan jumlah seluruh baris rincian.
--   batal     riwayat kuitansi yang dibatalkan (append-only); nomor kuitansi yang dibatalkan tidak pernah dipakai lagi.
--   versi     naik satu pada setiap perubahan; aplikasi memakainya untuk menolak formulir Kasir yang sudah usang.
--   dibayar_at waktu bayar resmi adalah jam database: trigger menimpa nilai kiriman aplikasi saat BELUM menjadi LUNAS, jadi
--             jendela pembatalan hari yang sama tidak dapat digeser oleh aplikasi.
-- Tanpa foreign key ke rawat_inap: catatan rawat inap dapat dipindahkan atau diarsipkan tanpa menyentuh tagihan.
CREATE TABLE tagihan_ranap (
    rawat_id       text        PRIMARY KEY CHECK (rawat_id <> ''),
    facility_id    text        NOT NULL REFERENCES facilities (id),
    patient_id     text        NOT NULL CHECK (patient_id <> ''),
    penjamin       text        NOT NULL CHECK (penjamin IN ('UMUM', 'BPJS')),
    status         text        NOT NULL DEFAULT 'BELUM' CHECK (status IN ('BELUM', 'LUNAS', 'DITANGGUNG_JKN')),
    items          jsonb       NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(items) = 'array'),
    total          integer     NOT NULL DEFAULT 0 CHECK (total >= 0),
    metode         text        NOT NULL DEFAULT '' CHECK (metode IN ('', 'Tunai', 'QRIS (simulasi)')),
    nomor_kuitansi text        NOT NULL DEFAULT '',
    dibayar_at     timestamptz,
    batal          jsonb       NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(batal) = 'array'),
    versi          integer     NOT NULL DEFAULT 1 CHECK (versi >= 1),
    dibuka_at      timestamptz NOT NULL,
    diubah_at      timestamptz NOT NULL,
    CONSTRAINT tagihan_ranap_status_konsisten CHECK (
        (status = 'BELUM' AND nomor_kuitansi = '' AND metode = '' AND dibayar_at IS NULL)
     OR (status = 'LUNAS' AND penjamin = 'UMUM' AND nomor_kuitansi <> '' AND metode <> '' AND dibayar_at IS NOT NULL AND total > 0)
     OR (status = 'DITANGGUNG_JKN' AND penjamin = 'BPJS' AND nomor_kuitansi = '' AND metode = '' AND dibayar_at IS NULL
         AND total = 0 AND items = '[]'::jsonb)),
    CONSTRAINT tagihan_ranap_bpjs_ditanggung CHECK (penjamin <> 'BPJS' OR status = 'DITANGGUNG_JKN')
);
CREATE INDEX tagihan_ranap_unit_status ON tagihan_ranap (facility_id, status);
-- Satu nomor kuitansi aktif hanya untuk satu tagihan per Puskesmas.
CREATE UNIQUE INDEX tagihan_ranap_nomor ON tagihan_ranap (facility_id, nomor_kuitansi) WHERE nomor_kuitansi <> '';

-- Penghitung nomor kuitansi KWR/<UNIT>/<YYYY>/<MM>/<NNNN>: satu baris per Puskesmas dan bulan (WIB). Dinaikkan atomik
-- dalam transaksi pembayaran (INSERT ... ON CONFLICT DO UPDATE), jadi dua kasir tidak pernah mendapat nomor yang sama
-- dan pembayaran yang gagal tidak meninggalkan lubang nomor.
CREATE TABLE nomor_kuitansi_ranap (
    facility_id text    NOT NULL REFERENCES facilities (id),
    periode     text    NOT NULL CHECK (periode ~ '^[0-9]{6}$'),
    terakhir    integer NOT NULL CHECK (terakhir >= 1),
    PRIMARY KEY (facility_id, periode)
);

-- Dua waktu jatuh pada hari kalender WIB yang sama (bukan UTC: pukul 00.30 WIB masih hari sebelumnya menurut UTC).
CREATE FUNCTION tagihan_ranap_hari_sama(a timestamptz, b timestamptz) RETURNS boolean LANGUAGE sql IMMUTABLE AS 'SELECT (a AT TIME ZONE ''Asia/Jakarta'')::date = (b AT TIME ZONE ''Asia/Jakarta'')::date';

-- +goose StatementBegin
CREATE FUNCTION tagihan_ranap_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    jumlah_baris bigint;
    n_lama       integer;
    terakhir     jsonb;
    bagian       text[];
    n_hitung     integer;
BEGIN
    -- Rincian dan total selalu konsisten: jumlah tiap baris = tarif x qty (qty >= 1), total = jumlah seluruh baris.
    IF EXISTS (SELECT 1 FROM jsonb_array_elements(NEW.items) e
                WHERE jsonb_typeof(e) <> 'object' OR (e->>'qty') IS NULL OR (e->>'tarif') IS NULL OR (e->>'jumlah') IS NULL
                   OR (e->>'qty')::integer < 1 OR (e->>'tarif')::integer < 0
                   OR (e->>'jumlah')::bigint <> (e->>'tarif')::bigint * (e->>'qty')::bigint) THEN
        RAISE EXCEPTION 'rincian tagihan rawat inap % tidak konsisten', NEW.rawat_id USING ERRCODE = 'check_violation';
    END IF;
    SELECT coalesce(sum((e->>'jumlah')::bigint), 0) INTO jumlah_baris FROM jsonb_array_elements(NEW.items) e;
    IF jumlah_baris <> NEW.total THEN
        RAISE EXCEPTION 'total tagihan rawat inap % tidak sama dengan jumlah rincian', NEW.rawat_id USING ERRCODE = 'check_violation';
    END IF;

    IF TG_OP = 'INSERT' THEN
        IF NEW.status NOT IN ('BELUM', 'DITANGGUNG_JKN') OR NEW.batal <> '[]'::jsonb OR NEW.versi <> 1 THEN
            RAISE EXCEPTION 'tagihan rawat inap % harus dibuka BELUM atau DITANGGUNG_JKN tanpa riwayat batal', NEW.rawat_id
                USING ERRCODE = 'insufficient_privilege';
        END IF;
        RETURN NEW;
    END IF;

    IF ROW(OLD.rawat_id, OLD.facility_id, OLD.patient_id, OLD.penjamin, OLD.dibuka_at)
       IS DISTINCT FROM ROW(NEW.rawat_id, NEW.facility_id, NEW.patient_id, NEW.penjamin, NEW.dibuka_at) THEN
        RAISE EXCEPTION 'identitas tagihan rawat inap % tidak dapat diubah', OLD.rawat_id USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.versi <> OLD.versi + 1 THEN
        RAISE EXCEPTION 'versi tagihan rawat inap % harus naik satu', OLD.rawat_id USING ERRCODE = 'insufficient_privilege';
    END IF;

    IF OLD.status = 'DITANGGUNG_JKN' THEN
        RAISE EXCEPTION 'tagihan rawat inap % ditanggung JKN dan tidak dapat diubah', OLD.rawat_id USING ERRCODE = 'insufficient_privilege';
    END IF;

    IF OLD.status = 'LUNAS' THEN
        -- Rincian dan total terkunci saat LUNAS. Satu-satunya perubahan yang sah adalah pembatalan pada hari pembayaran
        -- (LUNAS menjadi BELUM): kuitansi lama pindah ke riwayat batal, nomor aktif dikosongkan, rincian tetap sama agar
        -- Kasir dapat merevisi lalu menagih ulang dengan nomor kuitansi baru.
        IF NEW.status <> 'BELUM' THEN
            RAISE EXCEPTION 'tagihan rawat inap % sudah lunas; hanya dapat dibatalkan pada hari pembayaran', OLD.rawat_id
                USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF NOT tagihan_ranap_hari_sama(OLD.dibayar_at, now()) THEN
            RAISE EXCEPTION 'kuitansi % hanya dapat dibatalkan pada hari pembayaran', OLD.nomor_kuitansi USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF NEW.items IS DISTINCT FROM OLD.items OR NEW.total <> OLD.total THEN
            RAISE EXCEPTION 'rincian tidak boleh berubah pada saat pembatalan kuitansi %', OLD.nomor_kuitansi USING ERRCODE = 'insufficient_privilege';
        END IF;
        n_lama := jsonb_array_length(OLD.batal);
        IF jsonb_array_length(NEW.batal) <> n_lama + 1
           OR (SELECT coalesce(jsonb_agg(v ORDER BY o), '[]'::jsonb) FROM jsonb_array_elements(NEW.batal) WITH ORDINALITY t(v, o) WHERE o <= n_lama)
              IS DISTINCT FROM OLD.batal THEN
            RAISE EXCEPTION 'pembatalan kuitansi % harus menambah tepat satu catatan riwayat batal', OLD.nomor_kuitansi USING ERRCODE = 'insufficient_privilege';
        END IF;
        terakhir := NEW.batal -> (jsonb_array_length(NEW.batal) - 1);
        IF terakhir->>'nomor_kuitansi' IS DISTINCT FROM OLD.nomor_kuitansi OR (terakhir->>'total')::bigint IS DISTINCT FROM OLD.total::bigint THEN
            RAISE EXCEPTION 'catatan batal tidak cocok dengan kuitansi %', OLD.nomor_kuitansi USING ERRCODE = 'insufficient_privilege';
        END IF;
        RETURN NEW;
    END IF;

    -- OLD.status = BELUM: rincian boleh berubah; riwayat batal tidak; penutupan hanya menjadi LUNAS.
    IF NEW.status = 'DITANGGUNG_JKN' THEN
        RAISE EXCEPTION 'tagihan rawat inap % tidak dapat diubah menjadi DITANGGUNG_JKN', OLD.rawat_id USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.batal IS DISTINCT FROM OLD.batal THEN
        RAISE EXCEPTION 'riwayat batal tagihan rawat inap % hanya bertambah lewat pembatalan kuitansi', OLD.rawat_id USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.status = 'LUNAS' THEN
        -- Waktu bayar resmi adalah jam database; nilai kiriman aplikasi ditimpa.
        NEW.dibayar_at := now();
        -- Nomor kuitansi harus KWR/<UNIT>/<YYYY>/<MM>/<NNNN> milik Puskesmas ini, dan urutannya sama dengan nilai penghitung
        -- bulan itu yang baru dinaikkan di transaksi ini (tiap nomor terbit sekali), bukan nomor yang pernah dibatalkan.
        IF NEW.nomor_kuitansi !~ '^KWR/[A-Z0-9-]+/[0-9]{4}/[0-9]{2}/[0-9]{4,9}$' THEN
            RAISE EXCEPTION 'nomor kuitansi % tidak berformat KWR/<UNIT>/<YYYY>/<MM>/<NNNN>', NEW.nomor_kuitansi USING ERRCODE = 'check_violation';
        END IF;
        bagian := string_to_array(NEW.nomor_kuitansi, '/');
        IF bagian[2] <> upper(regexp_replace(NEW.facility_id, '^pkm-', '')) THEN
            RAISE EXCEPTION 'nomor kuitansi % bukan milik Puskesmas %', NEW.nomor_kuitansi, NEW.facility_id USING ERRCODE = 'check_violation';
        END IF;
        SELECT n.terakhir INTO n_hitung FROM nomor_kuitansi_ranap n WHERE n.facility_id = NEW.facility_id AND n.periode = bagian[3] || bagian[4];
        -- Bentuk baku persis (urutan empat digit berlapis nol, lebih panjang hanya bila melewati 9999), supaya "0001" dan
        -- "00001" tidak dianggap nomor berbeda oleh pemeriksaan teks (riwayat batal, indeks unik).
        IF n_hitung IS NULL OR NEW.nomor_kuitansi <> format('KWR/%s/%s/%s/%s', bagian[2], bagian[3], bagian[4],
                                                              CASE WHEN n_hitung < 10000 THEN lpad(n_hitung::text, 4, '0') ELSE n_hitung::text END) THEN
            RAISE EXCEPTION 'nomor kuitansi % tidak berasal dari penghitung', NEW.nomor_kuitansi USING ERRCODE = 'insufficient_privilege';
        END IF;
        IF EXISTS (SELECT 1 FROM jsonb_array_elements(NEW.batal) b WHERE b->>'nomor_kuitansi' = NEW.nomor_kuitansi) THEN
            RAISE EXCEPTION 'nomor kuitansi % pernah dibatalkan dan tidak dapat dipakai lagi', NEW.nomor_kuitansi USING ERRCODE = 'insufficient_privilege';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER tagihan_ranap_jaga_ubah BEFORE INSERT OR UPDATE ON tagihan_ranap FOR EACH ROW EXECUTE FUNCTION tagihan_ranap_jaga();
CREATE TRIGGER tagihan_ranap_tanpa_hapus BEFORE DELETE ON tagihan_ranap FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER tagihan_ranap_tanpa_truncate BEFORE TRUNCATE ON tagihan_ranap FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Penghitung hanya boleh naik satu per perubahan dan tidak boleh dihapus.
-- +goose StatementBegin
CREATE FUNCTION nomor_kuitansi_ranap_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND (NEW.facility_id <> OLD.facility_id OR NEW.periode <> OLD.periode OR NEW.terakhir <> OLD.terakhir + 1) THEN
        RAISE EXCEPTION 'penghitung nomor kuitansi rawat inap hanya dapat naik satu' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF TG_OP = 'INSERT' AND NEW.terakhir <> 1 THEN
        RAISE EXCEPTION 'penghitung nomor kuitansi rawat inap dimulai dari 1' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER nomor_kuitansi_ranap_jaga_ubah BEFORE INSERT OR UPDATE ON nomor_kuitansi_ranap FOR EACH ROW EXECUTE FUNCTION nomor_kuitansi_ranap_jaga();
CREATE TRIGGER nomor_kuitansi_ranap_tanpa_hapus BEFORE DELETE ON nomor_kuitansi_ranap FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER nomor_kuitansi_ranap_tanpa_truncate BEFORE TRUNCATE ON nomor_kuitansi_ranap FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Registri QR: jenis KWR (kuitansi rawat inap) dipakai di PR berikutnya; CHECK diperluas lebih dulu.
ALTER TABLE dokumen_terbit DROP CONSTRAINT dokumen_terbit_jenis_check;
ALTER TABLE dokumen_terbit ADD CONSTRAINT dokumen_terbit_jenis_check
    CHECK (jenis IN ('KWT', 'KWR', 'LAB', 'LKD', 'RMR', 'RJK', 'SKI', 'SBBK', 'SKL', 'SKS'));

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
        GRANT SELECT, INSERT, UPDATE ON tagihan_ranap TO rme_app;
        GRANT SELECT, INSERT, UPDATE ON nomor_kuitansi_ranap TO rme_app;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS tagihan_ranap;
DROP TABLE IF EXISTS nomor_kuitansi_ranap;
DROP FUNCTION IF EXISTS tagihan_ranap_jaga();
DROP FUNCTION IF EXISTS tagihan_ranap_hari_sama(timestamptz, timestamptz);
DROP FUNCTION IF EXISTS nomor_kuitansi_ranap_jaga();
-- NOT VALID: dokumen_terbit tanpa DELETE, jadi baris KWR yang sudah tercatat tidak boleh membuat rollback skema gagal.
ALTER TABLE dokumen_terbit DROP CONSTRAINT dokumen_terbit_jenis_check;
ALTER TABLE dokumen_terbit ADD CONSTRAINT dokumen_terbit_jenis_check
    CHECK (jenis IN ('KWT', 'LAB', 'LKD', 'RMR', 'RJK', 'SKI', 'SBBK', 'SKL', 'SKS')) NOT VALID;
