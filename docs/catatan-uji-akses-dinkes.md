# Catatan uji akses lintas peran A-Dinkes

Berkas tes: `cmd/server/dinkes_akses_lintas_test.go`. Jalankan dengan:

```
export PATH=/projects/sandbox/.go126/go/bin:$PATH GOTOOLCHAIN=local
go test -race -run 'DinkesAksesLintas' ./cmd/server/
```

Tes ini penjaga regresi dari audit keamanan. Tidak ada kode non-tes yang diubah.

## Daftar kasus

| Tes | Yang dijaga |
|---|---|
| `TestDinkesAksesLintasDaftarRute` | Pola rute dibaca dari `internal/modules/dinkes/handlers.go` (fungsi `Routes`) dengan `go/parser`, lalu dibandingkan dengan daftar tetap `ruteDinkesTetap`. Tes ini hanya membaca `Routes` di `handlers.go`; rute `/dinkes` yang didaftarkan di tempat lain tidak terdeteksi. Rute baru atau rute yang hilang membuat tes gagal. Pola yang tidak dapat dievaluasi juga membuat tes gagal. |
| `TestDinkesAksesLintasMatriks` | Untuk setiap rute `/dinkes` (GET dan POST): tanpa sesi 303 ke `/login/dinkes`; kapus1, admin1, dokter1, perawat1, loket1, apoteker1, lab1, pustu1, gfk1, labkesda1, kader1 mendapat 403; dinkes1 (perencanaan), dinkes2 (kepegawaian), admindinkes1 (admin) mendapat 200 pada GET. Rute ber-`{id}` memakai id yang tidak ada dan harus 404/400/422. |
| `TestDinkesAksesLintasTanpaDataPasien` | Data contoh dibuat dulu (kunjungan rumah, kematian, persalinan dengan bayi). Kontrol positif untuk kapus1, sebelum akun Dinkes diperiksa: Formulir 15 (HTML dan sel `.xlsx`) memuat "Paulus Dummy" dan NIK 16 digit utuh; Formulir 19 (HTML dan sel `.xlsx`) memuat "Zainuddin Rahmadani", "Dewi Lestari Dummy", dan "Budi Contoh Wibowo" (Formulir 19 tidak punya kolom NIK, hanya NKK, jadi NIK dikontrol di Formulir 15 saja); kunjungan-rumah memuat baris dengan nama contoh, lengkap ("Ahmad Fauzi Dummy") atau berawalan "Ahm", sehingga kontrol tetap berlaku bila PR penyamaran sudah masuk. Untuk tiga akun dinkes_bidang: semua GET `/dinkes/*`, Formulir 15 dan 19 (HTML dan `.xlsx`, dengan dan tanpa `lingkup=kab`), kunjungan-rumah, kualitas-data, pws, dan wilayah (`lingkup=kab`) tidak memuat NIK 16 digit utuh (`\b\d{16}\b`) dan tidak memuat nama lengkap pasien contoh. Isi `.xlsx` dibaca sel demi sel dengan excelize. |
| `TestDinkesAksesLintasKlaim` | `/rme/klaim` dan `/rme/klaim/cetak` (semua jenis di `klaimjkn.DaftarJenis`) 403 untuk dinkes_bidang. Tabel klaim yang dilihat Kapus tidak memuat kolom atau kode diagnosis. |
| `TestDinkesAksesLintasHanyaBaca` | POST ke `/rme/laporan/sahkan`, `/rme/laporan/formulir-17`, `/rme/laporan/formulir-10/isian` oleh dinkes_bidang mendapat 403. |
| `TestDinkesAksesLintasHeaderDanAudit` | Semua GET `/dinkes/*` dan ekspor `.xlsx` F11 dan F19 berheader `Cache-Control: no-store`. Ekspor `.xlsx` F11 dan F19 oleh dinkes1 menambah tepat satu entri `EXPORT_DATA` di `/rme/admin/jejak`. |
| `TestDinkesAksesLintasParameterNakal` | `bulan`, `minggu`, `kec`, `tema`, `dasar`, `penyakit`, `jenis`, `kunci`, `kategori`, `ok`, `lingkup` berisi `<script>`, `../../etc/passwd`, 10 KB `a`, dan nilai tak dikenal: tidak 5xx dan `<script>` tidak dipantulkan mentah. Id brankas `..%2F`, jalur lintas, skrip, dan 10 KB (GET unduh dan POST batal) juga diuji. Parameter nakal di atas diuji lewat GET. Untuk POST, hanya dua rute yang diuji oleh admindinkes1 (bidang admin): `/dinkes/tutup-buku/buka` dan `/dinkes/tutup-buku/tutup-kembali` dengan `unit`, `hari`, dan `alasan` nakal (tidak 5xx, `<script>` tidak dipantulkan), ditambah POST batal brankas. POST lain dengan parameter nakal (`/dinkes/brankas`, `/dinkes/konfigurasi`, `/dinkes/sistem/uji-restore`) tidak diuji. |

## Kasus yang ditandai lewati

`/rme/laporan/kunjungan-rumah` untuk dinkes_bidang menampilkan nama lengkap pasien ("Ahmad Fauzi Dummy") di kolom Sasaran. Hanya temuan nama lengkap pasien contoh di rute ini yang di-`t.Skip` (pesan "menunggu PR penyamaran kunjungan rumah #264"). NIK 16 digit di rute ini, dan temuan apa pun di rute lain, tetap `t.Errorf`. Setelah PR penyamaran digabung, hapus cabang `t.Skipf` pada `TestDinkesAksesLintasTanpaDataPasien` agar tes menjadi penjaga penuh.

## Yang tidak terjangkau tes

- **TOTP/2FA**: alur kode TOTP butuh penyimpanan PostgreSQL. `testServer` memakai akun dan jejak di memori, jadi hanya masuk dengan kata sandi yang diuji.
- **Cookie `Secure`**: butuh HTTPS. `httptest.NewServer` memakai HTTP, jadi atribut `Secure`, HSTS, dan perilaku di balik proksi TLS tidak diuji.
- **Baris klaim**: data contoh tidak membentuk baris klaim JKN non-kapitasi (ANC, KB, nifas). Pemeriksaan "tanpa kolom diagnosis" mencakup struktur tabel dan teks tabel, bukan isi baris yang terisi.
- **Brankas dengan penyimpan berkas**: unggah dan unduh dokumen sungguhan tidak diuji. Hanya penolakan id nakal.
- **Penyimpanan PostgreSQL** untuk jejak dan akun: perilaku di memori saja.
- **Akun nyata berbasis penugasan fasilitas**: hanya akun contoh yang dipakai.
