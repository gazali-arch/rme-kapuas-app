# Catatan cadangan terenkripsi

Perubahan menanggapi temuan audit: dump tanpa enkripsi di server yang sama, volume `brankasdata` tidak ikut
dicadangkan, dan uji pulih tidak memeriksa trigger. Kaitan: AGENTS.md 3.3 (retensi 25 tahun) dan 6 (housekeeping).

## Yang dibuat layanan `cadangan`

- `rme-<waktu>.dump.age`: `pg_dump -Fc` dienkripsi.
- `brankas-<waktu>.tar.age`: tar isi volume `brankasdata` (dipasang hanya-baca), dienkripsi.
- Skrip: `deploy/cadangan.sh`. Image: `deploy/cadangan.Dockerfile` (postgres:16 + paket `age`).

## Pilihan alat: age

Image `postgres:16` tidak membawa `age`, dan `gpg` tidak dijamin ada. `age` ada di repositori Debian, cukup satu
kunci publik pendek, tanpa keyring. Aplikasi Go tidak berubah dan tidak ada dependensi baru.

## Kunci

1. Di komputer terpercaya (bukan server): `age-keygen -o kunci-cadangan.txt`. Baris `Public key: age1...` masuk ke
   `BACKUP_AGE_RECIPIENT` di `.env`.
2. Simpan `kunci-cadangan.txt` di luar server, minimal dua tempat terpisah. Kunci hilang berarti semua cadangan
   tidak dapat dibuka. Jangan taruh di Git atau di server.

## Bila `BACKUP_AGE_RECIPIENT` kosong atau tidak valid (fail-closed, sejak P0 Desember 2026)

Putaran cadangan **dibatalkan**: tidak ada berkas dibuat, termasuk berkas polos `.dump`/`.tar`. Log mencatat `GALAT`,
dan `deploy/cadangan/status-terakhir.txt` berisi `status: GAGAL` beserta alasannya (tanpa nilai kunci). Berkas cadangan
lama tidak dihapus. Alasan perubahan: berkas polos memuat seluruh data pasien dan terbaca siapa pun yang mengakses
folder host. Akibatnya, tanpa kunci yang benar **tidak ada cadangan sama sekali**, jadi `status-terakhir.txt` wajib
diperiksa operator (atau panel) setiap hari. `pasang-server.sh` kini menolak memasang tanpa kunci publik age yang valid.

## Retensi

Salinan lokal dihapus setelah `BACKUP_RETENSI_HARI` hari (bawaan 14). Ini aturan penghapusan yang sama seperti
sebelumnya (`find -mtime +N -delete`, hanya berkas `rme-*` dan `brankas-*`, hanya setelah putaran cadangan berhasil),
sekarang berlaku juga untuk berkas terenkripsi dan arsip brankas. Tidak ada penghapusan lain.

Salinan lokal 14 hari bukan retensi 25 tahun. **Salinan di luar server dengan retensi panjang MENUNGGU keputusan
Zali (lokasi dan biaya).** Penyedia belum dipilih. Sampai ada keputusan, salinan harus dibawa keluar server secara
manual dan berkala; cadangan di server yang sama tidak menolong bila server hilang.

## Uji pulih (`deploy/uji-pulih.sh`)

Pemeriksaan: kepala berkas age, dekripsi (bila `BACKUP_AGE_IDENTITY_FILE` diberikan), arsip brankas terbaca,
`pg_restore --list`, pemulihan ke database sementara, tabel inti dan jumlah baris, serta keberadaan dan status aktif
trigger penolak ini setelah pulih:

| Tabel | Trigger | Fungsi | Migrasi |
|---|---|---|---|
| audit_logs | audit_logs_tanpa_ubah_hapus, audit_logs_tanpa_truncate | audit_logs_tolak_ubah | 00001 |
| patients | patients_tanpa_hapus | tolak_hapus | 00003 |
| encounters | encounters_tanpa_hapus | tolak_hapus | 00003 |
| pemeriksaan | pemeriksaan_kunci | pemeriksaan_tolak_ubah_terkunci | 00004 |
| pemeriksaan | pemeriksaan_tanpa_hapus | tolak_hapus | 00004 |

Status laporan: `BERHASIL`, `GAGAL`, atau `SEBAGIAN` (berkas age ada, kunci pembuka tidak tersedia, pulih penuh
dilewati). Berkas lama tanpa enkripsi (`*.dump`) tetap diuji seperti sebelumnya.

### Uji pulih penuh (manual, berkala)

Kunci pembuka sebaiknya tidak ditaruh di server. Cara yang disarankan: salin cadangan terbaru ke komputer terpercaya,
dekripsi di sana (`age -d -i kunci-cadangan.txt -o rme.dump rme-<waktu>.dump.age`; untuk brankas
`age -d -i kunci-cadangan.txt brankas-<waktu>.tar.age | tar -tf -`), lalu `pg_restore` ke PostgreSQL 16 sementara dan
jalankan pemeriksaan yang sama. Alternatif: pasang berkas kunci sementara ke layanan `uji-pulih`, set
`BACKUP_AGE_IDENTITY_FILE`, jalankan uji, lalu hapus berkas kunci dari server.

## Belum dikerjakan

- Salinan luar server dan retensi panjang (menunggu Zali). Mekanisme sementara: lihat `docs/catatan-deploy-p0.md`.
- Pemantauan otomatis kegagalan cadangan di panel A-Dinkes. Saat ini log dan `status-terakhir.txt`.
