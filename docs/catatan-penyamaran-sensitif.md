# Catatan penyamaran data sensitif (HIV, TB, jiwa berat)

## Keputusan pemilik (Zali)
Untuk data sensitif, peran Admin, Kapus, dan Dinkes hanya melihat 2-3 karakter awal NIK, nama, dan alamat; sisanya
tanda bintang (mis. `Sar***`, `31**************`). Dokter, perawat, bidan, dan petugas poli TB melihat lengkap.

## Yang dikerjakan
- `loket.SamarkanAwal(s, n)` (`internal/modules/loket/samar_awal.go`): n rune awal, sisanya `*`, panjang tetap.
  Kosong tetap kosong, n negatif dianggap 0. Bila teks tidak lebih panjang dari n, satu karakter terakhir tetap
  ditutup agar nilai pendek tidak tampil utuh. Pembungkus: `SamarkanNIKAwal` (2), `SamarkanNamaAwal` (3), `SamarkanAlamatAwal` (3).
- `NIKMask`, `NamaSamar`, `SamarkanNama` (TV, antrean) tidak diubah.
- Formulir 15 dan 19 (`internal/modules/laporan/sensitif.go`, `formulir15.go`, `formulir19.go`), tampilan web dan xlsx:
  - Baris sensitif untuk peran tanpa `IzinPeriksa` (Kapus, Admin, Dinkes, PJ klaster) memakai penyamaran awal.
  - F15: baris sensitif = ada diagnosis TB (`rajal.DxTB`, A15-A19), diagnosis HIV, diagnosis jiwa berat (F20.x), atau kunjungan di poli sensitif. NIK,
    nama, dan seluruh alamat (termasuk desa) disamarkan; diagnosis tampil "Diagnosis sensitif", kode ICD "—", nama poli
    memakai `NamaPublik()`.
  - F19: tidak ada kolom diagnosis. Baris sensitif bila ibu pernah punya kunjungan sensitif (diagnosis TB/HIV atau poli
    sensitif) di unit lingkup sampai akhir bulan laporan. Nama bayi, orang tua, dan alamat disamarkan.
  - Baris biasa tidak berubah (Kapus tetap lengkap; Admin/Dinkes tetap penyamaran lama).
  - Peran dengan `IzinPeriksa` tidak berubah.
- Matriks izin dan `IzinIdentitas` Kapus TIDAK diubah.

## PERLU KONFIRMASI PEMILIK
- Daftar HIV: repo tidak punya daftar kode HIV. Dipakai ICD-10 B20-B24 dan Z21 (`laporan.DxHIV`).
- Jiwa berat: sebagian tercakup. `data/klinis/jiwa-berat-kode.csv` memuat F20 dan F20.0-F20.6 (KMK HK.01.07/MENKES/1936/2022),
  dipakai `laporan.DxJiwaBerat` dan ikut `DxSensitif`. Belum tercakup: psikotik akut (F23.x), F20.9, F25, F29, F31 karena
  tidak ada di sumber. Rinciannya di `docs/catatan-penyamaran-jiwa-berat.md`; file daftar kode dari pemilik masih diminta.
- Rawat inap: diagnosis rawat inap tidak dibaca; hanya diagnosis rawat jalan dan poli.
- Karakter awal NIK (2 digit) membuka sebagian kode provinsi, dan alamat 3 karakter awal biasanya "Jl.", jadi nyaris
  tidak informatif. Pemilik dapat menyesuaikan konstanta `AwalNIK` dan `AwalNama`.

## BELUM dicakup
- Laporan kualitas (`kualitas/handlers.go:120`), klaim JKN (`klaimjkn/klaimjkn.go:127`), PWS (`pws/mingguan.go:130`).
- Rekam medis, daftar TB (`rajal/tb_daftar.go`), dan layar lain yang menampilkan identitas.
- Izin HIV per pemeriksa (siapa saja yang boleh membuka data HIV) belum dibahas.
- Hasil lab sensitif dan isian `hiv_*`/`tb_*` tidak dipakai sebagai penanda baris sensitif.
