# Catatan ilustrasi layar login

**Keputusan Zali (23 Desember 2026):** panel kiri layar login memakai ilustrasi raster Kapuas, sebagai pengecualian dari AGENTS.md bagian 4 ("ilustrasi vektor SVG ringan").

## Sumber dan hak pakai
- Ilustrasi dibuat Zali dengan akun Google AI pribadinya, dari foto potretan Zali sendiri dan potongan video YouTube milik Pemda Kapuas.
- Lambang Kemenkes dan Pemda Kapuas pada gedung dipertahankan atas keputusan Zali (dipakai untuk layanan kesehatan pemerintah daerah).
- Tugu sudah dikonfirmasi Zali sesuai aslinya.
- **Perlu dicatat (belum diverifikasi):** izin pemakaian potongan video milik Pemda Kapuas sebaiknya dikonfirmasi tertulis ke Diskominfosantik, dan syarat layanan Google untuk konten buatan AI sebaiknya dibaca ulang sebelum rilis produksi.

## Perubahan dari gambar asli
- Tiga palang merah di langit diganti tanda tambah berwarna teal (`#0D9488`). Lambang palang merah dibatasi pemakaiannya (UU No. 1 Tahun 2018 tentang Kepalangmerahan; pasal belum diverifikasi), dan teal sesuai warna utama aplikasi.
- Ukuran diperkecil dari 1344 × 756 (187 KB) menjadi 960 × 540, WebP mutu 78 (sekitar 69 KB), supaya cepat dimuat di sinyal lemah.
- Berkas asli `Code_Generated_Image.webp` di akar repo tidak dipakai aplikasi dan belum dihapus (menunggu Zali).

## Tampilan
- Ilustrasi berada dalam kotak bersudut 12 px di bawah sapaan dan nama sistem. Latar teal dan teks putih tidak berubah, jadi keterbacaan tetap.
- Lebar dan tinggi ditetapkan (960 × 540, rasio 16:9) agar tidak ada geser tata letak.
- Disembunyikan pada layar di bawah 768 px (HP), sama seperti ilustrasi SVG sebelumnya.
- Mode gelap: kecerahan diturunkan (`brightness(0.82)`).
- Gambar dekoratif: `alt=""`.
- Belum dicek di peramban (Playwright belum tersedia di sandbox); diuji lewat HTTP saja.

Berkas: `static/img/login-kapuas.webp`, `templates/pages/login.html`, `static/css/app.css`. Tes: `cmd/server/login_gambar_test.go`.
