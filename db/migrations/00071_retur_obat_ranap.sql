-- +goose Up
-- Retur obat rawat inap ke Apotek (Gelombang 2b-1): pengajuan oleh perawat atau bidan, penerimaan fisik oleh apoteker.
--
-- Mengapa tabel sendiri: baris rawat_inap terkunci setelah pasien pulang (00017) sedangkan retur justru terjadi sekitar
-- pemulangan, dan penyerahan_obat tidak pernah diubah (tanpa UPDATE, juga bagi rme_app, 00041). Retur mengacu ke
-- penyerahan lewat kunci_serah (rawat_id/permintaan_id, sama dengan apotek.KunciSerah) dan ke batch asal (stok_id).
--
--   retur_obat_ranap          kepala: siapa, kapan, alasan, status (DIAJUKAN lalu DITERIMA, DITOLAK, atau BATAL). Waktu
--                             pengajuan dan putusan adalah jam database; aplikasi tidak dapat menggesernya.
--   retur_obat_ranap_baris    obat yang diajukan (kode KFA dan jumlah). Tanpa UPDATE dan DELETE.
--   retur_obat_ranap_terima   hasil pemeriksaan fisik Apotek per batch asal dan kondisi (LAYAK, RUSAK, TERBUKA,
--                             KEDALUWARSA). Hanya LAYAK yang menambah stok tersedia (dilakukan aplikasi dalam transaksi
--                             yang sama, mutasi MASUK_RETUR); yang lain hanya tercatat sebagai bahan daftar pemusnahan.
--   retur_obat_ranap_kunci    satu baris per penyerahan; dikunci (upsert) oleh pengajuan, penerimaan, dan pembatalan supaya
--                             ketiganya berurutan. Pemeriksaan batas jumlah berjalan di bawah kunci ini.
--
-- Batas jumlah dihitung di database dari penyerahan_obat.isi (bukan angka kiriman aplikasi): jumlah yang diajukan atau
-- diterima per obat tidak melebihi jumlah yang diserahkan, dan jumlah diterima per batch tidak melebihi alokasi batch itu.
-- Racikan, bahan racikan, dan obat tebus luar tidak pernah dapat diretur. Pemeriksaan yang sama berjalan sebagai constraint
-- trigger saat COMMIT (juga di bawah kunci), jadi penulis lain pun tidak dapat melewati batas.

CREATE TABLE retur_obat_ranap (
    id               bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    facility_id      text        NOT NULL REFERENCES facilities (id),
    rawat_id         text        NOT NULL CHECK (rawat_id <> ''),
    permintaan_id    text        NOT NULL CHECK (permintaan_id <> ''),
    kunci_serah      text        NOT NULL,
    status           text        NOT NULL DEFAULT 'DIAJUKAN' CHECK (status IN ('DIAJUKAN', 'DITERIMA', 'DITOLAK', 'BATAL')),
    alasan_kode      text        NOT NULL CHECK (alasan_kode IN ('DOSIS_BERUBAH', 'PASIEN_PULANG', 'PASIEN_MENINGGAL', 'SALAH_OBAT',
                                                                 'ALERGI_EFEK_SAMPING', 'PINDAH_RAWAT', 'LAINNYA')),
    alasan           text        NOT NULL CHECK (char_length(alasan) BETWEEN 5 AND 200),
    diajukan_oleh_id text        NOT NULL CHECK (diajukan_oleh_id <> ''),
    diajukan_oleh    text        NOT NULL CHECK (diajukan_oleh <> ''),
    diajukan_peran   text        NOT NULL CHECK (diajukan_peran IN ('perawat', 'bidan')),
    diajukan_at      timestamptz NOT NULL DEFAULT now(),
    diputus_oleh_id  text        NOT NULL DEFAULT '',
    diputus_oleh     text        NOT NULL DEFAULT '',
    diputus_peran    text        NOT NULL DEFAULT '',
    diputus_at       timestamptz,
    catatan_putus    text        NOT NULL DEFAULT '' CHECK (char_length(catatan_putus) <= 200),
    CONSTRAINT retur_obat_ranap_kunci_sah CHECK (kunci_serah = rawat_id || '/' || permintaan_id),
    CONSTRAINT retur_obat_ranap_putusan CHECK (
        (status = 'DIAJUKAN' AND diputus_at IS NULL AND diputus_oleh_id = '' AND diputus_oleh = '' AND diputus_peran = '' AND catatan_putus = '')
     OR (status IN ('DITERIMA', 'DITOLAK') AND diputus_at IS NOT NULL AND diputus_oleh_id <> '' AND diputus_oleh <> '' AND diputus_peran = 'apoteker_unit')
     OR (status = 'BATAL' AND diputus_at IS NOT NULL AND diputus_oleh_id <> '' AND diputus_oleh <> '' AND diputus_peran IN ('perawat', 'bidan'))),
    -- Pemisahan tugas: yang menerima atau menolak bukan akun yang mengajukan; yang membatalkan adalah akun yang mengajukan.
    CONSTRAINT retur_obat_ranap_pisah_tugas CHECK (status NOT IN ('DITERIMA', 'DITOLAK') OR diputus_oleh_id <> diajukan_oleh_id),
    CONSTRAINT retur_obat_ranap_batal_pengaju CHECK (status <> 'BATAL' OR diputus_oleh_id = diajukan_oleh_id),
    CONSTRAINT retur_obat_ranap_tolak_beralasan CHECK (status <> 'DITOLAK' OR char_length(catatan_putus) >= 5)
);
CREATE INDEX retur_obat_ranap_menunggu ON retur_obat_ranap (facility_id, diajukan_at) WHERE status = 'DIAJUKAN';
CREATE INDEX retur_obat_ranap_rawat ON retur_obat_ranap (facility_id, rawat_id);
CREATE INDEX retur_obat_ranap_per_serah ON retur_obat_ranap (facility_id, kunci_serah);

