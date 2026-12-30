-- +goose Up
-- Registri QR permanen: ringkasan publik dokumen resmi yang QR-nya pernah dicetak (kuitansi, hasil lab, surat sakit,
-- SBBK, dan lain-lain). Kode QR = HMAC(kunci, jenis|nomor), jadi tanpa tabel ini QR hanya bisa dicocokkan dengan
-- dokumen yang masih ada di memori (jendela 90 hari). Isinya hanya yang sudah tampil di halaman verifikasi publik: nama
-- sudah disamarkan, tanpa NIK, tanpa pasien_id, tanpa diagnosis, tanpa isi dokumen, tanpa alasan bebas dari petugas
-- (alasan_status berisi teks baku). Kolom nomor adalah nomor yang tercetak di dokumen; untuk beberapa jenis (hasil lab,
-- surat sehat, rujukan, resume) nomor itu memuat ID kunjungan, yang memang sudah tampil di halaman verifikasi publik.
-- PIN verifikasi tidak disimpan (dihitung ulang dari HMAC). Rincian setelah PIN dibaca dari tabel sumber, bukan dari
-- tabel ini. Tanpa foreign key ke encounters (berpartisi) atau tabel sumber lain. Kode disimpan jadi (bukan dihitung
-- ulang) agar rotasi kunci HMAC (kunci_versi) tidak mematikan QR yang sudah tercetak.
CREATE TABLE dokumen_terbit (
    kode              text        PRIMARY KEY CHECK (length(kode) = 22),
    jenis             text        NOT NULL CHECK (jenis IN ('KWT', 'LAB', 'LKD', 'RMR', 'RJK', 'SKI', 'SBBK', 'SKL', 'SKS')),
    nomor             text        NOT NULL CHECK (nomor <> ''),
    facility_id       text        NOT NULL REFERENCES facilities (id),
    judul             text        NOT NULL,
    faskes            text        NOT NULL,
    terbit_at         timestamptz NOT NULL,
    nama_samar        text        NOT NULL DEFAULT '',
    ditandatangani    boolean     NOT NULL DEFAULT false,
    penandatangan     text        NOT NULL DEFAULT '',
    peran             text        NOT NULL DEFAULT '',
    waktu             timestamptz,
    sidik_sah         boolean     NOT NULL,
    kunci_versi       smallint    NOT NULL DEFAULT 1 CHECK (kunci_versi >= 1),
    status            text        NOT NULL DEFAULT 'SAH' CHECK (status IN ('SAH', 'DIBATALKAN', 'DIGANTI')),
    status_at         timestamptz,
    alasan_status     text        NOT NULL DEFAULT ''
);
-- Bukan UNIQUE: dokumen yang sama boleh punya lebih dari satu kode (rotasi kunci_versi lalu cetak ulang), dan
-- perubahan status berlaku untuk semua kode milik dokumen itu.
CREATE INDEX dokumen_terbit_identitas ON dokumen_terbit (jenis, nomor, facility_id);
CREATE INDEX dokumen_terbit_fasilitas_terbit ON dokumen_terbit (facility_id, terbit_at);

-- Yang boleh berubah: (1) status, dari SAH menjadi DIBATALKAN atau DIGANTI, sekali jalan, bersama status_at dan
-- alasan_status; (2) tanda tangan dilengkapi sekali, dari belum ditandatangani menjadi sudah (dokumen yang dicetak
-- sebelum ditandatangani lalu dicetak ulang setelahnya). Kolom lain tetap seperti saat pertama dicatat.
-- +goose StatementBegin
CREATE FUNCTION dokumen_terbit_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF ROW(OLD.kode, OLD.jenis, OLD.nomor, OLD.facility_id, OLD.judul, OLD.faskes, OLD.terbit_at, OLD.nama_samar, OLD.kunci_versi)
       IS DISTINCT FROM
       ROW(NEW.kode, NEW.jenis, NEW.nomor, NEW.facility_id, NEW.judul, NEW.faskes, NEW.terbit_at, NEW.nama_samar, NEW.kunci_versi) THEN
        RAISE EXCEPTION 'ringkasan dokumen terbit % tidak dapat diubah', OLD.kode
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF (OLD.ditandatangani OR NOT NEW.ditandatangani)
       AND ROW(OLD.ditandatangani, OLD.penandatangan, OLD.peran, OLD.waktu, OLD.sidik_sah)
           IS DISTINCT FROM ROW(NEW.ditandatangani, NEW.penandatangan, NEW.peran, NEW.waktu, NEW.sidik_sah) THEN
        RAISE EXCEPTION 'tanda tangan dokumen terbit % hanya dapat dilengkapi sekali', OLD.kode
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.status = OLD.status THEN
        IF ROW(OLD.status_at, OLD.alasan_status) IS DISTINCT FROM ROW(NEW.status_at, NEW.alasan_status) THEN
            RAISE EXCEPTION 'waktu dan alasan status dokumen terbit % hanya berubah bersama status', OLD.kode
                USING ERRCODE = 'insufficient_privilege';
        END IF;
    ELSIF OLD.status <> 'SAH' THEN
        RAISE EXCEPTION 'status dokumen terbit % sudah % dan tidak dapat diubah lagi', OLD.kode, OLD.status
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER dokumen_terbit_tanpa_ubah BEFORE UPDATE ON dokumen_terbit FOR EACH ROW EXECUTE FUNCTION dokumen_terbit_tolak_ubah();
CREATE TRIGGER dokumen_terbit_tanpa_hapus BEFORE DELETE ON dokumen_terbit FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER dokumen_terbit_tanpa_truncate BEFORE TRUNCATE ON dokumen_terbit FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rme_app') THEN
        GRANT SELECT, INSERT, UPDATE ON dokumen_terbit TO rme_app;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS dokumen_terbit;
DROP FUNCTION IF EXISTS dokumen_terbit_tolak_ubah();
