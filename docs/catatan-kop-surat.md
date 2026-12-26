# Catatan Kop Surat Puskesmas

Keputusan Zali (pemilik): kop surat yang dikeluarkan Puskesmas ke instansi non rumah sakit diatur oleh Admin Puskesmas masing-masing lewat pengaturan Puskesmas, dengan pilihan model kop yang baku. Dinkes tidak mengatur formatnya. Surat Rujukan ke RS tidak diubah (nanti mengikuti format BPJS lewat bridging).

Sesuai AGENTS bagian 5: satu template per jenis surat. Kop adalah data konteks per faskes, bukan template bebas.

## Surat yang memakai kop ini

Keterangan sehat, keterangan lahir, hasil laboratorium, resume medis, surat keterangan sakit, kuitansi. Tidak memakai: Surat Rujukan (`surat_rujukan.typ` tidak diubah) dan SBBK (dokumen GFK).

## Model

| Kode | Nama | Isi |
|---|---|---|
| `pemerintah` | Pemerintah | Logo kiri, teks pemerintah, dinas, nama UPT, alamat, kontak, kode di tengah, logo kanan (opsional). Garis ganda. |
| `puskesmas` | Puskesmas | Logo kiri, nama Puskesmas besar, alamat, kontak, kode. Tanpa baris pemerintah dan dinas. |
| `sederhana` | Sederhana (bawaan) | Hanya teks: nama, alamat, kontak, kode. Sama dengan perilaku sebelum ada pengaturan. |
| `dua_logo` | Dua logo di tengah | Dua logo berdampingan di tengah atas, lalu teks pemerintah, dinas, dan nama. Garis ganda. |

Semua dicetak hitam di atas putih. Logo berwarna menjadi abu-abu pada printer hitam-putih.

## Cara admin mengatur

Administrasi Puskesmas, submenu **Kop surat** (`/rme/admin/kop`), peran `admin_puskesmas`.

1. Pilih model pada kartu pratinjau (HTML sederhana yang meniru tiap model; berubah langsung saat isian diketik).
2. Isi teks: baris pemerintah dan dinas (bawaan "PEMERINTAH KABUPATEN KAPUAS" / "DINAS KESEHATAN"), nama tampil (bawaan dari `data/wilayah/puskesmas.csv`), alamat (bawaan CSV), telepon, email, situs web. Telepon, email, situs, pemerintah, dan dinas boleh kosong; yang kosong tidak dicetak. Kode Puskesmas dapat ditampilkan atau disembunyikan.
3. Pilih logo kiri dan kanan: lambang Kabupaten Kapuas, logo Puskesmas (bawaan), logo unggahan, atau tanpa logo. Model Sederhana tidak memakai logo; model Puskesmas hanya logo kiri.
4. Simpan. Galat ditampilkan per kolom dalam bahasa Indonesia dan isian tidak hilang (berkas logo perlu dipilih ulang).

Tanpa pengaturan, semua surat memakai model Sederhana dari data CSV.

## Batas isian

| Isian | Batas (rune) | Aturan |
|---|---|---|
| Pemerintah, dinas | 60 | satu baris |
| Nama tampil | 80, wajib | satu baris |
| Alamat | 200 | satu baris |
| Telepon | 30 | angka, spasi, `+ - ( )`, sedikitnya satu angka |
| Email | 80 | format sederhana (satu `@`, domain bertitik, ASCII, tanpa spasi) |
| Situs web | 80 | ASCII tanpa spasi, memuat titik; dicetak sebagai teks, bukan tautan |

Karakter kontrol (termasuk baris baru) ditolak.

## Unggah logo

- Hanya PNG atau JPEG, dikenali dari magic bytes (nama berkas dan tipe kiriman tidak dipercaya). SVG, GIF, dan lainnya ditolak.
- Paling besar 1 MB; lebar dan tinggi 32 sampai 1024 piksel. Di atas batas ditolak, tidak dikecilkan (mengecilkan tanpa pustaka tambahan butuh hitung pecahan, dilarang di proyek ini).
- Ukuran dibaca dari header (`image.DecodeConfig`) sebelum piksel didekode, lalu gambar didekode dengan `image/png` atau `image/jpeg` dan dikodekan ulang ke PNG. EXIF, GPS, teks, profil warna, dan data tambahan di belakang gambar tidak ikut tersimpan (AGENTS 7.4). Hasil di atas 1 MB ditolak.
- Disimpan di database (`bytea`) per Puskesmas, bukan di `static/`. Dikirim ke Typst sebagai berkas sementara di direktori kerja (`kop-kiri.png`, `kop-kanan.png`), yang dihapus setelah cetak.
- Satu logo unggahan per Puskesmas; boleh dipakai di kiri, kanan, atau keduanya.

## Penyimpanan dan riwayat

