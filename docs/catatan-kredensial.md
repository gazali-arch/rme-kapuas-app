# Catatan Akun Bridging Puskesmas (tahap 1)

Dasar: keputusan Zali (Desember 2026) dan AGENTS Bagian 14. Akun PCare, SATUSEHAT, dan SISRUTE adalah milik masing-masing
Puskesmas, sama dengan akun admin Puskesmas di aplikasi tersebut, sehingga diisi **Admin Puskesmas**. Kredensial tingkat
kabupaten (PKS Dukcapil) tetap di A-Dinkes.

## Yang ada

- Halaman **Administrasi Puskesmas → Akun bridging** (`/rme/admin/kredensial`), hanya peran aktif `admin_puskesmas`
  (izin `bridging.kredensial`). Kapus, nakes, dan loket mendapat 403. Puskesmas diambil dari sesi, bukan dari formulir.
- Kolom per jenis (nama mengikuti koleksi Postman di repo referensi):
  - **PCare/Antrean FKTP:** Cons ID, Secret key, User key, Username, Kata sandi, Kode aplikasi (kosong = 095).
  - **SATUSEHAT:** Organization ID, Client ID, Client secret, Lingkungan (Sandbox/Produksi).
  - **SISRUTE:** ID pengguna/Cons ID, Kata sandi.
  - Opsional: tanggal **berlaku sampai**. Status "Segera habis" 30 hari sebelumnya, "Kedaluwarsa" setelahnya.
- **Konfirmasi ulang** sebelum menyimpan: kode TOTP 6 digit (kode yang sudah dipakai ditolak; kode pemulihan tidak
  berlaku). Di lingkungan uji tanpa TOTP (`APP_TOTP=mati`) memakai kata sandi akun. Lima kali salah memblokir 15 menit.
  Setiap gagal tercatat `FAILED_CONFIRM`.
- **Penyimpanan:** seluruh isian satu jenis menjadi satu sandi AES-256-GCM (tabel `kredensial_bridging`, migrasi
  00036) yang terikat ke `facility_id` dan jenis. Isi tidak pernah ditampilkan ulang dan tidak masuk log. Menyimpan
  ulang mengganti isi lama; kolom yang dikosongkan memakai isi lama. Jejak: `UPDATE kredensial_bridging` dengan target
  `<jenis> <facility_id>`.
- **Kunci:** `APP_BRIDGING_KEY` (32 byte base64). Kosong: diturunkan dari `APP_TOTP_KEY` dengan label terpisah. Di
  lingkungan uji tanpa keduanya memakai kunci uji tetap dan halaman menampilkan peringatan "jangan isi akun asli".
  Produksi tanpa kunci: penyimpanan ditolak. Mengganti kunci membuat isi lama tidak terbaca, jadi Admin Puskesmas harus
  mengisi ulang.
- **A-Dinkes → Sync Monitoring** menampilkan tabel status per Puskesmas (Belum diisi, Terisi, Segera habis,
  Kedaluwarsa, tanggal diubah), tanpa isi.

## Belum dibuat

- Pengirim HTTP ke PCare, SATUSEHAT, dan SISRUTE yang membaca kredensial ini (`Store.Baca`), serta tombol **Uji koneksi**.
  Setelah pengirim ada, antrean berstatus "Menunggu konfigurasi" untuk Puskesmas yang belum mengisi tetap menunggu.
- Penonaktifan darurat oleh `superadmin_it` (AGENTS 14 butir 3).

## Perlu konfirmasi

1. Kolom akun SISRUTE (header resmi API SISRUTE tidak ada di repo referensi).
2. Apakah Antrean FKTP (Antrol) memakai akun yang sama dengan PCare atau akun terpisah.
3. Kode aplikasi PCare selain 095 (bila ada).
