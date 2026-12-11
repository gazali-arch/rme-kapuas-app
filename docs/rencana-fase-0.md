# Rencana pondasi (Fase 0) sebelum melanjutkan fitur

PRD Bagian 7 menempatkan repo, CI, database berpartisi, master data, portal publik, dan satu alur lengkap di Fase 0. Prototipe layar (Loket, Rawat Jalan) sudah dikerjakan lebih dulu. Layar itu **tidak dibuang**; urutan berikutnya kembali ke pondasi.

| Urut | Pekerjaan | Keadaan |
|---|---|---|
| 1 | CI: gofmt, vet, golangci-lint, build | Ada |
| 2 | Tes otomatis dan `go test -race` di CI (AGENTS Bagian 6) | Belum |
| 3 | Dependensi: pgx, goose, argon2 (butuh internet). `internal/platform/deps/deps.go` sudah menahannya; `go.mod` dan `go.sum` harus dibuat di komputer yang punya internet (lihat bawah). sqlc menyusul | Menunggu `go get` |
| 4 | Skema awal (goose): fasilitas, pengguna, peran, penugasan peran, `audit_logs` berpartisi | Ada di `db/migrations`, diuji CI pada PostgreSQL 16 |
| 5 | Login petugas: Argon2id, sesi server, batas percobaan, peran aktif, `RequireWorkspaceScope` | Prototipe saja (akun demo) |
| 6 | Audit log yang tidak bisa diubah, mencatat peran aktif | Prototipe saja (cuplikan di memori) |
| 7 | Master data wilayah dan Puskesmas masuk database (seed migration) | CSV/GeoJSON tertanam |
| 8 | Pasien, kunjungan, pemeriksaan, tarif dipindah dari memori ke database | Belum |
| 9 | Alur lengkap 1 Puskesmas percontohan | Belum |

Aturan kerja: tiap langkah satu PR kecil, lulus CI, dan tidak memakai data pasien nyata.

## Langkah 3: membuat go.mod dan go.sum (di komputer dengan internet)
Lingkungan pengembangan agen tidak bisa mengunduh modul Go, dan agen tidak bisa mengambil hasil unduhan dari CI. Jalankan di PowerShell pada komputer Tim IT:

```powershell
cd C:\Users\W11\Documents\rme-kapuas-app
git checkout main
git pull
go get github.com/jackc/pgx/v5 github.com/pressly/goose/v3 golang.org/x/crypto
go mod tidy
go build ./...
git checkout -b deps/pgx-goose-argon2
git add go.mod go.sum
git commit -m "Tambah go.mod dan go.sum untuk pgx, goose, argon2"
git push -u origin deps/pgx-goose-argon2
```
Jalankan ini **setelah PR #4 di-merge** (berkas penahan `deps.go` harus sudah ada di `main`, kalau tidak `go mod tidy` membuang modul yang belum dipakai). Lalu buka PR dari cabang itu; CI memeriksa hasilnya.
