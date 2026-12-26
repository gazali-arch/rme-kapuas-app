# Panduan Uji Manual Localhost — RME Puskesmas Kapuas

Dokumen ini untuk petugas yang **awam teknis**. Ikuti langkah demi langkah. Semua perintah dijalankan di **PowerShell** pada folder repositori.

---

## 1. Cara Menjalankan Aplikasi

1. Buka PowerShell di folder proyek.
2. Jalankan:
   ```powershell
   powershell -ExecutionPolicy Bypass -File .\jalankan.ps1
   ```
3. Tunggu hingga muncul baris: `Server berjalan di http://127.0.0.1:8080`.
4. Buka browser, kunjungi: **http://127.0.0.1:8080**
5. Halaman login muncul. Gunakan akun di bawah.
6. **Untuk masuk dengan akun kedua sekaligus:** buka **Jendela Incognito / InPrivate** (Ctrl+Shift+N / Ctrl+Shift+P), lalu buka URL yang sama.

---

## 2. Daftar Akun Demo & Peran

Semua akun pakai sandi: **`demo`**  
PIN tanda tangan (ditanyakan saat menyelesaikan pemeriksaan/validasi lab/kasir): **`246810`**

| No | Username | Peran (Aktif) | Workspace / Menu Utama |
|---|---|---|---|
| 1 | `loket1` | `loket_kasir` | Antrean dan Loket, Kasir, Master Pasien |
| 2 | `dokter1` | `dokter` | Kunjungan Rawat Jalan, Laporan (baca) |
| 3 | `perawat1` | `perawat` | Kunjungan Rawat Jalan, Imunisasi, CKG |
| 4 | `bidan1` | `bidan` | Kunjungan Rawat Jalan, KB, ANC, Persalinan |
| 5 | `apoteker1` | `apoteker_unit` | Farmasi Puskesmas, LPLPO |
| 6 | `lab1` | `lab_analyst` | Laboratorium |
| 7 | `kapus1` | `kapus` (+ `dokter`) | **Dasbor Kepala Puskesmas**, Laporan PMK 31/2019, Rekap Wilayah, e-Kinerja, Administrasi |
| 8 | `admin1` | `admin_puskesmas` | Semua menu Puskesmas + Pengaturan, Jadwal, Jejak Aktivitas |
| 9 | `dinkes1` | `dinkes_bidang` | Laporan agregat kabupaten (Rekap Wilayah kabupaten), tanpa data identitas pasien |

> **Catatan:** Data di mode demo (tanpa `DATABASE_URL`) **tersimpan di memori**, tidak di PostgreSQL. Dengan `DATABASE_URL` data tersimpan di database dan tidak kembali ke contoh. Tanpa `DATABASE_URL`, setiap kali aplikasi dijalankan ulang **semua data kembali ke data contoh bawaan**. Gunakan hanya data uji (nama berakhiran "Dummy"). **Jangan memasukkan data pasien asli.**

---

## 3. Skenario Uji Berurutan (Satu Pasien Umum: **Paulus Dummy**)

Ikuti urutannya **a → h**. Setiap langkah berisi **Aksi** (apa yang diklik/diisi) dan **Yang Harus Terlihat** (hasil yang diharapkan).

---

### a. Loket1 — Mendaftarkan Pasien ke Poli Umum

**Login:** `loket1` / `demo` → Pilih peran `loket_kasir` (jika diminta) → Masuk.

| No | Aksi | Yang Harus Terlihat |
|---|---|---|
| a1 | Klik menu **Antrean dan Loket** (sidebar kiri). | Halaman antrean: daftar poli, kotak cari NIK, tombol **Daftar Pasien Baru**. |
| a2 | Klik **Daftar Pasien Baru**. Isi: Nama `Paulus Dummy`, Jenis Kelamin `Laki-laki`, Tempat/Tgl Lahir, NIK (16 digit), Alamat, Desa (pilih dari daftar). Klik **Simpan**. | Pasien tersimpan. Otomatis bawa ke form pendaftaran poli. |
| a3 | Poli: **Poli Umum**. Penjamin: **Umum**. Klik **Daftarkan**. | Tiket antrean tampil dengan **nomor antrean** (mis. `U-001`). Status `Menunggu`. |

