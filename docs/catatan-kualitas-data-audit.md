# Catatan: laporan kualitas data (temuan audit F-10 dan F-17)

Rute: `GET /rme/laporan/kualitas-data` (izin laporan).

## Jejak audit
Setiap pembukaan mencatat satu entri `VIEW laporan kualitas data`. Target: `<id unit> tampilan=<agregat|penuh> <YYYY-MM>`. `<id unit>` adalah unit yang dinilai (`auth.UnitID`), satu unit.
`tampilan=agregat` untuk peran lingkup kabupaten (`IzinLaporanKab` tanpa `IzinIdentitas`, mis. dinkes_bidang) dan
untuk permintaan tanpa sesi (fail-closed); `tampilan=penuh` untuk peran lainnya. Label tidak berarti seluruh kabupaten dinilai.
Teks UI Dinkes menyebut nama unit yang dinilai ("Ringkasan temuan untuk <nama unit> ...").
Target tidak memuat No. RM, nama, atau NIK.

## Penyamaran
- Peran dengan `IzinLaporanKab` tanpa `IzinIdentitas` (dinkes_bidang): tabel No. RM diganti ringkasan per jenis
  temuan dan jumlah individu. Temuan NIK/BPJS ganda ditulis "dipakai lebih dari satu catatan".
- Peran lain (kapus, admin_puskesmas, dokter, dsb.): tampilan tidak berubah, termasuk "sama dengan <No. RM lain>".
- Skor dan logika penilaian tidak berubah. `Masalah` hanya mendapat field `Lain` (jumlah catatan lain) dan metode
  `UraianTanpaRM`/`JenisTemuan`.

## Catatan terbuka
- admin_puskesmas tidak memegang `IzinIdentitas` tetapi tetap melihat relasi No. RM (diminta tidak berubah). Bila
  kebijakan diperketat, ganti syarat `lingkupKab` di `internal/modules/kualitas/handlers.go`.
- Handler saat ini menilai satu unit (unit sesi), belum menggabungkan seluruh Puskesmas.
