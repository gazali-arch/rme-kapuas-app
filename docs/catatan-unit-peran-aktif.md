# Catatan: pilihan Puskesmas mengikuti peran aktif

## Masalah
`Session.BolehUnit` meloloskan cookie `rme-unit` bila salah satu penugasan akun cocok. Akun dokter@A + kapus@B yang
aktif sebagai dokter dapat memilih unit B dan memakai izin klinis di sana. Ini melanggar AGENTS 3.6 (izin dari
`active_role` saja) dan 3.2.

## Aturan sekarang (`internal/platform/auth/unit.go`)
Hanya penugasan aktif (`Session.Aktif`) yang dihitung.

| Penugasan aktif | Unit yang boleh |
|---|---|
| `FacilityID` terisi | hanya unit itu |
| `FacilityID` kosong, peran tanpa `IzinPeriksa` (mis. `dinkes_bidang`, `gfk`) | semua (perilaku lama) |
| `FacilityID` kosong, peran ber-`IzinPeriksa` | ditolak, kecuali akun contoh staging |

`unitUtama()` (dipakai `UnitID` dan login) kini juga memakai penugasan aktif. Cookie unit yang tidak lagi sah
setelah ganti peran diabaikan, dan `UnitID` jatuh ke Puskesmas peran aktif.

## Pilihan untuk peran klinis tanpa Puskesmas
Penugasan klinis tanpa `FacilityID` di produksi adalah data salah (akan lolos ke semua Puskesmas), jadi ditolak.
Akun contoh `DemoUsers` memang dibuat tanpa Puskesmas dan banyak tes memakai `/rme/unit?u=pkm-mantangai`, jadi
dibiarkan hanya di staging: server memanggil `auth.IzinkanKlinisTanpaUnit(cfg.Staging())` saat mulai. Penanda awal
berupa awalan ID `demo-` dibatalkan karena akun contoh yang disalin ke PostgreSQL memakai ID baru (uji `migrasi`
gagal di CI).

## Batas yang diketahui
- `Sessions.SetPeran` memilih penugasan pertama dengan kode peran yang sama. Bila satu akun punya peran yang sama di
  dua Puskesmas, penugasan kedua tidak dapat diaktifkan. Di luar cakupan perubahan ini.
- Unit pada profil publik (`publicportal`) dan login memakai `BolehUnit` yang sama, jadi preferensi `?unit=`
  saat masuk hanya diterima bila cocok dengan peran aktif awal (penugasan pertama).

## Uji manual (pemilik)
1. Buat akun dengan dokter@Puskesmas A dan kapus@Puskesmas B. Masuk (aktif dokter@A).
2. Buka `/rme/unit?u=<B>`: harus 403. Ubah cookie `rme-unit` ke B lalu buka `/rme/loket`: tetap data A.
3. Ganti peran ke kapus. Buka `/rme/unit?u=<B>`: berhasil, dasbor B tampil. `/rme/unit?u=<A>` harus 403.
4. Ganti kembali ke dokter dengan cookie masih B: layar kembali ke A.
5. Staging: masuk `dokter1`, buka `/rme/unit?u=pkm-mantangai`, harus berhasil. Masuk `dinkes1`: tetap bisa.
6. Produksi: akun klinis tanpa Puskesmas tidak bisa memilih unit apa pun.

## Revisi (uji migrasi CI)
Di PostgreSQL, akun contoh ditugaskan di semua Puskesmas dengan peran yang sama (satu baris `user_roles` per
Puskesmas). Aturan akhir: unit boleh dipilih bila ada penugasan dengan **kode peran yang sama dengan peran aktif** di
unit itu. Penugasan peran lain tidak dihitung, jadi dokter@A + kapus@B tetap tidak bisa memakai B sebagai dokter.
