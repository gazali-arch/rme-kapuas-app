# Rencana pondasi (Fase 0) sebelum melanjutkan fitur

PRD Bagian 7 menempatkan repo, CI, database berpartisi, master data, portal publik, dan satu alur lengkap di Fase 0. Prototipe layar (Loket, Rawat Jalan) sudah dikerjakan lebih dulu. Layar itu **tidak dibuang**; urutan berikutnya kembali ke pondasi.

| Urut | Pekerjaan | Keadaan |
|---|---|---|
| 1 | CI: gofmt, vet, golangci-lint, build | Ada |
| 2 | Tes otomatis dan `go test -race` di CI (AGENTS Bagian 6) | Belum |
| 3 | Dependensi: pgx, goose, sqlc, argon2 (butuh internet; dibuat lewat CI lalu go.mod/go.sum dikomit) | Belum |
| 4 | Skema awal (goose): fasilitas, pengguna, peran, penugasan peran, `audit_logs` berpartisi | Belum |
| 5 | Login petugas: Argon2id, sesi server, batas percobaan, peran aktif, `RequireWorkspaceScope` | Prototipe saja (akun demo) |
| 6 | Audit log yang tidak bisa diubah, mencatat peran aktif | Prototipe saja (cuplikan di memori) |
| 7 | Master data wilayah dan Puskesmas masuk database (seed migration) | CSV/GeoJSON tertanam |
| 8 | Pasien, kunjungan, pemeriksaan, tarif dipindah dari memori ke database | Belum |
| 9 | Alur lengkap 1 Puskesmas percontohan | Belum |

Aturan kerja: tiap langkah satu PR kecil, lulus CI, dan tidak memakai data pasien nyata.
