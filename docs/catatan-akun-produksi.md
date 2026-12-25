# Catatan akun di produksi

Menutup dua temuan audit keamanan sebelum uji coba dengan data nyata.

## Akun contoh tidak boleh ada di produksi
- Di luar `APP_ENV=staging`, server **menolak start** bila `APP_DEMO_PASSWORD` terisi (`config.Validasi`). Variabel itu membuat akun contoh (dokter1, admindinkes1, dan lain-lain) dengan PIN tanda tangan yang tertulis di repositori.
- Saat start produksi dengan `DATABASE_URL`, server memeriksa database. Bila masih ada akun contoh **aktif** dengan kredensial bawaan (kata sandi `demo` atau PIN contoh), server menolak start dan menampilkan perintah untuk menonaktifkannya. Ini menutup kasus database bekas staging yang dipakai ulang.
- Akun bernama sama yang dibuat Tim IT dengan kata sandi dan PIN sendiri tidak dianggap akun contoh.
- Daftar nama akun contoh diambil dari satu sumber (`auth.DemoUsers`), tidak ditulis ulang.
- Staging tidak berubah.

Langkah operator bila server menolak start karena akun contoh:

```
akun nonaktif -u dokter1
akun nonaktif -u admindinkes1
(ulangi untuk setiap nama yang disebut pesan galat, butuh DATABASE_URL)
```

Akun dinonaktifkan, tidak dihapus (rekam jejak tetap utuh). Pemeriksaan memverifikasi kata sandi `demo` dengan Argon2 untuk tiap nama akun contoh, jadi start produksi bertambah beberapa detik.

## Peran Puskesmas wajib disertai Puskesmas
- Penugasan peran tanpa Puskesmas dibaca sebagai lingkup kabupaten dan dapat membuka semua Puskesmas. Kini penugasan peran tingkat Puskesmas tanpa Puskesmas **ditolak** (`auth.ErrPuskesmasWajib`) di `cmd/akun` (`tambah`, `peran`), di layar pengelolaan akun, dan di fungsi penyimpan (`BuatAkun`, `TambahPeran`, `tambahPeran`).
- Peran yang boleh tanpa Puskesmas: `gfk`, `dinkes_bidang`, `superadmin_it`.
- Penugasan lama yang sudah tersimpan tanpa Puskesmas tidak diubah. Tidak ada CHECK di database, supaya migrasi tidak gagal pada data lama. Operator sebaiknya memeriksa:

```sql
SELECT u.username, r.role_kode FROM user_roles r JOIN users u ON u.id = r.user_id
WHERE r.revoked_at IS NULL AND r.facility_id IS NULL AND r.role_kode NOT IN ('gfk','dinkes_bidang','superadmin_it');
```

Tes: `internal/config/config_demo_produksi_test.go`, `internal/platform/auth/akun_contoh_test.go`, `cmd/akun/main_test.go`.

## Catatan operator
- Semua nama akun contoh diperiksa, termasuk `nonaktif1` (bisa saja diaktifkan kembali di database). Urutan nama di pesan galat stabil (abjad).
- Bila salah satu akun bernama akun contoh punya `password_hash` yang tidak berformat Argon2id (mis. sisa impor), pemeriksaan gagal dan server tidak start dengan pesan "periksa sandi <nama>". Perbaiki dengan `akun sandi -u <nama>` (atur ulang sandi) atau `akun nonaktif -u <nama>`.
- Jalur start produksi di `cmd/server/main.go` belum punya tes otomatis dengan PostgreSQL; logika pemeriksaannya diuji di `internal/platform/auth/akun_contoh_test.go`.