CREATE TABLE retur_obat_ranap_baris (
    retur_id bigint  NOT NULL REFERENCES retur_obat_ranap (id),
    kfa_kode text    NOT NULL CHECK (kfa_kode <> ''),
    nama     text    NOT NULL CHECK (nama <> ''),
    jumlah   integer NOT NULL CHECK (jumlah BETWEEN 1 AND 999),
    PRIMARY KEY (retur_id, kfa_kode)
);

-- kfa_kode, batch, ed, dan kondisi diisi trigger dari stok_obat dan jam database; nilai kiriman aplikasi ditimpa.
-- kondisi_input adalah penilaian apoteker; kondisi adalah hasil akhir (LAYAK menjadi KEDALUWARSA bila batch sudah lewat ED
-- menurut tanggal WIB database).
CREATE TABLE retur_obat_ranap_terima (
    id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    retur_id      bigint      NOT NULL REFERENCES retur_obat_ranap (id),
    stok_id       bigint      NOT NULL REFERENCES stok_obat (id),
    kfa_kode      text        NOT NULL,
    batch         text        NOT NULL,
    ed            date        NOT NULL,
    jumlah        integer     NOT NULL CHECK (jumlah BETWEEN 1 AND 999),
    kondisi_input text        NOT NULL CHECK (kondisi_input IN ('LAYAK', 'RUSAK', 'TERBUKA')),
    kondisi       text        NOT NULL CHECK (kondisi IN ('LAYAK', 'RUSAK', 'TERBUKA', 'KEDALUWARSA')),
    dicatat_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX retur_obat_ranap_terima_retur ON retur_obat_ranap_terima (retur_id);
CREATE INDEX retur_obat_ranap_terima_stok ON retur_obat_ranap_terima (stok_id);

CREATE TABLE retur_obat_ranap_kunci (
    facility_id text        NOT NULL REFERENCES facilities (id),
    kunci_serah text        NOT NULL CHECK (kunci_serah <> ''),
    dikunci_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (facility_id, kunci_serah)
);

-- Mengunci satu penyerahan sampai transaksi selesai (baris dibuat bila belum ada). Urutan kunci di semua jalur tulis:
-- kunci penyerahan, lalu baris retur, lalu baris stok (urut ED lalu ID, sama dengan urutan FEFO penyerahan).
CREATE FUNCTION retur_obat_ranap_kunci_ambil(p_unit text, p_kunci text) RETURNS void LANGUAGE sql AS
    'INSERT INTO retur_obat_ranap_kunci (facility_id, kunci_serah) VALUES (p_unit, p_kunci)
     ON CONFLICT (facility_id, kunci_serah) DO UPDATE SET dikunci_at = clock_timestamp()';

-- Batch kedaluwarsa bila tanggal ED sudah lewat menurut tanggal WIB pada waktu sekarang (bukan UTC). Parameter waktu ada
-- agar batas hari dapat diuji tanpa mengubah jam database.
CREATE FUNCTION retur_obat_ranap_kedaluwarsa(ed date, sekarang timestamptz DEFAULT now()) RETURNS boolean LANGUAGE sql STABLE AS
    'SELECT ed < (sekarang AT TIME ZONE ''Asia/Jakarta'')::date';

-- Obat yang dapat diretur pada satu penyerahan: satu baris per alokasi batch, dibaca dari penyerahan_obat.isi. Racikan,
-- bahan racikan, dan obat tebus luar tidak termasuk. Tidak ada baris bila penyerahan tidak ada di Puskesmas itu.
-- +goose StatementBegin
CREATE FUNCTION retur_obat_ranap_serah(p_unit text, p_kunci text)
RETURNS TABLE (kfa text, nama text, stok_id bigint, jml bigint) LANGUAGE sql STABLE AS $$
    SELECT b->>'kfa', b->>'nama', (a->>'batch_id')::bigint, (a->>'jumlah')::bigint
      FROM penyerahan_obat p
     CROSS JOIN LATERAL jsonb_array_elements(coalesce(p.isi->'baris', '[]'::jsonb)) b
     CROSS JOIN LATERAL jsonb_array_elements(coalesce(b->'alokasi', '[]'::jsonb)) a
     WHERE p.encounter_id = p_kunci AND p.facility_id = p_unit
       AND NOT coalesce((b->>'racikan')::boolean, false)
       AND NOT coalesce((b->>'bahan_racik')::boolean, false)
       AND NOT coalesce((b->>'tebus_luar')::boolean, false)
       AND coalesce((a->>'jumlah')::bigint, 0) > 0
$$;
-- +goose StatementEnd

-- Memeriksa batas jumlah satu penyerahan. Pemanggil wajib memegang kunci penyerahan (retur_obat_ranap_kunci_ambil).
--   per obat : diajukan (status DIAJUKAN) + diterima fisik (status DITERIMA) <= jumlah diserahkan (jumlah alokasi seluruh batch)
--   per batch: diterima fisik <= alokasi batch itu pada penyerahan
-- +goose StatementBegin
CREATE FUNCTION retur_obat_ranap_cek(p_unit text, p_kunci text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    x record;
BEGIN
    FOR x IN
        WITH serah_kfa AS (
            SELECT kfa, sum(jml) AS jml FROM retur_obat_ranap_serah(p_unit, p_kunci) GROUP BY kfa
        ), serah_stok AS (
            SELECT stok_id, sum(jml) AS jml FROM retur_obat_ranap_serah(p_unit, p_kunci) GROUP BY stok_id
        ), minta AS (
            SELECT bl.kfa_kode AS kfa, sum(bl.jumlah)::bigint AS jml
              FROM retur_obat_ranap h JOIN retur_obat_ranap_baris bl ON bl.retur_id = h.id
             WHERE h.facility_id = p_unit AND h.kunci_serah = p_kunci AND h.status = 'DIAJUKAN'
             GROUP BY bl.kfa_kode
        ), terima AS (
            SELECT t.kfa_kode AS kfa, t.stok_id, sum(t.jumlah)::bigint AS jml
              FROM retur_obat_ranap h JOIN retur_obat_ranap_terima t ON t.retur_id = h.id
             WHERE h.facility_id = p_unit AND h.kunci_serah = p_kunci AND h.status = 'DITERIMA'
             GROUP BY t.kfa_kode, t.stok_id
        ), terima_kfa AS (
            SELECT kfa, sum(jml)::bigint AS jml FROM terima GROUP BY kfa
        ), semua_kfa AS (
            SELECT kfa FROM minta UNION SELECT kfa FROM terima_kfa
        )
        SELECT 'kfa'::text AS jenis, k.kfa AS kode
          FROM semua_kfa k
          LEFT JOIN minta m ON m.kfa = k.kfa
          LEFT JOIN terima_kfa t ON t.kfa = k.kfa
          LEFT JOIN serah_kfa s ON s.kfa = k.kfa
         WHERE coalesce(m.jml, 0) + coalesce(t.jml, 0) > coalesce(s.jml, 0)
        UNION ALL
        SELECT 'batch', t.stok_id::text
          FROM terima t LEFT JOIN serah_stok s ON s.stok_id = t.stok_id
         WHERE t.jml > coalesce(s.jml, 0)
    LOOP
        IF x.jenis = 'kfa' THEN
            RAISE EXCEPTION 'retur obat % pada penyerahan % melebihi jumlah yang diserahkan', x.kode, p_kunci
                USING ERRCODE = 'check_violation', CONSTRAINT = 'retur_obat_ranap_melebihi_serah';
        END IF;
        RAISE EXCEPTION 'retur batch % pada penyerahan % melebihi alokasi batch itu', x.kode, p_kunci
            USING ERRCODE = 'check_violation', CONSTRAINT = 'retur_obat_ranap_batch_melebihi_alokasi';
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- Penjaga kepala retur: dibuka hanya sebagai DIAJUKAN; setelah itu hanya satu perpindahan sah (DITERIMA, DITOLAK, atau
-- BATAL) dan status akhir terkunci. DITERIMA mensyaratkan baris penerimaan yang tidak melebihi pengajuan per obat.
-- +goose StatementBegin
CREATE FUNCTION retur_obat_ranap_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.status <> 'DIAJUKAN' THEN
            RAISE EXCEPTION 'retur obat rawat inap harus dibuka dengan status DIAJUKAN' USING ERRCODE = 'insufficient_privilege';
        END IF;
        NEW.diajukan_at := now();
        RETURN NEW;
    END IF;

    IF ROW(OLD.id, OLD.facility_id, OLD.rawat_id, OLD.permintaan_id, OLD.kunci_serah, OLD.alasan_kode, OLD.alasan,
           OLD.diajukan_oleh_id, OLD.diajukan_oleh, OLD.diajukan_peran, OLD.diajukan_at)
       IS DISTINCT FROM ROW(NEW.id, NEW.facility_id, NEW.rawat_id, NEW.permintaan_id, NEW.kunci_serah, NEW.alasan_kode, NEW.alasan,
           NEW.diajukan_oleh_id, NEW.diajukan_oleh, NEW.diajukan_peran, NEW.diajukan_at) THEN
        RAISE EXCEPTION 'pengajuan retur obat % tidak dapat diubah', OLD.id USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.status <> 'DIAJUKAN' THEN
        RAISE EXCEPTION 'retur obat % sudah % dan tidak dapat diubah', OLD.id, OLD.status USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.status = 'DIAJUKAN' THEN
        RAISE EXCEPTION 'retur obat % harus diputuskan (DITERIMA, DITOLAK, atau BATAL)', OLD.id USING ERRCODE = 'insufficient_privilege';
    END IF;
    NEW.diputus_at := now();

    IF NEW.status = 'DITERIMA' THEN
        IF NOT EXISTS (SELECT 1 FROM retur_obat_ranap_terima t WHERE t.retur_id = NEW.id) THEN
            RAISE EXCEPTION 'retur obat % diterima tanpa baris penerimaan', NEW.id USING ERRCODE = 'check_violation';
        END IF;
        IF EXISTS (
            SELECT 1
              FROM (SELECT t.kfa_kode, sum(t.jumlah) AS jml FROM retur_obat_ranap_terima t WHERE t.retur_id = NEW.id GROUP BY t.kfa_kode) t
              LEFT JOIN retur_obat_ranap_baris b ON b.retur_id = NEW.id AND b.kfa_kode = t.kfa_kode
             WHERE b.kfa_kode IS NULL OR t.jml > b.jumlah) THEN
            RAISE EXCEPTION 'penerimaan retur obat % melebihi yang diajukan', NEW.id
                USING ERRCODE = 'check_violation', CONSTRAINT = 'retur_obat_ranap_terima_melebihi_ajuan';
        END IF;
    ELSIF EXISTS (SELECT 1 FROM retur_obat_ranap_terima t WHERE t.retur_id = NEW.id) THEN
        RAISE EXCEPTION 'retur obat % berstatus % tidak boleh memiliki baris penerimaan', NEW.id, NEW.status USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER retur_obat_ranap_jaga_ubah BEFORE INSERT OR UPDATE ON retur_obat_ranap FOR EACH ROW EXECUTE FUNCTION retur_obat_ranap_jaga();
CREATE TRIGGER retur_obat_ranap_tanpa_hapus BEFORE DELETE ON retur_obat_ranap FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER retur_obat_ranap_tanpa_truncate BEFORE TRUNCATE ON retur_obat_ranap FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Baris pengajuan hanya dapat ditambah selama kepala masih DIAJUKAN.
-- +goose StatementBegin
CREATE FUNCTION retur_obat_ranap_baris_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM retur_obat_ranap h WHERE h.id = NEW.retur_id AND h.status = 'DIAJUKAN') THEN
        RAISE EXCEPTION 'baris retur obat hanya dapat ditambah pada pengajuan berstatus DIAJUKAN' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER retur_obat_ranap_baris_jaga_tambah BEFORE INSERT ON retur_obat_ranap_baris FOR EACH ROW EXECUTE FUNCTION retur_obat_ranap_baris_jaga();
CREATE TRIGGER retur_obat_ranap_baris_tetap BEFORE UPDATE OR DELETE ON retur_obat_ranap_baris FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER retur_obat_ranap_baris_tanpa_truncate BEFORE TRUNCATE ON retur_obat_ranap_baris FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Baris penerimaan: hanya selama kepala DIAJUKAN (kepala lalu dipindah ke DITERIMA di transaksi yang sama). Batch harus
-- stok Apotek (lokasi kosong) Puskesmas yang sama dan obatnya harus ada di pengajuan. Data batch diambil dari stok_obat, dan
-- LAYAK menjadi KEDALUWARSA bila batch sudah lewat ED menurut tanggal WIB database.
-- +goose StatementBegin
CREATE FUNCTION retur_obat_ranap_terima_jaga() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    h retur_obat_ranap%ROWTYPE;
    s stok_obat%ROWTYPE;
BEGIN
    SELECT * INTO h FROM retur_obat_ranap WHERE id = NEW.retur_id;
    IF NOT FOUND OR h.status <> 'DIAJUKAN' THEN
        RAISE EXCEPTION 'penerimaan retur obat hanya dapat dicatat pada pengajuan berstatus DIAJUKAN' USING ERRCODE = 'insufficient_privilege';
    END IF;
    SELECT * INTO s FROM stok_obat WHERE id = NEW.stok_id;
    IF NOT FOUND OR s.facility_id <> h.facility_id OR s.lokasi <> '' THEN
        RAISE EXCEPTION 'batch % bukan stok Apotek Puskesmas retur %', NEW.stok_id, NEW.retur_id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'retur_obat_ranap_batch_bukan_apotek';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM retur_obat_ranap_baris b WHERE b.retur_id = NEW.retur_id AND b.kfa_kode = s.kfa_kode) THEN
        RAISE EXCEPTION 'obat % tidak ada pada pengajuan retur %', s.kfa_kode, NEW.retur_id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'retur_obat_ranap_obat_tak_diajukan';
    END IF;
    NEW.kfa_kode := s.kfa_kode;
    NEW.batch := s.batch;
    NEW.ed := s.ed;
    NEW.dicatat_at := now();
    NEW.kondisi := CASE WHEN NEW.kondisi_input = 'LAYAK' AND retur_obat_ranap_kedaluwarsa(s.ed) THEN 'KEDALUWARSA' ELSE NEW.kondisi_input END;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER retur_obat_ranap_terima_jaga_tambah BEFORE INSERT ON retur_obat_ranap_terima FOR EACH ROW EXECUTE FUNCTION retur_obat_ranap_terima_jaga();