---

### b. Dokter1 — Memeriksa, Diagnosis, Order Lab, Tindakan, Resep

**Login (Incognito):** `dokter1` / `demo` → Pilih peran `dokter` → Masuk.

| No | Aksi | Yang Harus Terlihat |
|---|---|---|
| b1 | Klik menu **Kunjungan Rawat Jalan**. Cari `Paulus Dummy` / klik antrean `U-001`. Klik **Mulai Pemeriksaan**. | Layar pemeriksaan terbuka: 8 bagian (Details) yang bisa dibuka/tutup. |
| b2 | **Bagian 1 – Keluhan**: isi keluhan utama. **Bagian 2 – Tanda Vital**: isi TD, Nadi, Suhu, RR, SpO2, BB, TB. Klik **Simpan** (otomatis). | Data tersimpan; tanda vital di luar rentang normal berwarna merah/peringatan. |
| b3 | **Bagian 4 – Diagnosis**: klik **Cari diagnosis**, ketik `Diabetes` / `E11`. Pilih `E11 - Diabetes mellitus tipe 2`. Klik **Tambah**. | Diagnosis `E11` tampil di daftar diagnosis. Badge `Utama` pada yang pertama. |
| b4 | **Bagian 5 – Order Laboratorium**: klik **Order laboratorium**. Centang **Glukosa sewaktu** dan **Hemoglobin**. Klik **Tambah**. | Dua baris order lab tampil: `Glukosa sewaktu` & `Hemoglobin` status `Dipesan`. |
| b5 | **Bagian 6 – Tindakan**: klik **Tambah tindakan**. Isi nama tindakan (mis. `Konseling diabetes`). Klik **Tambah**. | Tindakan tampil di daftar. |
| b6 | **Bagian 7 – Resep**: klik **Tambah obat**. Pilih obat (mis. `Metformin 500 mg`). Isi **Dosis** (mis. `1 tablet`), **Jumlah** (mis. `30`), **Aturan pakai** (mis. `3x1`). Klik **Simpan baris**. | Resep tampil lengkap dengan Dosis, Jumlah, Aturan pakai. Total harga terhitung. |
| b7 | **Bagian 8 – Penutup**: klik **Selesaikan pemeriksaan**. Masukkan **PIN 246810**. Klik **Selesaikan**. | Muncul peringatan lunak (Soft Warning) *"Tetap selesaikan pemeriksaan"* — abaikan, klik **Tetap Selesaikan**. Lalu muncul tombol **Ke kasir**. |

---

### c. Lab1 — Mengisi Hasil & Validasi dengan PIN

**Login (Incognito baru):** `lab1` / `demo` → Pilih peran `lab_analyst` → Masuk.

| No | Aksi | Yang Harus Terlihat |
|---|---|---|
| c1 | Klik menu **Laboratorium**. Tab **Permintaan hari ini** terbuka. Cari `Paulus Dummy`. | Baris permintaan `Glukosa sewaktu` & `Hemoglobin` status `Dipesan`. |
| c2 | Klik **Isi hasil** pada baris `Glukosa sewaktu`. Isi nilai (mis. `140`). Klik **Simpan sementara**. Lakukan hal sama untuk `Hemoglobin` (mis. `13.5`). | Kolom **Hasil** terisi. Tombol **Simpan sementara** berubah jadi **Simpan dan validasi** (di fieldset bawah). |
| c3 | Scroll ke fieldset **Validasi dan kunci hasil**. Masukkan **PIN 246810**. Klik **Simpan dan validasi**. | Pesan sukses: **"Divalidasi oleh Lab Analis. Hasil terkunci dan sudah tampil di layar pemeriksa."** Status jadi `Divalidasi`. |

---

### d. Dokter1 — Melihat Hasil Lab & Menyelesaikan Pemeriksaan

**Kembali ke jendela dokter1** (atau login ulang `dokter1`).

