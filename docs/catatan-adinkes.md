# Catatan A-Dinkes (tahap 1 dan 2)

Ruang kerja A-Dinkes di `/dinkes` (PRD Workspace 6). Hanya peran `dinkes_bidang` (wajib TOTP). `superadmin_it` belum diberi
izin (AGENTS 3.2). Daftar IP kantor/VPN belum ada; pengamanan sementara hanya TOTP.

## Yang ada

- **Tutup Buku 26 Puskesmas** dan **Sync Monitoring** (hanya baca; tahap 1).
- **Kesehatan Sistem** (`/dinkes/sistem`): antrean gagal (DLQ), pekerja housekeeping dan partisi bulan depan, kapasitas disk
  (hanya server Linux), query lambat (`pg_stat_statements`, opsional), dan catatan uji restore backup bulanan (append-only).
  Ambang bawaan di `internal/modules/dinkes/sistem.go`: disk bebas <=15% perhatian dan <=5% kritis, uji restore maksimal 35 hari,
  query lambat rata-rata >=500 ms. **Perlu konfirmasi** Tim IT Dinkes.
- **Konfigurasi Berversi** (`/dinkes/konfigurasi`): rasio sasaran dan CBR, indikator dan target PWS, bank pertanyaan SMD,
  jadwal siklus P1, dan versi terminologi. Setiap perubahan adalah versi baru dengan tanggal berlaku, alasan wajib, dan
  pratinjau sebelum simpan. Versi lama tidak dapat diubah atau dihapus (trigger). Paket `internal/platform/konfigurasi`
  menyediakan `Aktif(jenis, kunci, tanggal)` untuk modul lain. Nilai angka berupa teks desimal (tanpa float).

## Perlu konfirmasi (Konfigurasi Berversi)

- **Nilai awal.** Hanya dua nilai yang tertulis eksplisit di PRD/AGENTS yang di-seed: persen Bumil Risti 20% dan jadwal
  P1 Juli sampai Agustus. CBR dan pengali sasaran (1,1 dan 1,05 pada AGENTS 8.2) belum dipetakan ke kalkulator sasaran; mohon
  diisi Dinkes lewat layar ini bersama SK penetapannya.
- **Bank pertanyaan SMD** dan **daftar indikator PWS** belum ada isinya (juknis tidak memuat daftar baku, `docs/catatan-p1-perencanaan.md`).
- **Pemakai nilai.** Modul laporan sasaran (`data/wilayah/sasaran-desa.csv`, parameter LPLPO berversi) dan manajemen P1 masih membaca
  data berkas mereka. Peralihan ke `konfigurasi.Aktif` dilakukan bertahap per modul agar angka laporan yang sudah ditutup tidak berubah.

## Belum dibuat

- Konfigurasi bridging dan API (BPJS, SATUSEHAT, Dukcapil), tombol Kirim Ulang, dan sinkronisasi eksternal: ditunda atas keputusan Zali.