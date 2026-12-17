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
  - **SISRUTE:** Kode Faskes (contoh 1060295), Kata sandi dan konfirmasinya. URL API tetap `https://sisrute.kemkes.go.id/api`
    (tampil di layar, bukan isian). Kolom ini sesuai contoh layar yang diberikan Zali (Desember 2026).
  - **SATUSEHAT:** layar menampilkan tautan pendaftaran `https://dfo.kemkes.go.id/` untuk mengambil Client ID dan Client secret.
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

## Pengirim SATUSEHAT (sudah ada, belum diuji dengan server sungguhan)

- `internal/integrations/satusehat/klien.go` memasang diri sebagai `Pengirim` antrean (`antrean.Pengirim`) dan membaca
  kredensial **Puskesmas pemilik pekerjaan** lewat `kredensial.Store.Baca`. Tanpa kredensial lengkap (Organization ID,
  Client ID, Client secret) pekerjaan tetap berstatus "Menunggu konfigurasi", bukan gagal.
- Alur: token OAuth2 `client_credentials` per Puskesmas (disimpan di memori sampai satu menit sebelum kedaluwarsa, diminta
  ulang sekali bila kirim ditolak 401), lalu `POST` Bundle ke URL FHIR dasar. Alamat Sandbox dan Produksi mengikuti templat
  lingkungan Postman (`satusehat/postman/lingkungan`). Penanda `{{Org_id}}` pada payload diganti dengan Organization ID
  Puskesmas saat dikirim.
- Pemetaan hasil: 2xx berhasil. 4xx selain 401, 408, dan 429 menjadi **penolakan data** (`ErrDitolak`; tiga kali berturut-turut
  menjadi DEAD_LETTER dengan diagnostik pertama dari OperationOutcome, dipotong 300 karakter). 401, 408, 429, 5xx, dan galat
  jaringan dicoba lagi dengan jeda yang bertambah.
- **Pengaman**: di lingkungan uji (`APP_ENV=staging`, data contoh) kredensial berlingkungan **Produksi ditolak**; tidak ada
  permintaan keluar. Data contoh tidak boleh masuk SATUSEHAT Produksi.
- Pengaturan: `APP_SATUSEHAT=mati` mematikan pengirim; `APP_SATUSEHAT_AUTH_URL` dan `APP_SATUSEHAT_FHIR_URL` menggantikan
  alamat resmi (server tiruan atau proksi).
- Yang baru dikirim hanya **Encounter rawat inap saat pulang**. Rawat jalan, IGD, farmasi, lab, dan imunisasi belum punya
  penyusun payload, begitu pula pencarian ID IHS pasien dan nakes (payload memakai NIK; peringatan pra-kirim tetap tampil).
- `Klien.UjiKoneksi` (hanya meminta token, tanpa data pasien) sudah ada tetapi belum punya tombol di layar kredensial.

## Belum dibuat

- Pengirim HTTP ke PCare (dan Antrol) dan SISRUTE, serta tombol **Uji koneksi** di layar kredensial.
- Penonaktifan darurat oleh `superadmin_it` (AGENTS 14 butir 3).

## Perlu konfirmasi

1. Kolom akun SISRUTE sudah mengikuti contoh layar (Kode Faskes dan kata sandi); header resmi API SISRUTE tetap tidak ada di repo referensi.
2. Apakah Antrean FKTP (Antrol) memakai akun yang sama dengan PCare atau akun terpisah.
3. Kode aplikasi PCare selain 095 (bila ada).