| No | Aksi | Yang Harus Terlihat |
|---|---|---|
| d1 | Klik menu **Kunjungan Rawat Jalan** → pilih antrean `Paulus Dummy` (sudah `Selesai`/`Diperiksa`). | Layar pemeriksaan terbuka, **Bagian 5 – Order Laboratorium** menampilkan hasil: `Glukosa sewaktu: 140`, `Hemoglobin: 13.5` dengan label **Divalidasi**. |
| d2 | Klik **Selesaikan pemeriksaan** (jika belum). Masukkan **PIN 246810** → **Selesaikan**. | Pesan **"Ke kasir"** muncul. Pasien siap untuk kasir. |

---

### e. Apoteker1 — Menyerahkan Obat & Cetak Etiket

**Login (Incognito baru):** `apoteker1` / `demo` → Pilih peran `apoteker_unit` → Masuk.

| No | Aksi | Yang Harus Terlihat |
|---|---|---|
| e1 | Klik menu **Farmasi Puskesmas**. Tab **Resep hari ini** terbuka. Cari `Paulus Dummy`. | Resep `Metformin 500 mg` tampil, status `Belum diserahkan`. |
| e2 | Centang checkbox telaah pada baris resep. Isi **Nama penerima obat** (mis. `Paulus Dummy`). Klik **Serahkan obat**. | Status jadi `Diserahkan`. Tombol **Cetak etiket** muncul/aktif. |
| e3 | Klik **Cetak etiket**. | Dialog cetak browser terbuka (thermal/A4). Etiket berisi nama pasien, obat, dosis, jumlah, aturan pakai, QR verifikasi. |

---

### f. Loket1 (Kasir) — Usulan Tagihan, Terima Pembayaran, Batalkan Kuitansi

**Kembali ke jendela loket1** (atau login ulang `loket1`).

| No | Aksi | Yang Harus Terlihat |
|---|---|---|
| f1 | Klik menu **Antrean dan Loket** → tab/link **Kasir** (atau klik **Kasir** dari sidebar). | Halaman kasir: daftar pasien siap bayar. `Paulus Dummy` tampil. |
| f2 | Klik **Buka** pada baris `Paulus Dummy`. | Rincian tagihan terbuka: **Usulan otomatis** (pemeriksaan dasar sudah terisi). Total terhitung. |
| f3 | Klik **Masukkan N usulan ke rincian** (N = jumlah usulan). | Semua usulan pindah ke **Rincian tagihan**. Total ter-update. |
| f4 | (Opsional) Klik **Tambah tarif**, pilih tindakan tambahan, klik **Tambah**. | Baris tambahan masuk ke rincian, total bertambah. |
| f5 | Pilih **Metode: Tunai** (atau `QRIS simulasi`). Klik **Terima Rp…**. | Kuitansi tercetak: nomor `KW/<KODE_PUSKESMAS>/<TAHUN>/<BULAN>/<URUT>`. Tombol **Cetak kuitansi** aktif. |
| f6 | Klik **Detail** pada kuitansi tadi → klik **Batalkan kuitansi**. Isi **Alasan** (10–200 karakter, mis. `Salah input nominal`). Centang checkbox konfirmasi. Klik **Konfirmasi pembatalan kuitansi**. | Kuitansi bermasalah dipindah ke **Riwayat kuitansi dibatalkan**. Nomor kuitansi tetap tercatat (tidak terpakai lagi). |

---

### g. Kapus1 — Dasbor, Laporan PMK 31/2019 (F10, F11, F13, F14), Rekap Wilayah, Laporan Klaster

**Login (Incognito baru):** `kapus1` / `demo` → Pilih peran `kapus` → Masuk.

