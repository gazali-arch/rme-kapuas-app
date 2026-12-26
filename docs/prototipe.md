# Prototipe Portal Publik SIKDA-RME Kab. Kapuas

Irisan Fase 0: halaman depan publik, peta wilayah 2 tingkat, profil Puskesmas, layar masuk
*split-screen*, dan Cek QR (contoh). **Semua data adalah dummy.**

> **Pembaruan.** Dokumen ini mencatat prototipe awal. Kalimat "di memori" di bawah hanya berlaku tanpa `DATABASE_URL`
> (mode uji lokal, `APP_ENV=staging`). Dengan `DATABASE_URL`, data klinis, akun, sesi, dan jejak disimpan di PostgreSQL;
> login, sesi, dan peran sudah ada. Gambaran terbaru ada di `README.md`.

## Memastikan versi yang berjalan
Footer halaman dan `/healthz` menampilkan versi, mis. `abc1234 (aset 4da3d9)`. Kode aset berubah setiap isi templat,
CSS, JS, atau data berubah. Bila tampilan tidak sesuai harapan, bandingkan kode itu dengan PR terbaru.
Artefak CI diberi nama `rme-prototipe-<nomor proses>`; pakai nomor terbesar.

## Menjalankan
Butuh Go 1.26 atau lebih baru (https://go.dev/dl/). Di Windows PowerShell cukup `.\jalankan.ps1` (mengambil pembaruan lalu menjalankan).

```
APP_ENV=staging go run ./cmd/server      # PowerShell: $env:APP_ENV = "staging"; go run ./cmd/server
```

`APP_ENV` bawaannya `production`; tanpa `APP_ENV=staging` server menolak start bila `APP_TOTP_KEY` atau `DATABASE_URL` kosong. Lihat `docs/catatan-env-bawaan.md`.

Buka http://127.0.0.1:8080. Pengaturan lewat variabel lingkungan:
`APP_ADDR` (bawaan `127.0.0.1:8080`), `APP_ENV` (bawaan `production`; isi `staging` untuk uji lokal),
`ALLOW_PUBLIC_INDEXING` (bawaan `false`), `FRAGMENT_TIMEOUT_MS` (bawaan `8000`),
`APP_URL_EPKP`, `APP_URL_EBLUD`, `APP_URL_SIMUTU`, `APP_URL_SATUDATA` (alamat https aplikasi ekosistem untuk dock portal publik; bawaan e-PKP `https://pkp-puskesmas.vercel.app/login`, e-BLUD `https://blud-kapuas-uji.onrender.com/`; kosong = tombol "belum tersambung"),
`DATABASE_URL` (kosong = jejak aktivitas di memori; diisi alamat PostgreSQL 16+ = migrasi otomatis dan jejak disimpan di `audit_logs`).

Layar masuk RME: akun contoh `loket1`, `dokter1`, `perawat1`, `bidan1`, `kapus1`, `admin1`, kata sandi `demo` (tampil di layar masuk hanya bila `APP_TAMPIL_SANDI_DEMO=ya` di staging). Lima kali gagal memblokir
alamat IP selama 15 menit (dalam memori).

## Yang bisa dicoba
- **Rencana Isi Aplikasi** (`/rencana`, juga tombol di header): sidebar menu ciut (jalur ikon 64 px, status tersimpan) dan kartu modul per ruang kerja, lengkap dengan chip fase menurut PRD. Setelah "masuk" demo, halaman yang sama dibuka sebagai `/demo/{portal}`.
- Klik kecamatan pada peta, lalu klik titik Puskesmas: peta berganti menjadi **wilayah kerja Puskesmas itu saja** (`/public/wilker/{id}`), dengan panel samping berisi kecamatan, kode, alamat, jam pelayanan, daftar desa, dan tombol Petunjuk Arah. Tombol *Lihat capaian* membuka drawer kanan berisi angka SPM, PKP, mutu, dan anggaran saja. Gulir di atas peta kabupaten hanya melakukan zoom dan tidak menggeser halaman. Arahkan kursor ke desa untuk melihat tooltip: nama, wilayah kerja, dan jumlah Pustu, Puskesdes, Posyandu, SD, SMP, SMA dari `data/wilayah/sarana-desa.csv` (**angka saat ini data contoh**).
- Pengalih tema Terang / Campuran / Gelap (tersimpan di `localStorage`).
- Dock portal petugas di bawah halaman dan menu *Masuk Petugas*.
- Skeleton dan batas waktu: pada footer (lingkungan uji) pilih *Uji coba sinyal*
  "Lambat" atau "Sangat lambat", lalu klik kecamatan.
- Cek QR: kode contoh `DEMO-123456`.
- Lapisan Pulau Kalimantan dimuat hanya saat pertama kali diperlukan (hemat kuota); respons teks dikompres gzip.

## Loket (Tahap 1)
Buka lewat menu *Antrean dan Loket* di ruang kerja RME Puskesmas (`/rme/loket`). Semua data dummy. Tanpa `DATABASE_URL` data disimpan di memori dan **hilang saat server dimulai ulang**; dengan `DATABASE_URL` data disimpan di PostgreSQL.
- **Pendaftaran**: pencarian hanya dengan kecocokan tepat (NIK, No. RM, No. BPJS, atau Nama + Tanggal Lahir + Desa sekaligus). Pasien baru divalidasi di bawah kolom tanpa menghapus isian; NIK ganda ditolak. Verifikasi Dukcapil/IHS dan status BPJS hanya simulasi (nomor BPJS berakhiran 0 dianggap nonaktif).
- **Registrasi kunjungan**: poli dan nakes, jenis (Sakit/Sehat/CKG/Lainnya), penjamin. BPJS nonaktif tidak bisa dipilih. Peringatan lunak bila dokter sudah menangani 25 pasien hari itu. Tiket antrean cetak (lebar thermal 72 mm).
- **Pasien darurat (Mr. X)**: hanya muncul pada Puskesmas Rawat Inap; langsung ke UGD berprioritas merah. Pilihan Puskesmas di kanan atas Loket (cookie `rme-unit`) dipakai untuk melihat Puskesmas non-Rawat Inap tanpa UGD.
- **Antrean**: per poli; panggil, kembalikan, batalkan (status BATAL, tidak dihapus).
- **Kasir**: rincian dari master tarif Perda Kab. Kapuas No. 1 Tahun 2024 (`data/tarif/tarif-puskesmas.csv`, 144 baris, berlaku sejak 4 Januari 2024), tunai atau QRIS simulasi, BPJS ditanggung JKN, kuitansi cetak. Setelah lunas, rincian terkunci.
- Loket tidak menampilkan isi pemeriksaan. Cuplikan jejak aktivitas tampil di halaman Pendaftaran.
- Jam poli: rawat jalan Senin–Kamis 07.30–11.30, Jumat 07.30–10.30, Sabtu 07.30–11.00, Minggu tutup (WIB); UGD 24 jam. Pegawai masuk 07.00 dan pulang 14.00. Jam ini berasal dari keterangan Puskesmas Kapuas dan berlaku sama untuk semua poli; belum dibedakan per Puskesmas.
- **Klik dua kali pada nama pasien** (daftar hasil, antrean, kasir) membuka drawer detail: identitas, BPJS, dan kunjungan hari ini. Dari papan ketik: fokus pada nama lalu tekan Enter.
- **Keterbatasan tahap 1 yang sudah teratasi**: login, sesi, dan peran (lihat "Masuk dan peran" di bawah), penyimpanan PostgreSQL (`DATABASE_URL`), dan penolakan POST lintas-asal (`docs/catatan-origin-post.md`). Aplikasi belum dipakai untuk data pasien nyata; jangan memasukkannya.

## Rawat Jalan, Kunjungan Sakit (Tahap 2)
Buka lewat menu *Kunjungan* di ruang kerja RME Puskesmas (`/rme/poli`). Data dummy; tanpa `DATABASE_URL` di memori dan hilang saat server dimulai ulang. Catatan tahap 2: hanya kunjungan berjenis **Sakit**; jenis Sehat dan CKG kini juga ada (lihat README).
- **Antrean poli** per poli hari ini; tombol *Periksa* mengubah status menjadi Diperiksa (terlihat juga di antrean Loket).
- **Layar pemeriksaan** (urutan mengikuti koleksi Postman Rawat Jalan): anamnesis, tanda vital dan antropometri (IMT otomatis, validasi rentang di bawah kolom), temuan fisik ringkas (8 wilayah), order laboratorium (7 pemeriksaan, kode LOINC dari terminologi v1.1), diagnosis ICD-10, ringkasan SOAP, edukasi dan tindakan, resep, prognosis, tindak lanjut, dan cara keluar. Setiap bagian disimpan terpisah.
- **Diagnosis**: pencarian di 18.542 kode ICD-10 (versi 2010, bahasa Inggris). Nama Indonesia dari daftar 144 diagnosis FKTP dan template ikut dicari. Kode yang termasuk 144 diagnosis diberi tanda.
- **Resep**: pencarian di 1.249 produk induk KFA (kode 92) yang tercantum dalam Fornas. Peringatan lunak bila ada antibiotik pada ISPA non-pneumonia.
- **Template SOAP dan paket resep CONTOH** untuk 5 diagnosis (ISPA/rinitis akut J00, gastritis K29.7, osteoartritis M19.9, hipertensi I10, DM tipe 2 E11) ada di `data/klinis/`. Isi SOAP, komplikasi, dan kriteria rujukan dirangkum dari KMK 1186/2022 (halaman tercantum di kolom `sumber`). **Belum ditinjau dokter**; dosis paket resep hanya contoh. Ganti dengan isi dari dokter Puskesmas memakai format kolom yang sama.
- **Isian cepat**: di bagian anamnesis ada chip frasa umum (klik untuk menambah ke kolom), dan tombol *Isi temuan normal* pada pemeriksaan fisik mengisi kolom yang kosong. Semua teks tetap bisa diubah atau ditulis sendiri. Daftarnya di `data/klinis/frasa-cepat.csv`.
- **Lencana SS/JKN** pada label menandai isian yang dikirim ke SATUSEHAT atau dipakai klaim JKN.
- **Selesaikan pemeriksaan**: pengecekan kesiapan dilakukan lokal dan hanya memberi peringatan. Dokter dapat memilih *Lengkapi sekarang* atau *Tetap selesaikan*; peringatan yang diabaikan tercatat. Setelah selesai, isian terkunci (koreksi sesudahnya lewat addendum: `docs/catatan-addendum.md`).
- **Catatan tahap 2 yang sudah tidak berlaku**: hasil laboratorium, tanda tangan PIN, tindakan terstruktur, dan mode Sehat/CKG kini ada. Integrasi eksternal belum ada kecuali pengirim SATUSEHAT untuk Encounter rawat inap (belum diuji ke server sungguhan); pengirim P-Care/BPJS belum dibuat dan verifikasi Dukcapil/IHS masih simulasi (menunggu akun dan dokumen resmi). Daftar "belum ada" lain pada tahap ini (mis. head-to-toe 26 bagian) belum diperiksa ulang.
- **Layar kerja (Loket dan Rawat Jalan)** menyembunyikan menu samping sepenuhnya. Klik strip tipis di tepi kiri (atau tombol menu di atas) untuk membuka, Esc atau klik di luar untuk menutup. Tombol *Selesaikan pemeriksaan* ada di bagian Akhir; di bilah pasien muncul label *Belum diselesaikan*. Pilihan cepat anamnesis hanya tampil saat kolomnya diklik.
- **Masuk dan peran** (portal RME): akun contoh `loket1` (Loket dan Kasir), `dokter1`, `perawat1`, `bidan1`, `kapus1` (dua peran: kapus dan dokter), `admin1` (Admin Puskesmas). Kata sandi bersama `demo` (atur dengan `APP_DEMO_PASSWORD`; akun contoh hanya dibuat di staging (di luar staging, server menolak start bila `APP_DEMO_PASSWORD` terisi); sandi dan PIN hanya tampil di halaman masuk staging bila `APP_TAMPIL_SANDI_DEMO=ya`). `nonaktif1` contoh pegawai mutasi yang ditolak. Kata sandi disimpan sebagai hash Argon2id; sesi di server berakhir setelah 30 menit tanpa aktivitas; 5 kali gagal memblokir 15 menit; pesan gagal selalu sama. Izin dihitung dari **satu peran aktif**: Loket dan Kasir tidak bisa membuka isi pemeriksaan, dokter tidak bisa membuka kasir, Admin dan Kapus tidak membuka isi pemeriksaan. Ganti peran dan Keluar ada di menu akun. Tanpa `DATABASE_URL`, sesi dan akun di memori dan hilang saat server dimulai ulang; dengan `DATABASE_URL`, akun dan sesi disimpan di PostgreSQL (sesi hanya sidik SHA-256 tokennya).
- **Header ramping**: hanya nama Puskesmas, tombol cari (Ctrl+K), pemberitahuan (contoh), dan akun. Tema, kepadatan, dan panduan ada di **Pengaturan** (ikon roda gigi di menu samping atau menu akun). **Administrasi Puskesmas** (`/rme/admin/...`) memuat jadwal dan poli, fitur per Puskesmas, pegawai dan peran, ruang dan bed, monitoring bridging, dan status koneksi; pada prototipe awal seluruhnya hanya-baca; pengelolaan akun dan peran oleh Admin Puskesmas kini ada (`docs/rencana-fase-0.md` butir 5). Kredensial BPJS, SATUSEHAT, dan SISRUTE kini diisi Admin Puskesmas (AGENTS 14, `docs/catatan-kredensial.md`); kredensial tingkat kabupaten tetap di A-Dinkes. Pencarian Ctrl+K hanya mencari menu dan pengaturan, bukan data pasien (PRD 4.D.3).
- **Simpan otomatis**: kolom tersimpan sendiri saat Anda pindah kolom atau mengubah pilihan; di samping bilah bagian tampil "Tersimpan hh.mm WIB" atau pesan gagal. Tanpa JavaScript tombol simpan per bagian muncul kembali.
- **Satu bagian terbuka** (bawaan): hanya satu bagian terbuka dan tombol *Lanjut* membuka bagian berikutnya; pilih *Semua terbuka* untuk mode lama. **Nyaman/Padat** di bilah atas mengubah ukuran huruf dan jarak. Mode padat memakai kolom 34 px (di bawah target sentuh 40 px AGENTS), jadi hanya untuk layar desktop.
- **Bagian lipat**: tiap bagian pemeriksaan dapat diciutkan (tersimpan di perambah), ada pintasan bagian dengan titik status, dan label kecil di samping judul (Belum diisi, Terisi, Versi ringkas, dan sebagainya).
- Pencarian diagnosis dan obat memakai JavaScript (fragmen HTML). Tanpa JavaScript, kotak saran tidak muncul.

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
kode desa GeoJSON. Hasil: 219 cocok persis atau tanpa kode, 10 cocok karena beda ejaan, 2 manual, dan 2 desa
non-definitif Dadahup (Sri Mulya/F2 dan Sumber Makmur/F5, penduduk 0) dilewati. Kolom `pencocokan` mencatat caranya.
Beda ejaan yang perlu dibakukan: Bandar Raya/Bandaraya, Sakalagun/Saka Lagon, Talekung Punai/Punei,
Menteng Raya/Menteng Karya, Penda Ketapi/Katapi, Lungku/Lungkuh Layang, Sei Hanyu/Hanyo, Tumbang Puruh/Puroh,
Baronang/Barunang II, Tumbang Bokoi/Bukoi, Sungai Teras/Sei Teras, Teluk Batu/Bukit Batu.
`Laporan Lansia` (sheet PILIH DESA) memuat pemetaan serupa dan dapat dipakai sebagai pembanding.

## Data Puskesmas
`data/wilayah/puskesmas.csv` memuat kode, nama, kemampuan pelayanan, karakteristik wilayah kerja, dan alamat dari
**KMK HK.01.07/MENKES/1206/2026** (Puskesmas teregistrasi Semester I 2026, halaman 290–291, nomor 7165–7190), serta
koordinat dari `master-data/faskes/database-puskesmas.txt` di repositori referensi. Kolom `alamat_kmk` menyimpan teks asli KMK,
`kode_lama` menyimpan kode 11 digit pada database lama, dan `catatan` mencatat koreksi.

- Teks PDF diekstrak langsung. Beberapa huruf (C dan W, serta I pada nomor RT/RW) tidak punya pemetaan karakter
  di PDF dan diperbaiki dari konteks. Ejaan KMK yang jelas keliru ("Matangai", "Tambun Baru") dikoreksi dan dicatat.
  Ejaan yang meragukan ("Ds. Dahup", "Sei Hanyu") dibiarkan dan diberi catatan.
- Kode memakai kode KMK (10 digit, mis. `1000105355`). Kode lama `62030200015` yang tercatat ganda untuk Palingkau
  dan Palangkau tidak lagi dipakai pada tampilan.
- **Selisih dengan PRD:** KMK mencatat 14 Rawat Inap dan 12 Non Rawat Inap, sedangkan PRD Bagian 2 menyebut 13 dan 13.
  Danau Rawah berstatus Non Rawat Inap di KMK (PRD: Rawat Inap), sedangkan Palingkau dan Palangkau berstatus
  Rawat Inap di KMK (PRD: Non Rawat Inap). Prototipe mengikuti KMK; perlu keputusan sebelum PRD dikoreksi.
- Pemeriksaan silang: ke-26 koordinat jatuh di dalam kecamatan Puskesmas itu sendiri dan di dalam salah satu desa
  wilayah kerjanya.
- Nomor telepon dan email sengaja tidak disalin ke repositori aplikasi sampai dipastikan nomor resmi lembaga.

## Data contoh dan keterbatasan
- Jam layanan pada profil Puskesmas masih contoh. Telepon, email, dan media sosial belum ditampilkan.
- Alamat dari KMK sebagian tidak lengkap (mis. Jangkang dan Sei Pinang hanya menyebut kecamatan).
- Angka "Capaian SPM" dan tab profil Puskesmas hanyalah tempat kosong.
- Jumlah desa dari GeoJSON: 231 (215 Desa, 16 Kelurahan). PRD menyebut 214 dan 17. Perlu dicocokkan dengan KMK 920/2025.

## Selisih dengan AGENTS.md (disengaja untuk prototipe)
- Memakai `net/http` bawaan Go, belum `echo`/`gin`.
- Semua ruang kerja memakai satu layout `templates/layouts/rme.html` untuk peninjauan rencana. AGENTS Bagian 2 meminta layout terpisah per ruang kerja; dipisah saat modul sungguhan dibangun.
- Tailwind, DaisyUI, HTMX, Alpine belum dipakai (lingkungan pembuatan tanpa akses unduhan).
  CSS dan JS ditulis sendiri mengikuti token desain. Pemuat fragmen di `static/js/app.js` setara
  `hx-get`/`hx-target` dan dapat diganti HTMX.
- Font `Plus Jakarta Sans` (variabel) dan `Roboto` (Regular, Medium, Bold) sudah lokal di `static/fonts/`. `Roboto Mono` (Regular, Medium) dipakai untuk kode; angka tabel memakai `tabular-nums`.
- Ikon memakai Lucide (lisensi ISC/MIT, `static/icons/lucide/LICENSE.txt`), disisipkan inline lewat fungsi template `icon`. Delapan ikon Loket (printer, ticket, receipt, user-plus, user-search, history, search-x) ditulis ulang dari ingatan karena lingkungan pembuatan tanpa akses unduhan; ganti dengan berkas resmi Lucide bila ada. Ikon gigi (`static/icons/kustom/tooth.svg`) gambar sendiri karena Lucide tidak punya ikon gigi.
- Logo Puskesmas memakai SVG dari `rme-kapuas-referensi/aset/logo/`. Lambang Kabupaten Kapuas masih PNG kecil (287×327 px); ganti dengan SVG atau PNG resolusi tinggi resmi.
- Pengujian otomatis: `go test -race ./...` (aturan Loket dan Rawat Jalan, kecocokan data klinis, jumlah wilayah, tes asap semua halaman, simpan otomatis). CI juga menjalankan `golangci-lint`.
