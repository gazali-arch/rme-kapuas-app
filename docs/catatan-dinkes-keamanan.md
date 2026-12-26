# Catatan audit keamanan dan data A-Dinkes (ronde 1)

Audit dilakukan Desember 2026 oleh penguji (HTTP langsung dengan curl, tanpa Playwright) dan agen keamanan (telaah kode),
pada `main` setelah PR #260. Lingkup: `/dinkes/*`, `/rme/laporan/*`, kualitas, PWS, klaim JKN, kinerja. Server uji berjalan
di mode staging tanpa PostgreSQL, jadi TOTP, jejak di PostgreSQL, dan cookie `Secure` tidak teruji (lihat bagian terakhir).

## Sudah baik (terverifikasi)
- Tanpa sesi: semua rute `/dinkes/*` dan laporan 303 ke login. Peran Puskesmas, GFK, Labkesda: 403 pada `/dinkes/*`.
- Buka kunci hanya bidang `admin`, alasan wajib, tercatat (termasuk `DENIED`). Brankas memeriksa bidang di tiap akses.
- Laporan untuk `dinkes_bidang`: Formulir 15/19 (web dan xlsx) tanpa NIK utuh; kasus HIV/TB disamarkan.
- `Cache-Control: no-store` global; CSP, nosniff, X-Frame-Options ada. Tidak ada SQL yang dibangun dengan string. Tidak ada IDOR di
  Brankas, Kinerja, Tutup Buku. Parameter nakal (`?bulan=`, id brankas aneh) tidak menghasilkan 5xx atau pantulan skrip.

## Temuan dan status

| ID | Tingkat | Temuan | Status |
|---|---|---|---|
| T-01, F-05 | Tinggi | Bidang mana pun bisa `POST /dinkes/konfigurasi`; tanggal berlaku tanpa batas atas mengunci kunci selamanya | Diperbaiki di #265 |
| T-02 | Sedang | Bidang mana pun bisa mencatat uji restore | Diperbaiki di #265 |
| F-01 | Tinggi | Kunjungan rumah menampilkan nama lengkap dan No. RM kepada Dinkes | Diperbaiki di #264 |
| F-10, F-17 | Sedang | Kualitas data: No. RM dan relasi tanpa jejak audit | Diperbaiki di #266 |
| F-09 | Sedang | Modul ekspor bukti SPM tidak ada | Inti dibuat di #267 (belum ada rute; menunggu keputusan) |
| F-02 | Tinggi | `IzinLaporan` bercampur: rute daftar per orang ada di bawah awalan yang sama dengan laporan agregat | Dijaga tes di #268; pemisahan izin menunggu keputusan |
| F-03 | Tinggi | Pemeriksaan "SK bidang" untuk BNBA sensitif tidak ada; akun tanpa bidang tetap membuka laporan Puskesmas | Sebagian (#265: bidang kosong ditolak untuk aksi ubah di `/dinkes`); sisanya menunggu keputusan |
| F-04 | Sedang | Jiwa berat (dan kode HIV tambahan) tidak disamarkan di F15/F19 | Jiwa berat: blok F20-F29 disamarkan (`catatan-penyamaran-jiwa-berat.md`), menunggu konfirmasi dokter; kode HIV tambahan belum |
| T-04 | Tinggi bila staging terjangkau publik | Halaman login staging mencetak kata sandi demo dan PIN | Menunggu keputusan (infrastruktur) |
| F-06, B-01 | Sedang | `APP_TOTP` selain `wajib` mematikan TOTP di produksi tanpa galat | Diperbaiki di `internal/config` (butir 28): produksi menolak start bila `APP_TOTP` bukan `wajib`; lihat `docs/catatan-totp-produksi.md` |
| T-05 | Info | TOTP tidak diwajibkan di staging (bawaan `mati`) | Tidak diubah: staging memang boleh tanpa TOTP; jangan isi data nyata di staging |
| F-07 | Sedang | Penghitung kode TOTP salah per sesi dan direset tiap login | Di luar wilayah (auth); menunggu keputusan |
| F-08 | Sedang | Audit gagal-terbuka: ekspor lanjut walau jejak tidak tertulis | Di luar wilayah (`loket/store.go`); menunggu keputusan |
| T-03, F-14 | Sedang | Tanpa token CSRF atau pemeriksaan `Origin`; hanya `SameSite=Strict` | Diperbaiki di `internal/platform/web/origin.go` (butir 32): POST lintas-origin ditolak 403; lihat `docs/catatan-origin-post.md` |
| T-06 | Sedang | Jejak aksi Dinkes bergantung pada cookie `rme-unit`; Dinkes tidak punya layar jejak | Di luar wilayah; menunggu keputusan |
| F-11 | Rendah | Mencabut bidang tidak mengakhiri sesi aktif; sesi tanpa umur maksimum | Di luar wilayah (auth) |
| F-13 | Rendah | Pemasangan TOTP pertama hanya butuh sandi sementara | Menunggu keputusan |
| T-08 | Rendah | `SamarkanAwal` membocorkan panjang nama dan alamat | Di luar wilayah (`loket/*`) |
| T-09 | Info | Bidang lain bisa membatalkan berkas Brankas kategori `umum` milik bidang lain | Menunggu keputusan |
| F-15 | Rendah | `aman()` xlsx hanya memeriksa byte pertama | Belum dikerjakan; xlsx memakai `SetCellStr` (rumus tidak dievaluasi) |
| F-16 | Rendah | F19 lingkup kabupaten memindai seluruh riwayat 26 Puskesmas per permintaan | Belum diukur |
| F-21 | Info | Dokumen usang (daftar 12 SPM, daftar HIV) | `catatan-adinkes.md` diperbarui di PR ini |

## Hal yang tidak teruji
TOTP (pendaftaran, kode benar/salah, pemulihan; butuh PostgreSQL, `APP_TOTP_KEY`, `APP_TOTP=wajib`), jejak di PostgreSQL dan trigger
append-only, `SistemPostgres`, atribut `Secure` cookie dan HSTS (butuh HTTPS), pembatasan percobaan masuk per akun atau per IP
(T-07), dan perilaku bila lebih dari satu replika (F-25).