Tabel `kop_surat` (migrasi 00063) append-only: tiap simpan menambah baris versi berikutnya (`UNIQUE (facility_id, versi)`), database menolak UPDATE, DELETE, dan TRUNCATE. Versi tertinggi berlaku. Setiap baris mencatat waktu dan nama pengubah. Logo disalin ke tiap versi (paling banyak 1 MB per versi, sekitar 26 Puskesmas, jarang berubah). Tanpa database (staging) kop disimpan di memori. Jejak aktivitas mencatat `UPDATE kop surat` dengan target ID Puskesmas, tanpa isi kop.

## Cara kerja di Typst

- `templates/typst/pustaka/kop.typ` memuat satu fungsi `kop(d.kop)` yang dipakai keenam template (`#import "kop.typ": kop`). Template tetap satu per jenis surat.
- Mesin Typst (`internal/platform/typst`) menyalin `templates/typst/pustaka/*.typ` datar ke direktori kerja, jadi `import` tidak membuka jalur di luar direktori itu. Lampiran berakhiran `.typ` ditolak agar data tidak dapat menimpa pustaka.
- Isi kop masuk lewat `data.json` (kunci `kop`) sebagai string biasa, dibaca Typst sebagai data, bukan markup. Tidak ada teks pengguna yang disisipkan ke sumber template.
- Data surat menyematkan `KopSurat` (`internal/modules/dokumen/kop.go`). `kirimPDF` mengisinya dari konfigurasi Puskesmas sesi dan menambah logo ke lampiran. Surat Rujukan dan SBBK tidak menyematkannya, sehingga data dan templatnya tidak berubah.

## Izin

- Mengubah: `admin_puskesmas` saja (`IzinKopSurat`), hanya untuk Puskesmas sesi. Jalur dengan ID Puskesmas lain dijawab 404.
- Melihat: `admin_puskesmas` dan `kapus` (formulir nonaktif untuk Kapus). Peran lain 403.

## Pengujian

Tes baru: `internal/modules/kop` (validasi, unggah logo, penyimpanan berversi), `internal/modules/dokumen/kop_test.go` (kop masuk data keenam surat, bawaan, surat rujukan tidak berubah, teks bukan markup, kompilasi Typst nyata bila ada), `cmd/server/kop_surat_test.go` (izin, validasi, unggah, jejak, kop pada resume, surat sakit, dan kuitansi). Kompilasi Typst nyata dilewati bila `typst` tidak ada di PATH.

## Butir keputusan Zali

1. **Kapus boleh mengubah?** Usulan: tidak, hanya Admin Puskesmas; Kapus melihat. Ubah dengan menambah `IzinKopSurat` ke peran `kapus`.
2. **Surat yang sudah terbit dicetak ulang dengan kop lama atau baru?** Saat ini kop baru (kop berlaku saat cetak), seperti surat sakit yang nomornya tetap tetapi dicetak ulang. Bila harus kop saat terbit, tabel sudah berversi; perlu menyimpan versi kop pada surat saat terbit.
3. **Logo bawaan berwarna.** Pada printer hitam-putih tercetak abu-abu. Perlu versi hitam-putih bila hasilnya kurang tajam.
4. **Teks "UPT Puskesmas ..."** nama tampil bawaan dari CSV (mis. "Puskesmas Palingkau"). Admin menambah "UPT" sendiri; atau Dinkes menetapkan awalan seragam.
5. **Satu logo unggahan per Puskesmas**, bukan dua. Cukup, atau perlu logo kiri dan kanan berbeda?
6. **Surat Rujukan** tetap tanpa kop yang dapat diatur sampai format BPJS lewat bridging ditetapkan.

## Perbaikan terkait

`DataSakit` sekarang mengisi `diagnosa` dengan `[]` (bukan `null`). Template `surat_sakit.typ` memanggil `d.diagnosa.len()`; dengan `null`, Typst nyata gagal mengompilasi surat tanpa diagnosis (kasus bawaan). Ketahuan saat kompilasi nyata dicoba.

## Catatan setelah tinjauan independen
- Teks kop yang bukan UTF-8 sah, atau memuat karakter arah teks/lebar-nol (U+200B–200F, U+202A–202E, U+2066–2069, U+FEFF), ditolak dengan galat per kolom.
- Asumsi satu proses server: nomor versi kop dibaca dari memori. Dengan lebih dari satu proses, simpan bisa bentrok dan perlu membaca versi dari database.
- Pesan "batas 1 MB" juga berlaku untuk hasil encode ulang ke PNG: JPEG kecil bisa menjadi PNG di atas 1 MB dan ditolak.
- Butir keputusan tambahan: setiap simpan menyalin logo (sampai 1 MB) ke baris versi baru dan tabel tidak bisa dipangkas; bila perlu, logo dipisah ke tabel sendiri.
