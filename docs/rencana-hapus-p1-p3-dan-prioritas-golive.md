# Rencana Eksekusi: Hapus Bersih P1–P3 & 6 Prioritas Kritis Go-Live

Dokumen ini disusun langsung dari hasil audit codebase aktual `rme-kapuas-app` (`3a46fe5` / `main` `a53e2cd`, 26 Desember 2026) agar Anda memiliki langkah eksekusi yang aman dan presisi.

---

## Bagian 1 — Temuan Arsitektur Paling Kritis dari Audit Codebase

Sebelum mengerjakan fitur baru apa pun, ada **1 temuan arsitektur yang wajib segera ditangani**:

> **Risiko *Out-Of-Memory (OOM)* & Hilangnya State pada Model Memori Write-Through:**  
> Saat ini penyimpanan utama aplikasi memakai **penyimpan di memori dengan *write-through* ke PostgreSQL** (`PakaiPenyimpan(...)`), hitungan gagal login/TOTP masih di memori, dan registri QR dokumen belum tersimpan permanen di PostgreSQL.

**Mengapa ini kritis untuk produksi 26 Puskesmas (retensi 25 tahun)?**
1. Menyimpan seluruh data pasien, kunjungan, resep, dan audit log 26 Puskesmas di RAM Go akan menyebabkan **server Linux kehabisan RAM (OOM Killer)** dalam jangka menengah.
2. Restart server atau deploy ulang akan menghapus hitungan *rate-limit*/gagal TOTP dan berpotensi memutus verifikasi QR dokumen lama.
3. Jalur PostgreSQL belum pernah diuji beban (*load test*) secara langsung di luar CI.

**Solusi Rekomendasi:**
- Pertahankan *in-memory store* **hanya untuk unit test / mode dev lokal tanpa `DATABASE_URL`**.
- Untuk jalur produksi (ketika `DATABASE_URL` terisi), jadikan **PostgreSQL (`pgx/v5` + `sqlc`) sebagai penyimpan langsung (*PostgreSQL-first*)**—terutama untuk tabel pertumbuhan besar (`patients`, `encounters`, `audit_logs`, `resep`, `lab`), registri QR verifikasi, sesi, dan hitungan gagal login/TOTP.

---

## Bagian 2 — Rencana Aman Menghapus Modul P1–P2–P3 (Pindah ke `e-PKP`)

Berdasarkan hasil audit kode, modul P1–P3 sangat terisolasi dan aman dihapus dalam **1 PR terfokus**.

### Langkah 1: Arsipkan Sebelum Hapus
Buat tag Git sebelum menyentuh kode agar cetak biru P1–P3 tetap bisa diambil tim `e-PKP` kapan saja:
```bash
git checkout main && git pull
git tag archive-p123-prototype
git push origin archive-p123-prototype
```

### Langkah 2: Daftar Berkas yang Dihapus
- Folder Go: `internal/modules/manajemen/` (seluruh file dan 3 file tesnya)
- Templat HTML: `manajemen_p1.html`, `manajemen_p2.html`, `manajemen_lokmin.html`, `manajemen_notulen.html`, `manajemen_ruk.html`
- Query SQL & hasil `sqlc`: `db/queries/rencana.sql` (lalu jalankan `sqlc generate`)
- Data CSV: `data/manajemen/` (`prioritas.csv`, `pilihan.csv`, `lokmin.csv`, `README.md`)
- Dokumen lama: `docs/catatan-p1-perencanaan.md` (pindahkan salinannya ke repo `e-PKP` bila diperlukan)

### Langkah 3: Buat Migrasi Baru `goose` (JANGAN Hapus Migrasi 00022 & 00024!)
Buat file migrasi baru **`db/migrations/00064_hapus_p1_p3.sql`**:
- Hanya `DROP TABLE IF EXISTS lokmin_revisi;` dan `DROP TABLE IF EXISTS rencana_puskesmas_revisi;` (beserta trigger/fungsi penjaga ubahnya).
- **DILARANG MENYENTUH tabel bersama:** `konfigurasi_berversi`, `brankas_dokumen`, `tutup_buku`, `pembukaan_tutup_buku`, `isian_laporan`, `audit_logs`, `facilities`, `outbox_jobs`, dan paket `platform/konfigurasi`.

### Langkah 4: Bersihkan Referensi di Berkas Lain
- `cmd/server/main.go`: hapus registrasi paket `manajemen`, rute `/rme/manajemen`, dan penyuntikan `manajemen.Funcs()`.
- **11 berkas tes paket lain** (`dinkes`, `gfk`, `labkesda`, `rajal`, `ranap`, `apotek`, `pengaturan`, `publicportal`): hapus panggilan `manajemen.Funcs`.
- `workspace/catalog.go` & `templates/pages/drawer.html`: ganti menu P1–P3 menjadi 1 tautan eksternal opsional menuju `e-PKP` (atau hapus bila tautan sudah ada di header/portal).
- `auth/izin.go`: hapus `IzinManajemen` bila tidak dipakai fitur lain.
- Cek dengan `grep -rn "manajemen\|IzinManajemen\|/rme/manajemen" .` agar nol referensi tertinggal.

