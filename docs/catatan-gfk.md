# Catatan GFK Kabupaten (tahap 1)

Ruang kerja GFK (PRD 3.4) di alamat `/gfk`, layout `templates/layouts/logistics.html`. Peran `gfk` memegang izin `gfk` saja
(ditambah pengaturan pribadi). Peran ini tidak punya izin identitas, pemeriksaan, apotek Puskesmas, laporan, maupun layar
Puskesmas lain (ZERO PATIENT DATA, AGENTS 3.2); uji `TestGFKZeroPatientData` memeriksanya. Wajib TOTP seperti peran Dinkes.

## Yang ada

- **Stok pusat** (`/gfk/stok`): stok per batch memakai mesin stok Apotek dengan unit `gfk-kapuas` (migrasi 00026 membuat
  fasilitas GFK). Penerimaan dari pemasok, koreksi stok opname, dan pengeluaran batch kedaluwarsa. Radar kedaluwarsa dan stok
  menipis di beranda.
- **LPLPO** (`/gfk/lplpo`): rekap permintaan 26 Puskesmas dari stok dan mutasi Apotek tiap Puskesmas (parameter LPLPO
  berversi yang sama), plus rincian per Puskesmas.
- **SBBK** (`/gfk/sbbk`): memilih Puskesmas tujuan dan jumlah per obat. Stok GFK dipotong FEFO (batch kedaluwarsa tidak
  dikirim), stok Apotek Puskesmas bertambah, dan mutasi tercatat (`KELUAR_SBBK` di GFK, `MASUK` di Puskesmas) dalam satu
  transaksi dengan penguncian baris dan nomor urut. Nomor `SBBK/GFK/<tahun>/<urut>`. Tabel `sbbk` append-only. Lembar cetak
  HTML dengan tombol Cetak.
- Akun contoh `gfk1` (lingkungan uji). Akun sungguhan dibuat Tim IT Dinkes (`cmd/akun`).

## Perlu konfirmasi

- **SBBK ke Pustu.** PRD menyebut SBBK menambah stok Puskesmas dan Pustu/UPKDK. Sementara SBBK masuk ke Apotek Puskesmas induk,
  lalu Apoteker meneruskan ke Pustu lewat Distribusi dua langkah yang sudah ada (`docs/catatan-pustu.md`). Apakah GFK perlu
  mengirim langsung ke sub-stok Pustu.
- **Sumber permintaan LPLPO.** Permintaan dihitung dari stok optimum dikurangi sisa. Apakah Puskesmas perlu menekan tombol
  "Kirim LPLPO" ke GFK dan GFK menyetujui atau mengubah jumlah.
- **Daftar obat GFK.** Stok awal contoh memakai obat paket resep contoh dengan jumlah dummy. Daftar obat dan stok awal GFK
  sebenarnya dari Dinkes.
- **Radar 26 Puskesmas.** PRD menyebut radar kritis/ED GFK dan 26 Puskesmas. Tahap 1 baru radar GFK.

## Belum dibuat

- PDF SBBK ber-QR lewat Typst (butuh modul cetak terpusat, AGENTS 5).
- SBBK koreksi (membatalkan SBBK salah) dan penerimaan konfirmasi oleh Puskesmas.
- Integrasi SSL-SMILE (fase 2, butuh spesifikasi dan kredensial dari Dinkes).
- Migrasi `00026` bagian turun menghapus mutasi `KELUAR_SBBK` agar pembatas jenis mutasi lama dapat dipasang kembali.