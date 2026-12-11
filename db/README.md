# Basis data

- `migrations/`: migrasi format goose (`-- +goose Up` dan `Down`). Pelaksana goose menyusul setelah `go.mod` memuat modulnya.
- `tests/`: skrip uji perilaku SQL. CI menjalankan migrasi naik, uji, turun, lalu naik lagi pada PostgreSQL 16 (job `migrasi`).
- `jalankan-migrasi.sh`: menjalankan bagian Up atau Down dengan `psql`. Dipakai CI; untuk lokal atur `PGHOST`, `PGUSER`, `PGPASSWORD`, `PGDATABASE`.

Aturan: data pasien tidak boleh dimuat ke basis data pengembangan atau CI. `audit_logs` tidak dapat diubah, dihapus, atau dikosongkan.
