# Prototipe Portal Publik SIKDA-RME Kab. Kapuas

Irisan Fase 0: halaman depan publik, peta wilayah 2 tingkat, profil Puskesmas, layar masuk
*split-screen*, dan Cek QR (contoh). **Semua data adalah dummy.** Tidak ada database, sesi,
atau autentikasi sungguhan.

## Menjalankan
Butuh Go 1.23 atau lebih baru (https://go.dev/dl/).

```
go run ./cmd/server
```

Buka http://127.0.0.1:8080. Pengaturan lewat variabel lingkungan:
`APP_ADDR` (bawaan `127.0.0.1:8080`), `APP_ENV` (bawaan `staging`),
`ALLOW_PUBLIC_INDEXING` (bawaan `false`), `FRAGMENT_TIMEOUT_MS` (bawaan `8000`).

Layar masuk: pengguna `demo`, kata sandi `demo` (simulasi). Lima kali gagal memblokir
alamat IP selama 15 menit (dalam memori).

## Yang bisa dicoba
- **Rencana Isi Aplikasi** (`/rencana`, juga tombol di header): sidebar menu ciut (jalur ikon 64 px, status tersimpan) dan kartu modul per ruang kerja, lengkap dengan chip fase menurut PRD. Setelah "masuk" demo, halaman yang sama dibuka sebagai `/demo/{portal}`.
- Klik kecamatan pada peta, lalu klik titik Puskesmas atau tombol *Lihat profil* (drawer kanan).
- Pengalih tema Terang / Campuran / Gelap (tersimpan di `localStorage`).
- Dock portal petugas di bawah halaman dan menu *Masuk Petugas*.
- Skeleton dan batas waktu: pada footer (lingkungan uji) pilih *Uji coba sinyal*
  "Lambat" atau "Sangat lambat", lalu klik kecamatan.
- Cek QR: kode contoh `DEMO-123456`.
- Lapisan Pulau Kalimantan dimuat hanya saat pertama kali diperlukan (hemat kuota); respons teks dikompres gzip.

## Peta
Peta dibuat dari GeoJSON batas wilayah (`data/wilayah/`), bukan dari `static/maps/*.svg`.
Kabupaten Kapuas ditonjolkan (teal); kabupaten sekitarnya berwarna netral. Gulir pada peta
(atau tombol + dan −) untuk memperluas cakupan: Kabupaten Kapuas, lalu Provinsi Kalimantan Tengah,
lalu Pulau Kalimantan (5 provinsi Indonesia; bagian Malaysia/Brunei belum ada datanya dan pulau lain tampil redup sebagai latar). Peta kecamatan (tingkat 2) tetap hanya memperlihatkan kecamatan terpilih.

Berkas dihasilkan dari GeoJSON provinsi di repositori `rme-kapuas-referensi`:

```
go run ./cmd/geoprep -kec "<KECAMATAN.geojson>" -desa "<KEL_DESA.geojson>" -out data/wilayah
go run ./cmd/geoprep -kec ... -desa ... -out data/wilayah -pulau "<prov1.geojson>,<prov2.geojson>" -latar "<indonesia.json>"
```

Opsi `-pulau` menerima satu atau beberapa GeoJSON (dipisah koma) berisi Polygon/MultiPolygon. Opsi `-latar` menambahkan wilayah
lain (provinsi bernama KALIMANTAN dibuang) sebagai latar redup. Perintah yang dipakai sekarang ada di riwayat PR
(berkas dari `rme-kapuas-referensi/master-data/wilayah/`).

## Wilayah kerja Puskesmas
`data/wilayah/wilayah-kerja.csv` memetakan 231 desa/kelurahan ke 26 Puskesmas. Sumbernya sheet "Penduduk 2027"
pada `Target Penduduk Pusdatin 2027-2030.xlsx` (repositori referensi, dasar KMK 920/2025), lalu dicocokkan ke
kode desa GeoJSON. Hasil: 209 cocok persis atau tanpa kode, 10 cocok karena beda ejaan, 2 manual, dan 2 desa
non-definitif Dadahup (Sri Mulya/F2 dan Sumber Makmur/F5, penduduk 0) dilewati. Kolom `pencocokan` mencatat caranya.
Beda ejaan yang perlu dibakukan: Bandar Raya/Bandaraya, Sakalagun/Saka Lagon, Talekung Punai/Punei,
Menteng Raya/Menteng Karya, Penda Ketapi/Katapi, Lungku/Lungkuh Layang, Sei Hanyu/Hanyo, Tumbang Puruh/Puroh,
Baronang/Barunang II, Tumbang Bokoi/Bukoi, Sungai Teras/Sei Teras, Teluk Batu/Bukit Batu.
`Laporan Lansia` (sheet PILIH DESA) memuat pemetaan serupa dan dapat dipakai sebagai pembanding.

Titik Puskesmas di peta ditentukan dari wilayah kerjanya: desa bernama sama bila ada, jika tidak desa terdekat
dengan pusat wilayah kerja. Ini penanda indikatif, bukan koordinat resmi.

## Data contoh dan keterbatasan
- Lokasi Puskesmas hanya penanda indikatif (lihat bagian Wilayah kerja). Ganti dengan koordinat resmi dari master data.
- Angka "Capaian SPM" dan tab profil Puskesmas hanyalah tempat kosong.
- Jumlah desa dari GeoJSON: 231 (215 Desa, 16 Kelurahan). PRD menyebut 214 dan 17. Perlu dicocokkan dengan KMK 920/2025.

## Selisih dengan AGENTS.md (disengaja untuk prototipe)
- Memakai `net/http` bawaan Go, belum `echo`/`gin`.
- Semua ruang kerja memakai satu layout `templates/layouts/rme.html` untuk peninjauan rencana. AGENTS Bagian 2 meminta layout terpisah per ruang kerja; dipisah saat modul sungguhan dibangun.
- Tailwind, DaisyUI, HTMX, Alpine belum dipakai (lingkungan pembuatan tanpa akses unduhan).
  CSS dan JS ditulis sendiri mengikuti token desain. Pemuat fragmen di `static/js/app.js` setara
  `hx-get`/`hx-target` dan dapat diganti HTMX.
- Font `Plus Jakarta Sans` (variabel) dan `Roboto` (Regular, Medium, Bold) sudah lokal di `static/fonts/`. `Roboto Mono` (Regular, Medium) dipakai untuk kode; angka tabel memakai `tabular-nums`.
- Ikon memakai Lucide (lisensi ISC/MIT, `static/icons/lucide/LICENSE.txt`), disisipkan inline lewat fungsi template `icon`.
- Logo Puskesmas memakai SVG dari `rme-kapuas-referensi/aset/logo/`. Lambang Kabupaten Kapuas masih PNG kecil (287×327 px); ganti dengan SVG atau PNG resolusi tinggi resmi.
- Belum ada pengujian otomatis.