| No | Aksi | Yang Harus Terlihat |
|---|---|---|
| g1 | **Dasbor Kepala Puskesmas** (menu pertama di sidebar). | 4 kartu statistik: **Kunjungan hari ini** (Umum/BPJS), **Menunggu / Diperiksa** + **Selesai**, **Kunjungan bulan ini** + **Pemeriksaan selesai**, **Retribusi hari ini** (kuitansi sah). Di bawah: **Kunjungan hari ini per poli** (tabel Poli/Total/Menunggu/Diperiksa/Selesai), **5 Penyakit Terbanyak Bulan Ini** (dari F11, tanpa blok Z) + tombol **Buka Formulir 14**, **Peringatan stok obat** (chip Kedaluwarsa / ED ≤30h / Stok menipis / Stok cukup). |
| g2 | Klik menu **Laporan dan PWS** → Tab **PMK 31/2019**. | Daftar formulir: **Formulir 10**, **Formulir 11**, **Formulir 13**, **Formulir 14** (bisa dibuka), **Formulir 16 LPLPO** (via menu Farmasi), sisanya bertanda `rencana`. |
| g3 | Klik **Buka** pada **Formulir 10**. Pilih **Bulan** (dropdown, default bulan lalu). Klik **Tampilkan**. | Tabel kegiatan: Kolom **Versi**, **Bagian**, **No**, **Kegiatan**, **Satuan**, **Kolom** (Judul/Jumlah/Baru_Lama), **Sumber** (kunci hitung: `lab:<kelompok>`, `tindakan:<kode>`, atau `isian`). Baris `isian` bisa diedit. Tombol **Simpan isian Puskesmas** (untuk Kapus/Admin/PJ Klaster). Tombol **Unduh Excel (.xlsx)**. |
| g4 | Klik **Buka** pada **Formulir 11**. Pilih **Bulan**, **Lingkup** (`Seluruh <Puskesmas>` / `Desa …` / `Pasien luar wilayah kerja`). Centang **Sembunyikan baris nol (hanya di layar)** jika mau. Klik **Tampilkan**. | Tabel: **No.**, **Jenis penyakit**, **ICD-10**, **Kasus Baru** (L/P/JML 10 kelompok umur), **Kasus Lama** (L/P/JML 10 kelompok umur). Baris JUMLAH di bawah. Checkbox **Sembunyikan baris nol** hanya mempengaruhi tampilan (Excel selalu lengkap — Zero Reporting). Tombol **Unduh Excel (.xlsx)**. |
| g5 | Klik **Buka** pada **Formulir 13**. (Sama seperti F11, tapi hanya diagnosis **Gigi & Mulut K00–K14** + kategori `LAINNYA`). | Tampilan identik F11, daftar 13 penyakit gigi/mulut, kelompok umur 0–4, 5–6, 7–11, 12, 13–14, 15–18, 19–34, 35–44, 45–64, >64 th. |
| g6 | Klik **Buka** pada **Formulir 14**. Pilih **Bulan**, **Lingkup**. Klik **Tampilkan**. | Tabel peringkat: **No**, **Kode**, **Jenis penyakit**, **Baru**, **Lama**, **Total**, **%** (10 besar, tanpa blok Z). Tombol **Unduh Excel (.xlsx)**. |
| g7 | Klik **Rekap wilayah (per desa / per Puskesmas)** (link di tab PMK atau sidebar). Pilih **Bulan**. Klik **Tampilkan**. | Tabel: **Nama Desa/Kelurahan**, **Kunjungan**, **Pemeriksaan Selesai**, **Kasus Baru**, **Kasus Lama**, **Dirujuk**. Baris **JUMLAH**. Klik nama desa → membuka **Formulir 11** lingkup desa tersebut. |
| g8 | Klik Tab **Klaster**. | Semua laporan Klaster 1–4 bertanda **rencana** (belum ada layar prototipe). |

---

### h. Dinkes1 — Rekap Kabupaten per Puskesmas

**Login (Incognito baru):** `dinkes1` / `demo` → Pilih peran `dinkes_bidang` → Masuk.

