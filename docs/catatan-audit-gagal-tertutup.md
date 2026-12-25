# Catatan: ekspor dan bacaan per orang gagal-tertutup bila jejak tidak tertulis

Keputusan Zali (butir 31): ekspor dan baca data per orang gagal-tertutup bila jejak tidak tertulis.
Latar: temuan F-08. `loket.Store.Catat` hanya menulis log bila penulisan jejak gagal, sehingga ekspor tetap berjalan tanpa jejak.

## Perilaku

- Jejak ditulis **sebelum** byte respons apa pun. Bila penulisan gagal (galat, atau lewat 3 detik), server menjawab
  **HTTP 500** dengan tubuh `Jejak aktivitas tidak dapat dicatat, jadi permintaan dibatalkan. Coba lagi.`
  Data, berkas XLSX, dan header unduhan tidak dikirim.
- Log server mencatat galat tanpa target dan tanpa identitas.
- Isi jejak (pelaku, aksi, target) tidak berubah dari sebelumnya.
- Implementasi: `audit.CatatKeras` (`internal/platform/audit/keras.go`). Handler laporan, kinerja, dan klaimjkn
  menerima `Audit audit.Pencatat`. `cmd/server/main.go` membuat satu pencatat (memori atau Postgres) yang dipakai
  Loket dan ketiga handler itu. `Audit == nil` (uji unit) memakai `Lk.Catat` lama.

## Cakupan

Ekspor (`EXPORT_DATA`):

| Rute | Berkas |
|---|---|
| `/rme/laporan/{formulir isian}.xlsx` (Formulir 1, 2, 3, 4, 6, 7, 8, 9, 17, 20, dan formulir klaster) | `laporan/formisian.go` |
| `/rme/laporan/formulir-5.xlsx` | `laporan/formulir05.go` |
| `/rme/laporan/formulir-10.xlsx` | `laporan/formulir10.go` |
| `/rme/laporan/formulir-11.xlsx`, `formulir-13.xlsx` | `laporan/handlers.go` (`kesakitanXLSX`) |
| `/rme/laporan/formulir-14.xlsx` | `laporan/handlers.go` (`sepuluhBesarXLSX`) |
| `/rme/laporan/formulir-15.xlsx`, `formulir-19.xlsx` | `laporan/formulir15.go`, `formulir19.go` |
| `/rme/kinerja.xlsx` | `kinerja/handlers.go` |
| `/rme/klaim/cetak` | `klaimjkn/handlers.go` |

Bacaan per orang (`VIEW`):

| Rute | Berkas |
|---|---|
| `/rme/laporan/formulir-15`, `formulir-19` | `laporan/formulir15.go`, `formulir19.go` |
| `/rme/laporan/kunjungan-rumah` | `laporan/kunjungan_rumah.go` |
| `/rme/klaim` | `klaimjkn/handlers.go` |

Tidak diubah: VIEW agregat (PWS, kualitas) dan jejak `UPDATE` (isian, tutup buku).

## Ketersediaan

Bila tabel `audit_logs` atau database sakit, rute di atas berhenti dengan 500 sampai jejak dapat ditulis lagi.
Ini konsekuensi yang disengaja: tanpa jejak, tidak ada data per orang yang keluar. Pengguna cukup mencoba lagi.
Pencatat Postgres dibatasi 3 detik per penulisan, jadi permintaan tidak menggantung.

## Belum dikerjakan

1. **Layar jejak Dinkes** dan **`facility_id` yang tidak bergantung cookie unit**. Keduanya butuh kueri SQL baru (sqlc)
   dan perubahan di modul loket. Menunggu izin Zali.
2. **Bacaan non-ekspor lain yang masih memakai `Lk.Catat`** (hanya log bila jejak gagal): semua modul di luar
   laporan, kinerja, dan klaimjkn, serta VIEW agregat. `loket.Store.Catat` juga masih memegang mutex store selama
   penulisan jejak (I/O di bawah kunci). Memperbaikinya menyentuh loket.
3. Tes Postgres sungguhan untuk jalur 500 belum ada. Tes memakai pencatat memori yang disuntik gagal.

## Kualitas data
`/rme/laporan/kualitas-data` tampilan penuh (peran Puskesmas; memuat No. RM per individu) ikut gagal-tertutup lewat `kualitas.Handler.Audit`. Tampilan agregat untuk Dinkes (tanpa No. RM) tetap memakai pencatat lama.

## Catatan teknis
- Variabel paket `bungkusAudit` di `cmd/server/main.go` hanya diisi tes (nil di produksi). Aman selama tes `cmd/server` tidak paralel; bila kelak paralel, ganti dengan opsi pada `newHandler`.
- Handler tanpa `Audit` (nil) kembali ke `Lk.Catat` yang fail-open. `main.go` mengisi semua handler yang tercantum; handler baru wajib mengisinya.
