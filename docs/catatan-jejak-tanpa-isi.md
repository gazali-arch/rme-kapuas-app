# Catatan: Jejak aktivitas tanpa isi

Status: perbaikan pemblokir audit (branch `fix/p0-jejak-tanpa-isi`).

## Masalah

Halaman Jejak aktivitas (`/rme/admin/jejak`) dapat dibuka Admin Puskesmas dan Kapus. Target audit memuat isi klinis dan
identitas, mis. `CREATE diagnosis B20 V-0005`, `CREATE resep 92004603 V-0005`, `CREATE kunjungan V-0005 U-003 (RM-100008)`.
Gabungan baris itu mengaitkan No. RM dengan diagnosis HIV dan ARV. Ini bertentangan dengan keputusan bahwa admin, Kapus,
dan Dinkes tidak melihat data sensitif, dan dengan aturan audit "tanpa isi".

## Aturan

Aksi dan target jejak hanya memuat jenis aksi dan ID teknis (ID kunjungan `V-`, pasien `P-`, dokumen, nomor antrean `U-`,
nomor kuitansi/SBBK/spesimen). Tidak boleh memuat kode ICD-10, kode atau nama obat KFA, kode tindakan atau tes, No. RM,
nama, NIK, nilai lab, atau teks bebas.

## Perubahan penulisan (entri baru)

| Tempat | Sebelum | Sesudah |
|---|---|---|
| rajal `TambahDxJaga` | `CREATE diagnosis B20` | `CREATE diagnosis` (target `V-…`) |
| rajal `TambahResepJaga`, `pelimpahan` | `CREATE resep 9200…` | `CREATE resep` (+ ` lanjutan resep dokter`) |
| rajal `TambahTindakan` | `CREATE tindakan JAHIT` | `CREATE tindakan` |
| rajal `TerapkanTemplate` | `UPDATE template J06.9` | `UPDATE template` |
| rajal `Simpan` | `UPDATE pemeriksaan tb_hiv` (nama bagian) | `UPDATE pemeriksaan` |
| loket `CREATE pasien` | target `RM-100008` | target `P-0008` |
| loket `CREATE kunjungan` | `V-0005 U-003 (RM-100008)` | `V-0005 U-003` |
| loket `CREATE kunjungan Pustu` | `V-… <nama tarif>` | `V-…` |
| loket rincian (`UPDATE rincian`, `usulan`) | `V-… +KODE_TARIF` | `V-…` |
| loket `CANCEL kuitansi` | `… alasan: <teks bebas>` | `V-… <no. kuitansi>` (alasan tetap di data kuitansi batal) |
| lab `SIGN hasil lab rujukan` | `V-… <kode tes>` | `V-…` |
| labkesda `CREATE spesimen pasien mandiri` | `<kode> RM-…` | `<kode> P-…` |
| dinkes buka kunci tutup buku | `… <alasan teks bebas>` | `<unit> <bulan>` (alasan tetap tersimpan pada pembukaan) |

Tidak diubah karena bukan isi pasien: apotek (`DISPENSE obat V-…`), stok/penerimaan obat (KFA + batch persediaan,
tidak terkait pasien; lihat tindak lanjut), posyandu dan kasir (tidak menulis target berisi).

## Penyaring tampilan (entri lama)

Tabel `audit_logs` append-only, jadi entri lama tidak diubah. `audit.Samarkan` (internal/platform/audit/samar.go)
menyamarkan pola isi pada Aksi dan Target saat halaman Jejak aktivitas dirender (`internal/modules/pengaturan/handlers.go`,
bagian `jejak`). Itu satu-satunya pembaca `Jejak()` untuk tampilan, dan tidak ada ekspor jejak.

Pola (hasilnya `[disamarkan]`):

1. No. RM: `\(?\bRM-[0-9]+\)?`. Kurung ikut dibuang.
2. ICD-10: `\b[A-Z][0-9]{2}(?:\.[0-9]{1,2})?\b` (huruf, 2 digit, opsional titik dan 1–2 digit).
3. KFA/NIK: deret 8 digit atau lebih yang **berdiri sendiri** (`samarkanKFA`). Deret yang menempel pada `/`, `-`, `_`, `.`, huruf,
   atau angka dibiarkan (kode desa di nomor setoran, ID Posyandu, cap waktu). Akibatnya bentuk seperti `kfa-92004603`,
   `92004603-01`, atau `92004603.` tidak disamarkan; penulis jejak tidak memakai bentuk itu (dikunci tes negatif).