| No | Aksi | Yang Harus Terlihat |
|---|---|---|
| h1 | Klik menu **Laporan dan PWS** → **Rekap wilayah (per desa / per Puskesmas)**. | Halaman Rekap Wilayah. Karena peran `dinkes_bidang` punya izin `laporan.kabupaten`, dropdown **Lingkup** menampilkan **Kabupaten Kapuas (semua Puskesmas)**. |
| h2 | Pilih **Bulan**. Pada **Lingkup**, pilih **Kabupaten Kapuas (semua Puskesmas)**. Klik **Tampilkan**. | Tabel: **Nama Puskesmas**, **Kunjungan**, **Pemeriksaan Selesai**, **Kasus Baru**, **Kasus Lama**, **Dirujuk**. Baris **JUMLAH** (total kabupaten). **Tanpa identitas pasien** (NIK, nama, alamat, diagnosis sensitif tidak tampil). |
| h3 | Klik nama salah satu Puskesmas. | Membuka **Formulir 11** lingkup Puskesmas tersebut (agregat, tanpa identitas pasien). |


---

### i. Kapus1 — Uji laporan PMK 31/2019

Bagian ini melengkapi langkah g di atas. Daftar formulir dan alamatnya mengikuti `data/laporan/katalog.csv`; bila tabel di g2 atau g8 berbeda dengan bagian ini, pakai bagian ini.

**Langkah:**

1. **Login:** `kapus1` / `demo` → peran `kapus`. Pilih **Laporan dan PWS** di sidebar (alamat langsung: `http://127.0.0.1:8080/rme/laporan/pmk`).
2. Pastikan tab **Laporan PMK 31/2019** terpilih (tab lainnya: **Dasbor**, **Laporan Klaster**, **Data sarana**). Di bagian atas ada kotak **Tutup buku** untuk bulan lalu dan tabel formulir per subtema.
3. Buka tiap formulir berstatus **Buka** (tabel di bawah). Formulir 12, 18, dan 19 bertanda **Direncanakan** dan tidak punya layar; Formulir 16 (LPLPO) bertanda **Di menu Apotek**, dibuka dari akun `apoteker1`.
4. Untuk formulir isian (1, 2, 3, 4, 6, 7, 8, 9, 17, 20): klik judul bagian agar terbuka, ketik angka, tekan **Simpan isian Puskesmas** di bawah. Muncul pesan **Isian Puskesmas tersimpan.** Muat ulang halaman: angka yang tadi diisi harus tetap ada. Kolom abu-abu (rumus) dan baris **Otomatis** tidak bisa diketik. Isian hanya bisa diubah selama periodenya belum ditutup buku: formulir bulanan membuka **bulan lalu** lebih dulu, jadi setelah tanggal 5 pilih **Bulan** berjalan dari daftar (daftar bulan hanya memuat 3 bulan terakhir).