### Langkah 5: Verifikasi Penuh
Jalankan `sqlc generate`, `gofmt -l .`, `golangci-lint run`, `go vet ./...`, dan `go test -race ./...`.

---

## Bagian 3 — Prompt Siap Pakai untuk Agen AI Anda (Eksekusi Hapus P1–P3 + Pasang v4.0)

Salin prompt ini ke sesi AI baru di repo `rme-kapuas-app` setelah Anda meletakkan `PRD.md` v4.0 dan `AGENTS.md` v4.0 di root repo:

```markdown
Repositori telah dikonsolidasi ke PRD.md dan AGENTS.md v4.0 (jadikan keduanya satu-satunya acuan aktif).

Tugas (buat dalam 1 branch/PR khusus, misalnya `refactor/hapus-p1-p3`):
1. Hapus modul P1–P3 (`internal/modules/manajemen/`, 5 templat `manajemen_*.html`, `db/queries/rencana.sql`, `data/manajemen/`, dan `docs/catatan-p1-perencanaan.md`).
2. JANGAN menghapus file migrasi lama `00022` dan `00024`. Sebagai gantinya, buat migrasi baru `db/migrations/00064_hapus_p1_p3.sql` untuk `DROP TABLE IF EXISTS` hanya pada `lokmin_revisi` dan `rencana_puskesmas_revisi` beserta trigger terkait.
3. JANGAN menyentuh tabel/paket bersama: `konfigurasi_berversi`, `brankas_dokumen`, `tutup_buku`, `pembukaan_tutup_buku`, `isian_laporan`, `audit_logs`, `facilities`, `outbox_jobs`, dan `platform/konfigurasi`.
4. Bersihkan seluruh referensi `manajemen`, `manajemen.Funcs()`, rute `/rme/manajemen`, `IzinManajemen` (cek apakah masih dipakai tempat lain), menu di `workspace/catalog.go` & `templates/pages/drawer.html`, serta 11 berkas tes di paket lain yang menyuntikkan `manajemen.Funcs`.
5. Jalankan `sqlc generate`, `gofmt -l .`, `go vet ./...`, `golangci-lint run`, dan `go test -race ./...` hingga semua lulus tanpa error.
```

---

## Bagian 4 — Urutan 6 Prioritas Kritis Menuju Go-Live (Setelah P1–P3 Bersih)

Berdasarkan celah terbesar dari audit codebase (`a53e2cd`), berikut urutan kerja paling berdampak agar target 12 bulan penggantian vendor tercapai:

| Urutan | Pekerjaan Kritis | Mengapa Harus Didahulukan |
|---:|---|---|
| **1** | **Pengerasan Produksi PostgreSQL + Keamanan Auth** | Hilangkan risiko OOM memori write-through untuk data klinis, pindahkan hitungan gagal login/TOTP & registri QR permanen ke PostgreSQL, verifikasi TOTP fail-closed, Cookie `Secure`, HSTS, dan konsolidasi 1 fungsi `aman()` di `internal/platform`. |
| **2** | **Klien Nyata BPJS PCare & Antrol FKTP** | Syarat mutlak operasional 26 Puskesmas harian (saat ini baru ada penyimpanan kredensial; belum ada klien HTTP PCare/Antrol). |
| **3** | **SATUSEHAT Rawat Jalan (dari Sandbox -> Staging)** | Saat ini baru Ranap Pulang yang terkirim; padahal 80%+ transaksi Puskesmas adalah Rawat Jalan (Encounter, Condition, Observation, Medication, Immunization). |
| **4** | **Migrasi Data Vendor Lama + *Read-Only Legacy Viewer*** | Masih 0%; padahal merupakan syarat hukum mutlak retensi 25 tahun (PMK 24/2022) sebelum kontrak vendor lama boleh diputus. |
| **5** | **Internal API `e-PKP` & `e-BLUD` + Mode Jaga Malam + Lengkapi 20 Form SIP** | Menggantikan kerja ganda P1–P3 ke `e-PKP`, menyuplai uang masuk ke `e-BLUD`, dan menutup celah operasional shift malam di 14 Puskesmas Rawat Inap. |
| **6** | **Tutup Lubang Unit Test & Uji Beban PostgreSQL** | Tambah tes untuk `pustu` (0 tes!), `posyandu` (baru 2 file), `klaimjkn`, `typst`, `sinkron`; lalu jalankan *Load Test* 26 Puskesmas (< 300 ms) di PostgreSQL + *Shadow Run* 2 minggu + VA/Pentest. |
