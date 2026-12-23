# Catatan: Loket lintas Puskesmas (tiket dan detail pasien)

## Temuan
- Penguji (terverifikasi HTTP): `loket1` yang masuk ke Puskesmas Barimba mendapat 200 di `/rme/loket/tiket/V-0005` milik Puskesmas Mantangai (nomor antrean dan poli tampil). Kasir, apotek, dan lab sudah 404 untuk unit lain.
- Audit T4: `GET /rme/loket/pasien/{pid}` dan `/rme/loket/daftar/{pid}` tidak membatasi Puskesmas. `PasienByID` mencari seluruh data dan ID pasien berurutan.

## Perubahan
1. **Tiket dibatasi unit sesi** (`internal/modules/loket/handlers.go`, `tiket`). Memakai `Store.UnitKunjungan(vid) != unit sesi`, pola yang sama dengan `ubahStatus`. Kunjungan unit lain dan kunjungan yang tidak ada dijawab 404 yang sama ("Kunjungan tidak ditemukan pada unit ini."), jadi ID tidak dapat ditebak. Cetak ulang di unit sendiri tetap 200.
2. **Pembukaan detail pasien dicatat bila di luar jangkauan** (`master.go`: `PasienDiLuarJangkauan`, `CatatBukaPasienLuar`). Perilaku pembukaan TIDAK berubah (tetap 200). Pasien dianggap di luar jangkauan bila desanya bukan desa wilayah kerja unit (pencocokan nama desa, sama dengan master pasien) DAN tidak punya kunjungan apa pun ke unit ini. Entri jejak: aksi `VIEW detail pasien luar wilayah`, target hanya ID pasien, tanpa isi.
   - Keterbatasan: `Pasien.Desa` berupa nama, bukan kode desa. Nama desa yang sama di dua Puskesmas dapat menyamarkan pembukaan lintas (tidak dicatat). Pasien tanpa desa (darurat) tanpa kunjungan ke unit ini dicatat.
   - `daftarForm`/`daftarSubmit` tidak diubah dan belum dicatat; pendaftaran sendiri sudah menghasilkan kunjungan beratribusi unit dan jejak CREATE.

## Dampak (perubahan hak akses, berisiko)
- Petugas loket yang mencetak ulang tiket kunjungan unit lain (mis. pasien yang berpindah unit di tengah hari) sekarang mendapat 404. Tiket tetap tersedia dari unit asalnya.
- Tautan tersimpan ke tiket lintas unit akan 404. Redirect setelah pendaftaran mengarah ke unit sendiri, jadi alur normal tidak terdampak.
- Jejak aktivitas bertambah satu baris per pembukaan detail pasien luar jangkauan. Tidak ada data klinis di entri.

## Butir keputusan Zali
- **Master pasien bersama vs dibatasi wilayah/riwayat kunjungan.** Saat ini detail pasien dan formulir pendaftaran terbuka untuk pasien mana pun oleh loket unit mana pun (pasien dapat berobat di mana saja), sedangkan daftar master sudah dibatasi wilayah atau riwayat kunjungan. Pilihan: (a) tetap bersama dengan jejak audit (kondisi sekarang); (b) bersama hanya untuk pencarian eksak (NIK/No. RM), bukan lewat ID; (c) dibatasi wilayah/riwayat seperti master (404 di luar itu, pendaftaran pasien baru lintas wilayah lewat pencarian NIK). Risiko (a): ID berurutan memungkinkan penelusuran identitas (nama, NIK tersamar, alamat, telepon) seluruh pasien.