| Formulir | Alamat | Apa yang dicek |
|---|---|---|
| Formulir 1 Data Dasar | `/rme/laporan/formulir-1` | Formulir **tahunan** (pilihan **Tahun**). Baris bertanda **Otomatis** terisi: nama, kode, alamat, kecamatan, kabupaten, provinsi, koordinat, kategori wilayah, kemampuan, jumlah desa, jumlah Pustu/Poskesdes/Polindes/SD/SLTP/SLTA. Bagian **III.B** disusun per klaster (Klaster 1 Manajemen, Klaster 2 Ibu dan Anak, Klaster 3 Dewasa dan Lanjut Usia, Klaster 4 Penanggulangan Penyakit Menular dan Kesehatan Lingkungan, Lintas Klaster), bukan UKM Esensial/UKM Pengembangan/UKP. Baris **Menyusul** (bagian F pegawai, G peralatan, serta isian teks dan tanggal) tidak bisa diisi. Jumlah penduduk **–** untuk tahun 2026 (lihat paragraf di bawah tabel). |
| Formulir 2, 3, 20 | `/rme/laporan/formulir-2`, `/rme/laporan/formulir-3`, `/rme/laporan/formulir-20` | Isi angka → **Simpan isian Puskesmas** → muat ulang: angka tetap. Formulir 2 dan 3 bulanan (pilihan **Bulan**), Formulir 20 tahunan (pilihan **Tahun**). Pada Formulir 20, kolom rumus (mis. Total, Persentase) terhitung sendiri dan berwarna abu-abu. Tombol **?** di samping baris membuka definisi operasional. Formulir 2 dan 20 memuat tabel per sarana (Posyandu, Poskesdes dan Polindes, sekolah) dari master sarana. |
| Formulir 4, 6, 7, 8, 9 | `/rme/laporan/formulir-4`, `-6`, `-7`, `-8`, `-9` | Formulir isian bulanan; cara uji sama dengan Formulir 2. |
| Formulir 17 | `/rme/laporan/formulir-17` | Formulir isian **mingguan** (pilihan **Minggu**); cara uji sama. |
| Formulir 5 Imunisasi | `/rme/laporan/formulir-5` | Hasil imunisasi dihitung dari Kunjungan Sehat yang selesai, per desa wilayah kerja. Kolom sasaran bernilai **–** untuk tahun 2026 dan baru terisi untuk bulan di tahun 2027 sampai 2030 (tabel sasaran KMK 920/2025); sasaran Baduta tetap **–** karena KMK tidak memuat kelompok itu. Ada tombol **Unduh Excel (.xlsx)**. |
| Formulir 10 | `/rme/laporan/formulir-10` | Baris bertanda **Isian Puskesmas** bisa diketik (kapus1) lalu **Simpan isian Puskesmas**. Klik tanda **?** di samping baris untuk definisi operasional (Tabel 10 PMK 31/2019). Baris otomatis tetap ditulis 0 di Excel (**Unduh Excel (.xlsx)**). |
| Formulir 11 | `/rme/laporan/formulir-11` | Pilih **Bulan** dan **Lingkup**, klik **Tampilkan**. Kasus baru dan lama per kelompok umur. Kotak **Sembunyikan baris nol (hanya di layar)** tidak memengaruhi Excel. |
| Formulir 13 | `/rme/laporan/formulir-13` | Seperti Formulir 11, tetapi **hanya kunjungan Poli Gigi** dengan diagnosis gigi dan mulut; diagnosis yang sama dari poli lain tidak ikut. |
| Formulir 14 | `/rme/laporan/formulir-14` | Peringkat sepuluh penyakit terbanyak (kolom No, Kode, Jenis penyakit, Baru, Lama, Total, %), diambil dari Formulir 11. |
| Formulir 15 | `/rme/laporan/formulir-15` | Data kematian per orang dari cara keluar **Meninggal**. `kapus1` melihat NIK, nama, dan alamat lengkap karena peran `kapus` memegang izin identitas; `admin1` dan `dinkes1` (lingkup kabupaten) melihat identitas tersamar. |
| Tutup buku | `/rme/laporan/pmk` (kotak **Tutup buku**) | Tanggal 1 sampai 5, `kapus1` melihat tombol **Sahkan laporan <bulan lalu>**; setelah disahkan statusnya **Disahkan** dan isian bulan itu tidak bisa diubah. Lewat tanggal 5 pukul 23.59 WIB statusnya **Dikunci sistem** tanpa tombol sahkan. Peran lain (mis. `admin1`) tidak melihat tombol sahkan. Dinkes melihat status per Puskesmas di Rekap wilayah. |

5. Login `dinkes1` / `demo` dan buka Formulir 1 atau 2, pilih **Lingkup** **Kabupaten Kapuas (semua Puskesmas)**. Baris **Otomatis** tampil **–** (berlaku untuk satu Puskesmas), dan tidak ada kolom yang bisa diketik karena `dinkes1` tidak punya izin mengisi.

**Tahun tanpa data:** data sasaran dan penduduk (`sasaran-desa.csv`, `penduduk-desa.csv`) hanya ada untuk tahun 2027 sampai 2030. Pada laporan tahun atau bulan sebelumnya, kolom sasaran dan baris jumlah penduduk tampil **–**. Itu bukan galat: artinya datanya belum ada.

---

## 4. Catatan Penting

