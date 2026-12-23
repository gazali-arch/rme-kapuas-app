# Catatan ilustrasi layar login

**Keputusan Zali (23 Desember 2026):** panel kiri layar login memakai ilustrasi raster Kapuas, sebagai pengecualian dari AGENTS.md bagian 4 ("ilustrasi vektor SVG ringan").

## Sumber dan hak pakai
- Ilustrasi dibuat Zali dengan akun Google AI (Gemini) pribadinya, dari foto potretan Zali sendiri dan potongan video YouTube milik Pemda Kapuas.
- Versi yang dipakai: berkas asli `aset/ilustrasi/login-kapuas-asli.png` di repo referensi (1400 × 1470, diunggah 23 Desember 2026). Versi melebar pertama (`Code_Generated_Image.webp`, 1344 × 756) tidak dipakai lagi.
- Lambang Kemenkes dan Pemda Kapuas pada gedung dipertahankan atas keputusan Zali (dipakai untuk layanan kesehatan pemerintah daerah).
- Tugu sudah dikonfirmasi Zali sesuai aslinya.
- Tidak ada tanda air yang terlihat pada gambar.
- **Perlu dicatat (belum diverifikasi):** izin pemakaian potongan video milik Pemda Kapuas sebaiknya dikonfirmasi tertulis ke Diskominfosantik, dan syarat layanan Google untuk konten buatan AI sebaiknya dibaca ulang sebelum rilis produksi.

## Perubahan dari gambar asli
- Tiga palang merah di langit diganti tanda tambah berwarna teal (`#0D9488`), pinggirannya dihaluskan. Lambang palang merah dibatasi pemakaiannya (UU No. 1 Tahun 2018 tentang Kepalangmerahan; pasal belum diverifikasi), dan teal sesuai warna utama aplikasi.
- Resolusi penuh 1400 × 1470 dipertahankan, PNG 3,7 MB diubah ke WebP mutu 75 (sekitar 153 KB).

## Tampilan (revisi 23 Desember 2026, permintaan Zali: seperti Jaksimpus)
- Panel kiri berisi ilustrasi penuh setinggi layar, dipasang sebagai latar CSS (`background-size: cover`) dan tetap di tempat (`position: sticky`) saat panel kanan digulir. Panel kiri sedikit lebih lebar dari kanan (1,15 : 1).
- Gambar hampir persegi (0,95 : 1), sama dengan bentuk panel kiri pada layar 1280 × 720 sampai 1920 × 1080, sehingga hampir tidak ada bagian terpotong. Titik fokus di tengah.
- Sapaan, lambang (tinggi 52 px), nama portal, dan tombol kembali di panel kanan, di atas kartu masuk. Hak cipta di bawah kartu. Layar Lupa kata sandi memakai tata letak yang sama.
- Layar 768 px ke bawah (HP): panel gambar disembunyikan, dan gambar **tidak diunduh** karena hanya dipasang di dalam `@media not all and (max-width: 768px)`.
- Latar teal tampil selama gambar belum termuat. Tidak ada geser tata letak (ukuran panel ditentukan grid, bukan gambar).
- Mode gelap: panel diredupkan (`brightness(0.82)`).
- Kontras: tombol kembali dan lencana nama portal memakai teal gelap `#115e59` di tema Light dan Campuran (6,2 sampai 7,3 : 1 terhadap latar), teal terang di tema Gelap (6,8 sampai 7,6 : 1). Semua di atas batas WCAG AA 4,5 : 1.
- Di layar 1366 × 768 dengan Captcha dan pita uji coba tampil, panel kanan mungkin perlu sedikit digulir; gambar kiri tetap di tempat.
- Pengecualian dari AGENTS.md bagian 4 atas keputusan Zali: ilustrasi raster (bukan SVG), dan sapaan di sisi kanan.
- Belum dicek di peramban oleh agen (Playwright belum tersedia di sandbox); diuji lewat HTTP.

Berkas: `static/img/login-kapuas.webp` (dirujuk dari CSS), `templates/pages/login.html`, `templates/pages/login_lupa.html`, `static/css/app.css`. Tes: `cmd/server/login_gambar_test.go`.
