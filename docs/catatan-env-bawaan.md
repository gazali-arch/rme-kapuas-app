# Catatan: APP_ENV bawaan kini production

## Yang berubah
- `APP_ENV` yang tidak diisi sekarang berarti `production` (sebelumnya `staging`). Staging harus dinyatakan eksplisit: `APP_ENV=staging`.
- Di luar staging, server menolak start (`run()` mengembalikan error, proses keluar dengan kode non-nol) bila:
  - `APP_TOTP_KEY` kosong, atau
  - `DATABASE_URL` kosong (data klinis hilang saat server mulai ulang), atau
  - `APP_TOTP` bukan persis `wajib` (lihat `docs/catatan-totp-produksi.md`).
  Pesan error menyebut variabel yang harus diisi dan tidak mencetak nilai rahasia. Logika ada di `Config.Validasi()` (`internal/config/config.go`), dipanggil di awal `run()` pada `cmd/server/main.go`.
- Kunci uji tetap (`kunciUji` di paket `dokumen` dan `kredensial`), akun contoh berkata sandi bawaan, dan kata sandi/PIN demo di halaman masuk hanya tampil saat `APP_ENV=staging` DAN `APP_TAMPIL_SANDI_DEMO=ya` (bawaan mati; lihat `docs/catatan-login-sandi-demo.md`).

## Menjalankan lokal
- `.\jalankan.ps1` sudah mengisi `$env:APP_ENV = "staging"`; tidak ada yang perlu diubah.
- Manual: `APP_ENV=staging go run ./cmd/server` (PowerShell: `$env:APP_ENV = "staging"; go run ./cmd/server`).

## Variabel wajib produksi
- `APP_TOTP_KEY`: 32 byte base64 (`openssl rand -base64 32`). Simpan salinannya.
- `DATABASE_URL`: alamat PostgreSQL 16+.
- `APP_TOTP`: `wajib` (bawaan; boleh dikosongkan). Jangan diisi `mati` di produksi.
- Dianjurkan: `APP_DOKUMEN_KEY`, `APP_BRIDGING_KEY` (bila kosong diturunkan dari `APP_TOTP_KEY`), `APP_BRANKAS_DIR`.
- `deploy/compose.yml` sudah mengisi semuanya (`APP_ENV` bawaan `production`).