CREATE TRIGGER retur_obat_ranap_terima_tetap BEFORE UPDATE OR DELETE ON retur_obat_ranap_terima FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER retur_obat_ranap_terima_tanpa_truncate BEFORE TRUNCATE ON retur_obat_ranap_terima FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Penjaga saat COMMIT (constraint trigger deferred): mengambil kunci penyerahan lalu memeriksa batas jumlah dengan data yang
-- sudah dikomit transaksi lain. Baris penerimaan hanya sah bila kepalanya DITERIMA.
-- +goose StatementBegin
CREATE FUNCTION retur_obat_ranap_cek_komit() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    h retur_obat_ranap%ROWTYPE;
BEGIN
    SELECT * INTO h FROM retur_obat_ranap WHERE id = NEW.retur_id;
    IF TG_TABLE_NAME = 'retur_obat_ranap_terima' AND h.status IS DISTINCT FROM 'DITERIMA' THEN
        RAISE EXCEPTION 'baris penerimaan pada retur obat % yang tidak berstatus DITERIMA', NEW.retur_id USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    PERFORM retur_obat_ranap_kunci_ambil(h.facility_id, h.kunci_serah);
    PERFORM retur_obat_ranap_cek(h.facility_id, h.kunci_serah);
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER retur_obat_ranap_baris_cek AFTER INSERT ON retur_obat_ranap_baris
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION retur_obat_ranap_cek_komit();
CREATE CONSTRAINT TRIGGER retur_obat_ranap_terima_cek AFTER INSERT ON retur_obat_ranap_terima
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION retur_obat_ranap_cek_komit();

