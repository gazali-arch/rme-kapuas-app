# Catatan: umur absolut sesi dan pencabutan sesi saat penugasan berubah

Keputusan Zali (butir 28, audit F-11). Kode: `internal/platform/auth/session.go`, `kelola.go`.

## 1. Umur absolut sesi

- Batas: `UmurMaksimumSesi = 12 * time.Hour`, dihitung sejak sesi dibuat (`Session.Dibuat`).
- Batas diam 30 menit (AGENTS 3.7) tetap berlaku. Sesi berakhir bila salah satu batas terlewati.
- Aturan: umur **>= 12 jam kedaluwarsa**. Pada 11 jam 59 menit 59 detik masih valid; tepat 12 jam sudah tidak.
- Aktivitas tidak memperpanjang umur absolut (hanya `Terakhir` yang diperbarui).
- Diperiksa saat sesi dimuat (`Sessions.get`) dan saat penyapuan memori (`sapu`). Sesi dari database ikut
  diperiksa, dan barisnya dihapus. Sesi lewat batas diperlakukan seperti idle timeout: request berikutnya dialihkan
  (303) ke halaman masuk, atau 401 untuk autosave/fragmen.
- Tanpa migrasi: `Dibuat` sudah ada di struct sesi dan ikut tersimpan dalam kolom JSON `data` tabel `sesi`.
  Jam dapat disuntik lewat `Sessions.now` (dipakai tes).

## 2. Pencabutan sesi saat penugasan berubah

- `TetapkanBidang` (ubah atau cabut bidang) dan `TambahPeran` (peran bertambah) kini memanggil
  `akhiriSesiPenugasan`, yang memakai `hapusSesiNama` (menghapus semua baris `sesi` akun itu) lalu mencatat audit
  `REVOKE sesi akun (bidang berubah | peran bertambah)`, pelaku `superadmin_it`, target nama pengguna.
- Perintah `akun` berjalan sebagai proses terpisah dari server, sehingga yang dihapus adalah baris di Postgres.
  Server yang berjalan menolak sesi itu paling lama `SelaSentuh` (1 menit) kemudian, saat memeriksa ulang ke
  database (`SentuhSesi` mengembalikan false). Penyimpan memori murni tidak punya jalur ini karena memang hanya
  ada di dalam proses server; pemanggil di dalam server memakai `Sessions.HapusAkun` (sudah ada, dipakai pengelola).
- Nonaktifkan, GantiSandi, dan ResetTOTP sudah mengakhiri sesi sebelumnya; tidak diubah.
- Gagal mencatat audit hanya dilog; pencabutan sesi tetap berlaku.

## 3. Dampak

- Semua pengguna harus masuk ulang paling lama tiap 12 jam, walau terus aktif.
- Pengubahan bidang/peran oleh Tim IT memaksa akun itu masuk ulang (paling lama 1 menit setelah perintah).
- Isian yang belum tersimpan: autosave menerima 401 dengan pesan sesi berakhir (perilaku idle timeout yang sama).

## 4. Pertanyaan untuk Zali

Petugas shift 24 jam (IGD, Ranap) akan terputus di tengah shift setiap 12 jam. Apakah peran IGD/Ranap perlu
pengecualian (umur lebih panjang atau perpanjangan lewat verifikasi ulang kata sandi)? Belum ada pengecualian
yang dibuat; semua peran memakai 12 jam sampai ada keputusan.