Uji batas (`samar_test.go`): tidak berubah untuk `V-0005`, `P-0008`, `R-0001`, `U-003`, `KW/MANTANGAI/2025/01/0001`,
`SBBK/GFK/2025/0001`, `LAB-2025-0001`, `ST/…/6203010/20250101-150405`, tanggal `2025-01-02`, `Rp1000000`, angka 7 digit,
`B2`, `B200`, `AB20`. Batas yang diketahui: deret 8 digit murni tanpa pemisah (mis. `20250102`) dianggap KFA; jejak
tidak menulis format itu. Kode huruf+2 digit lain yang berdiri sendiri (mis. nomor batch `B12`) ikut disamarkan.

## Tidak diubah, perlu keputusan

- `VIEW layar periksa V-… bagian sensitif: HIV` dan `VIEW rekam medis P-… bagian sensitif: HIV, lab sensitif`
  tetap tampil ke admin/Kapus. Banyak tes akses HIV bergantung pada baris ini, dan baris itu sengaja mencatat akses
  sensitif. Tetapi ia menyatakan kategori sensitif per kunjungan. Putuskan apakah kategori disamarkan untuk
  peran non-klinis (cukup tambah pola ke `Samarkan`, tanpa mengubah data).
- Stok obat apotek/GFK (`CREATE penerimaan obat <KFA> <batch> +n`) memuat KFA persediaan, bukan data pasien. Kini
  tampil `[disamarkan] <batch> +n` bagi admin. Bila audit stok perlu kode obat, tambahkan ID batch/stok teknis.

## Tindak lanjut ranap (tidak disentuh)

Pola serupa di `internal/modules/ranap`: `CREATE triase UGD <kategori>` (igd.go:143), `CREATE rawat inap penilaian
<instrumen>`, `CREATE rawat inap MAR <kode>`, `SIGN rawat inap pulang <cara>`, `CREATE rawat inap pernyataan <jenis>`
(store.go), dan `aksi` dinamis pada klaim.go:233 dan poned.go:208. Perlu dirapikan di cabang ranap. Selama itu,
penyaring tampilan hanya menyamarkan kode ICD/KFA/RM, bukan label kategori ini.

## Tes

- `internal/platform/audit/samar_test.go`: penyaring, positif dan negatif.
- `internal/modules/rajal/jejak_tanpa_isi_test.go`, `internal/modules/loket/jejak_tanpa_isi_test.go`: entri tersimpan.
- `cmd/server/jejak_tanpa_isi_test.go`: admin1 dan kapus1 membuka halaman; baris diikat pada aksi dan target.

## Tambahan setelah tinjauan independen
- Penyaring KFA kini hanya menyamarkan deret 8 digit atau lebih yang **berdiri sendiri**. Deret yang menempel pada `/`, `-`, `_`, `.`, huruf, atau angka dibiarkan, sehingga kode desa di nomor setoran Pustu (`ST/MANTANGAI/6203092005/...`) dan ID Posyandu (`pos-6203092005-01`) tetap terbaca. Tes memakai kode desa asli (`62.03.09.2005`).
- Tes tampilan halaman: `internal/modules/pengaturan/jejak_tampil_test.go` menyisipkan entri lama (`CREATE diagnosis B20`, `CREATE resep 92004603`, `(RM-100008)`) dan memastikan `JejakTampil` (fungsi yang dipakai halaman `/rme/admin/jejak`) menyamarkannya tanpa mengubah entri tersimpan.
- Isi yang **sengaja dibiarkan** di target audit, beserta alasannya:
  - Stok apotek dan GFK (`apotek/stok.go`: `<KFA> <batch> ±n`): data persediaan, bukan data pasien; audit stok perlu mengenali obat. Di halaman jejak KFA-nya tetap tampil `[disamarkan]`.
  - A-Dinkes `VIEW A-Dinkes peringatan dini <kode penyakit>`: kode aturan SKDR agregat kabupaten, tidak terkait pasien.
- **Tindak lanjut rawat inap** (dikerjakan bersama perubahan ranap, tidak di PR ini): `MAR <kode>` (obat per episode pasien), `CREATE triase UGD <kategori>`, `SIGN rawat inap pulang <cara>`, `penilaian <instrumen>`, `pernyataan <jenis>`, dan aksi dinamis di `klaim.go` dan `poned.go`.
