# Catatan Kasir: usulan layanan belum tertagih

## Masalah
Pada rincian kasir, "Usulan dari layanan" (lab, tindakan, paket obat) berstatus "Belum" tetapi tombol Bayar langsung menutup rincian. Kuitansi hanya memuat A.1 dan retribusi usulan hilang tanpa peringatan.

## Perilaku sekarang
`POST /rme/loket/kasir/{vid}/bayar` pada kunjungan UMUM berstatus BELUM yang masih punya usulan belum masuk rincian:

| Parameter | Hasil |
|---|---|
| tanpa `usulan` atau nilai lain | 422, halaman kasir yang sama menampilkan panel konfirmasi (bukan modal) |
| `usulan=masukkan` | usulan diterapkan dan dibayar dalam satu penyimpanan (atomik); kuitansi memuat usulan |
| `usulan=tanpa` + `alasan` kode baku | dibayar tanpa usulan; kode alasan tersimpan |
| `usulan=tanpa` tanpa alasan sah | 422, panel konfirmasi tampil lagi |

Panel merinci usulan yang belum masuk (asal, kode, uraian, jumlah, nilai) dan total nilainya. Daftar usulan selalu dihitung ulang di server; formulir tidak dapat menyisipkan usulan sendiri.

Kode alasan baku (`loket.DaftarAlasanTanpaUsulan`): `OBAT_SENDIRI` (pasien membawa obat sendiri), `PEMERIKSAAN_BATAL`, `DITANGGUNG_PROGRAM`, `LAINNYA`. Tidak ada teks bebas.

Tidak terpengaruh: kunjungan JKN (`DITANGGUNG_JKN`), `TANPA_RETRIBUSI`, kunjungan tanpa usulan belum masuk, dan pembayaran Pustu (`Store.Bayar`). Parameter konfirmasi yang dikirim tanpa usulan belum masuk diabaikan dan tidak disimpan.

## Penyimpanan dan audit
- Alasan disimpan di `Pembayaran.TanpaUsulan` (json `tanpa_usulan`) pada jsonb `pembayaran` yang sudah ada. Tidak ada migrasi.
- Audit `UPDATE pembayaran` memakai target `<vid> <no kuitansi> tanpa usulan <KODE>` (untuk total nol: `<vid> tanpa retribusi tanpa usulan <KODE>`). Bila usulan dimasukkan, audit `UPDATE rincian usulan` dicatat juga.
- Pembatalan kuitansi mengosongkan penanda; pembayaran ulang menentukan sendiri. Jejak pembayaran awal tetap ada di audit.

## Rekap harian
Bagian "Pembayaran tanpa usulan layanan" pada `/rme/loket/kasir/rekap` dan baris "Bayar tanpa usulan" di lembar Ringkasan XLSX: jumlah pembayaran dan total rupiah per kode alasan, menurut tanggal pembayaran. Tanpa identitas pasien.

## Batas yang disengaja
- Usulan baru ada setelah pemeriksaan selesai (aturan lama `UsulanSiap`). Sebelum itu tidak ada usulan, sehingga Bayar berjalan seperti semula.
- Penolakan 422 dipakai sebagai langkah konfirmasi (pola yang sama dengan aksi kasir lain), bukan redirect.
- Server tidak membandingkan ulang usulan di dalam kunci penyimpanan untuk jalur "tanpa usulan". Bila pemeriksa menyelesaikan pemeriksaan tepat di antara dua permintaan, pembayaran dengan alasan tetap sah dan tercatat.

## Butir keputusan Zali
1. Apakah `LAINNYA` perlu teks bebas (saat ini tidak, demi tanpa data bebas di audit)?
2. Apakah `DITANGGUNG_PROGRAM` dan `PEMERIKSAAN_BATAL` perlu persetujuan Kapus, atau cukup tampil di rekap?
3. Kolom khusus di DB (untuk laporan lintas hari/Puskesmas) menunggu migrasi terpisah; sekarang hanya terbaca lewat jsonb.
4. Apakah kasir boleh membayar saat pemeriksaan belum selesai (usulan belum final)? Perilaku lama dipertahankan.
