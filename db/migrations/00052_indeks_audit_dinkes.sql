-- +goose Up
-- Indeks parsial untuk layar jejak A-Dinkes (kueri AuditTerbaruPeran: active_role = 'dinkes_bidang', terbaru dulu).
-- Dibuat pada tabel induk berpartisi audit_logs (PostgreSQL 11+ mendukung, termasuk indeks parsial): setiap partisi yang
-- ada mendapat indeks turunan, dan partisi baru dari ensure_audit_partitions mewarisinya otomatis. Tanpa CONCURRENTLY
-- (tidak didukung pada induk berpartisi, dan goose berjalan dalam transaksi). Hak rme_app pada audit_logs tidak berubah:
-- indeks tidak membawa hak tabel, dan penulisan INSERT tetap lewat jalur yang sama.
CREATE INDEX IF NOT EXISTS audit_logs_dinkes_waktu ON audit_logs (occurred_at DESC, id DESC) WHERE active_role = 'dinkes_bidang';

-- +goose Down
DROP INDEX IF EXISTS audit_logs_dinkes_waktu;
