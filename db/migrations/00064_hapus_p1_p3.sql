-- +goose Up
-- Siklus Manajemen P1-P2-P3 dipindahkan ke aplikasi e-PKP (PRD v4.0). Hanya dua tabel milik modul itu yang dihapus,
-- bersama trigger dan fungsi penjaga ubahnya. Migrasi 00022 dan 00024 tetap ada sebagai riwayat. Tabel bersama
-- (konfigurasi_berversi, brankas_dokumen, tutup_buku, pembukaan_tutup_buku, isian_laporan, audit_logs, facilities,
-- outbox_jobs) dan fungsi umum tolak_hapus() tidak disentuh. DROP TABLE ikut menghapus trigger pada tabelnya.
-- Revisi perencanaan dan notulen yang sudah tersimpan hilang bersama tabelnya: cadangkan dulu bila diperlukan.
DROP TABLE IF EXISTS lokmin_revisi;
DROP TABLE IF EXISTS rencana_puskesmas_revisi;
DROP FUNCTION IF EXISTS lokmin_revisi_tolak_ubah();
DROP FUNCTION IF EXISTS rencana_revisi_tolak_ubah();

-- +goose Down
-- Mengembalikan struktur tabel kosong seperti migrasi 00022 dan 00024; isi yang dihapus tidak dapat dipulihkan.
CREATE TABLE rencana_puskesmas_revisi (
    facility_id text        NOT NULL REFERENCES facilities (id),
    tahun       integer     NOT NULL CHECK (tahun BETWEEN 2000 AND 2100),
    versi       integer     NOT NULL CHECK (versi >= 1),
    status      text        NOT NULL CHECK (status IN ('DRAF', 'DITETAPKAN')),
    isi         jsonb       NOT NULL,
    oleh        text        NOT NULL,
    dibuat_at   timestamptz NOT NULL,
    PRIMARY KEY (facility_id, tahun, versi)
);

-- +goose StatementBegin
CREATE FUNCTION rencana_revisi_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'revisi perencanaan % % versi % tidak dapat diubah; simpan sebagai revisi baru',
        OLD.facility_id, OLD.tahun, OLD.versi USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER rencana_revisi_kunci BEFORE UPDATE ON rencana_puskesmas_revisi FOR EACH ROW EXECUTE FUNCTION rencana_revisi_tolak_ubah();
CREATE TRIGGER rencana_revisi_tanpa_hapus BEFORE DELETE ON rencana_puskesmas_revisi FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER rencana_revisi_tanpa_truncate BEFORE TRUNCATE ON rencana_puskesmas_revisi FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();

CREATE TABLE lokmin_revisi (
    facility_id text        NOT NULL REFERENCES facilities (id),
    id          text        NOT NULL,
    versi       integer     NOT NULL CHECK (versi >= 1),
    status      text        NOT NULL CHECK (status IN ('DRAF', 'DITETAPKAN')),
    waktu       timestamptz NOT NULL,
    isi         jsonb       NOT NULL,
    oleh        text        NOT NULL,
    dibuat_at   timestamptz NOT NULL,
    PRIMARY KEY (facility_id, id, versi)
);
CREATE INDEX lokmin_revisi_waktu ON lokmin_revisi (facility_id, waktu);

-- +goose StatementBegin
CREATE FUNCTION lokmin_revisi_tolak_ubah() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'revisi notulen % % versi % tidak dapat diubah; simpan sebagai revisi baru',
        OLD.facility_id, OLD.id, OLD.versi USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER lokmin_revisi_kunci BEFORE UPDATE ON lokmin_revisi FOR EACH ROW EXECUTE FUNCTION lokmin_revisi_tolak_ubah();
CREATE TRIGGER lokmin_revisi_tanpa_hapus BEFORE DELETE ON lokmin_revisi FOR EACH ROW EXECUTE FUNCTION tolak_hapus();
CREATE TRIGGER lokmin_revisi_tanpa_truncate BEFORE TRUNCATE ON lokmin_revisi FOR EACH STATEMENT EXECUTE FUNCTION tolak_hapus();