-- Penghitung kunci tanpa DELETE.
CREATE TRIGGER retur_obat_ranap_kunci_tanpa_hapus BEFORE DELETE ON retur_obat_ranap_kunci FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER retur_obat_ranap_kunci_tanpa_truncate BEFORE TRUNCATE ON retur_obat_ranap_kunci FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- Mutasi stok: jenis baru MASUK_RETUR (obat layak kembali ke batch asal). Selalu positif dan selalu menunjuk penyerahan asal.
ALTER TABLE mutasi_stok DROP CONSTRAINT mutasi_stok_jenis_check;
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_jenis_check
    CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI', 'KELUAR_ED', 'PINDAH', 'KELUAR_SBBK', 'MASUK_RETUR'));
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_retur_sah
    CHECK (jenis <> 'MASUK_RETUR' OR (jumlah > 0 AND encounter_id IS NOT NULL AND encounter_id <> ''));

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
        GRANT SELECT, INSERT, UPDATE ON retur_obat_ranap TO rme_app;
        GRANT SELECT, INSERT, UPDATE ON retur_obat_ranap_kunci TO rme_app;
        GRANT SELECT, INSERT ON retur_obat_ranap_baris TO rme_app;
        GRANT SELECT, INSERT ON retur_obat_ranap_terima TO rme_app;
        REVOKE UPDATE ON retur_obat_ranap_baris FROM rme_app;
        REVOKE UPDATE ON retur_obat_ranap_terima FROM rme_app;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS retur_obat_ranap_terima;