- **Mode Demo = In-Memory**: `DATABASE_URL` kosong → data hidup di RAM. **Restart aplikasi = data kembali ke bawaan** (pasien contoh, antrean contoh, stok contoh, laporan contoh).
- **Semua Data Dummy**: Nama pasien uji **wajib berakhiran "Dummy"**. Jangan gunakan NIK/nama pasien asli.
- **PIN Seragam**: Semua tanda tangan (dokter, lab, kasir) pakai **`246810`**.
- **Akun Kedua = Incognito**: Biar sesi tidak bentrok, pakai **Jendela Incognito / InPrivate** per akun.
- **Captcha & Blokir**: Salah sandi 3× → muncul **Captcha SVG lokal** (bukan reCAPTCHA). 5× gagal → diblokir 15–30 menit.
- **Sesi 30 Menit**: Di menit ke-28 muncul peringatan **"Sesi akan berakhir"** dengan tombol **Tetap masuk**.
- **Tidak Ada Fitur yang Diarang**: Hanya menu & tombol yang tercantum di atas yang tersedia (prototipe). Item bermerek "rencana" di sidebar **tidak punya layar**.
- **Zero Reporting**: Semua ekspor Excel (F10, F11, F13, F14) **selalu memuat baris nol**. Checkbox "Sembunyikan baris nol" **hanya di layar**.
- **Blok Z Dikecualikan**: Formulir 11, 13, 14 **tidak menghitung diagnosis ICD-10 Z00–Z99** (kunjungan sehat: imunisasi, ANC normal, KB, CKG).
- **Hanya Kunjungan Selesai**: Laporan hanya menghitung kunjungan yang sudah **ditandatangani (Selesai)**. Draft/tertunda tidak masuk hitungan.
- **Jendela Bulan**: Dropdown Bulan hanya menampilkan **3 bulan terakhir** (data memori 90 hari). Bulan default = **bulan lalu**.

---

## 5. Referensi Cepat: Nama Menu & Tombol (Persis dari Kode)

| Area | Teks Persis di UI |
|---|---|
| Sidebar RME | **Dasbor Kepala Puskesmas**, **Antrean dan Loket**, **Master Pasien**, **Kunjungan Rawat Jalan**, **UGD, PONED & IGD**, **Program per Klaster ILP**, **Farmasi Puskesmas**, **Laboratorium**, **Laporan dan PWS**, **e-Kinerja Mandiri**, **Administrasi Puskesmas** |
| Loket | **Daftar Pasien Baru**, **Daftarkan ke Poli Umum**, **Penjamin: Umum**, **Buka** (kasir), **Masukkan N usulan ke rincian**, **Tambah tarif**, **Terima Rp…**, **Batalkan kuitansi**, **Konfirmasi pembatalan kuitansi** |
| Poli (8 Bagian) | **Keluhan**, **Tanda Vital**, **Temuan Fisik**, **Diagnosis**, **Cari diagnosis**, **Order laboratorium**, **Tambah tindakan**, **Tambah obat**, **Simpan baris**, **Selesaikan pemeriksaan**, **Tetap Selesaikan**, **Ke kasir** |
| Lab | **Permintaan hari ini**, **Isi hasil**, **Simpan sementara**, **Validasi dan kunci hasil**, **Simpan dan validasi**, **Divalidasi oleh … Hasil terkunci dan sudah tampil di layar pemeriksa** |
| Farmasi | **Resep hari ini**, **Nama penerima obat**, **Serahkan obat**, **Cetak etiket** |
| Laporan PMK | **Formulir 10**, **Formulir 11**, **Formulir 13**, **Formulir 14**, **Formulir 16 LPLPO**, **Bulan**, **Lingkup**, **Tampilkan**, **Sembunyikan baris nol (hanya di layar)**, **Simpan isian Puskesmas**, **Unduh Excel (.xlsx)** |
| Rekap Wilayah | **Rekap wilayah (per desa / per Puskesmas)**, **Kabupaten Kapuas (semua Puskesmas)**, **JUMLAH** |
| Login | **Masuk Petugas ▾** (pojok kanan atas), sandi **demo**, PIN **246810** |

---

*Dokumen ini sinkron dengan prototipe branch `gazali-arch-silver-enigma` (commit terkini). Jika menemukan perbedaan, catat di sini beserta nama layar dan jam.*
