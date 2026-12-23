# Catatan: Dinkes hanya melihat angka agregat (audit F-02, butir 24)

Keputusan Zali: Dinkes hanya melihat angka agregat. Akun tanpa bidang ditolak di semua laporan Puskesmas yang memuat data per orang.

Sebelumnya `dinkes_bidang` memegang `IzinLaporan`, sehingga seluruh `/rme/laporan/*` terbuka. Daftar per orang hanya disamarkan. Kini ada izin `IzinLaporanOrang` (`laporan.orang`).

## Izin

| Peran | IzinLaporan | IzinLaporanKab | IzinLaporanOrang |
|---|---|---|---|
| kapus | ya | tidak | ya |
| admin_puskesmas | ya | tidak | ya |
| pj_klaster | ya | tidak | ya |
| dinkes_bidang | ya | ya | **tidak** |
| peran lain | tidak | tidak | tidak |

## Rute per orang (butuh IzinLaporanOrang; Dinkes 403)

Aturan awalan di `cmd/server/main.go` (daftar Aturan `/rme/`, awalan terpanjang menang):

| Awalan | Rute yang tertutup | Isi per orang |
|---|---|---|
| `/rme/laporan/formulir-15` | formulir-15, formulir-15.xlsx | NIK, nama, alamat (kesakitan/kematian) |
| `/rme/laporan/formulir-19` | formulir-19, formulir-19.xlsx | nama bayi, orang tua, NKK, alamat |
| `/rme/laporan/kunjungan-rumah` | kunjungan-rumah | nama, alamat, riwayat sensitif per keluarga |

`auth.Wajib` memakai `strings.HasPrefix` polos. `formulir-15` dan `formulir-19` tidak menangkap formulir lain (tidak ada `formulir-150` dan sebagainya); `formulir-1` sengaja tidak dipasang karena akan menangkap formulir-10, 11, 13, 14, 15, 17, 19. Tes memastikan formulir-11 dan formulir-14 tetap 200 untuk Dinkes.

## Rute agregat (IzinLaporan; Dinkes tetap 200)

- `/rme/laporan` (alihan ke pmk), `pmk`, `klaster`
- `formulir-11`, `formulir-13`, `formulir-14` dan `.xlsx` (kesakitan dan 10 besar penyakit, angka)
- `formulir-5` dan `.xlsx` (imunisasi), `formulir-10` dan `.xlsx` (isian dan angka; POST isian tetap ditolak untuk Dinkes lewat pemeriksaan di handler)
- `wilayah`, `pws` (angka per desa), `sarana`, `posyandu` (rekap per Posyandu), `jejaring` (rekap per unit)
- formulir isian (`formulir-1` sampai `-9`, `-17`, `klaster/*`) dibaca sebagai angka
- `kualitas-data`: Dinkes mendapat tampilan agregat per jenis temuan tanpa No. RM (#266); `lingkupKab` di `internal/modules/kualitas/handlers.go`
- `/rme/dasbor`: angka ringkas

## Catatan

- Kode penyamaran untuk Dinkes (`samarkanSensitif`, `SamarkanRekap`, `lingkupKab`) sengaja dipertahankan sebagai lapis kedua bila izin kelak diubah. Tesnya tetap ada di paket `laporan` dan `pws`.
- Tes tingkat server memeriksa 403 untuk GET dan `.xlsx` rute per orang, 200 untuk rute agregat, dan kontrol positif Kapus. Penyamaran untuk Kapus dan Admin tidak berubah.
- Tautan menu Dinkes ke F15/F19/kunjungan rumah (bila ada) belum diperiksa; tautan itu kini berujung 403.