DROP TABLE IF EXISTS retur_obat_ranap_baris;
DROP TABLE IF EXISTS retur_obat_ranap_kunci;
DROP TABLE IF EXISTS retur_obat_ranap;
DROP FUNCTION IF EXISTS retur_obat_ranap_cek_komit();
DROP FUNCTION IF EXISTS retur_obat_ranap_terima_jaga();
DROP FUNCTION IF EXISTS retur_obat_ranap_baris_jaga();
DROP FUNCTION IF EXISTS retur_obat_ranap_jaga();
DROP FUNCTION IF EXISTS retur_obat_ranap_cek(text, text);
DROP FUNCTION IF EXISTS retur_obat_ranap_serah(text, text);
DROP FUNCTION IF EXISTS retur_obat_ranap_kedaluwarsa(date, timestamptz);
DROP FUNCTION IF EXISTS retur_obat_ranap_kunci_ambil(text, text);
-- NOT VALID: mutasi_stok tanpa DELETE, jadi baris MASUK_RETUR yang sudah tercatat tidak boleh membuat rollback skema gagal.
ALTER TABLE mutasi_stok DROP CONSTRAINT IF EXISTS mutasi_stok_retur_sah;
ALTER TABLE mutasi_stok DROP CONSTRAINT mutasi_stok_jenis_check;
ALTER TABLE mutasi_stok ADD CONSTRAINT mutasi_stok_jenis_check
    CHECK (jenis IN ('KELUAR_RESEP', 'MASUK', 'KOREKSI', 'KELUAR_ED', 'PINDAH', 'KELUAR_SBBK')) NOT VALID;
