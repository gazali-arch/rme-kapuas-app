# Catatan: peringatan alergi obat dan tebus di luar (resep rawat jalan)

## 1. Peringatan alergi obat (lunak)

- Sumber catatan: isian anamnesis `alergi_jenis = Obat` dengan `alergi_ket` (pemeriksaan ini), dan `gigi_alergi_obat` pada formulir gigi.
  Bila pemeriksaan ini belum mencatat, dipakai catatan alergi obat dari kunjungan sebelumnya pasien yang terbaru (kunjungan
  yang memuat data HIV tidak dipakai sebagai sumber riwayat). Loket belum punya field alergi pasien.
- Bagian Resep menampilkan: "Pasien punya catatan alergi obat: <teks>. Periksa kembali." Layar Selesaikan menampilkan teks yang sama
  sebagai peringatan (hanya bila resep tidak kosong). Dokter tetap dapat menyimpan resep dan menyelesaikan pemeriksaan.
- Pencocokan sederhana: kata pada teks alergi (minimal 4 huruf, tidak peka huruf besar, tanpa kata umum seperti "obat", "tablet")
  yang menjadi bagian dari nama obat resep (nama KFA memuat zat aktif). Bila cocok, baris resep memuat peringatan merah
  "PERINGATAN ALERGI" dan Selesaikan memuat peringatan merah yang menyebut obatnya.
- Tidak ada daftar kelas atau silang alergi (mis. penisilin ke amoksisilin). Repo referensi tidak memuat sumber resmi untuk itu.
- Audit: yang tersimpan hanya kode peringatan yang diabaikan (`alergi-obat`, `alergi-cocok-<KFA>`) pada pemeriksaan, tanpa teks alergi.
- Kunjungan HIV: peringatan alergi mengikuti penyamaran resep yang ada. Sesi yang tidak berhak melihat resep tidak menerima peringatan ini.

## 2. Tebus di luar (stok kosong)

- Jalur: dokter menandai satu baris resep dengan tombol "Tebus di luar (stok kosong)" (dapat dibatalkan sebelum pemeriksaan selesai).
  Rute `POST /rme/poli/{vid}/resep/{idx}/tebus` (nilai `tebus=ya`/`tidak`), memakai penjagaan HIV yang sama dengan ubah/hapus resep.
- Data: `Resep.TebusLuar` (JSON `tebus_luar`) di dalam isi pemeriksaan. Tanpa migrasi.
- Efek:
  - Apotek: baris tidak memotong stok dan tidak dihitung kekurangan; tampil "Tebus di luar" pada layar telaah dan catatan penyerahan.
  - Etiket: baris tampil dengan keterangan "TEBUS DI LUAR · TIDAK DISERAHKAN PUSKESMAS" dan jumlah resep, tanpa batch.
  - Tagihan: tidak masuk usulan paket obat (jumlah jenis obat per paket juga tanpa baris ini).
  - Audit: aksi `UPDATE resep tebus luar` dengan target ID kunjungan, tanpa KFA.
  - Selesai tidak terblokir stok kosong. Dosis dan jumlah tetap wajib agar pasien tahu apa yang ditebus.

## 3. Berkas yang diubah

`internal/modules/rajal/{alergi_obat.go,store.go,handlers.go,tagihan.go}`, `templates/pages/rajal_periksa.html`,
`internal/modules/apotek/{store.go,etiket.go}` (minimal, untuk tampilan tebus luar), `templates/partials/apotek_baris.html`,
`templates/thermal/etiket_obat.html`, `static/css/app.css` (dua kelas gaya peringatan merah).

## 4. Butir keputusan Zali

1. Silang alergi antar-kelas obat (penisilin ke amoksisilin dan sebagainya) tidak dibuat. Perlu sumber resmi yang dapat dimasukkan ke repo referensi.
2. Pencocokan memakai teks apa adanya: catatan "amoksisilin" (ejaan Indonesia) tidak cocok dengan nama KFA "Amoxicillin". Perlu tabel padanan resmi
   (INN Indonesia ke Inggris) bila ingin dicakup.
3. Alergi dari riwayat kunjungan lain tidak dibatalkan oleh catatan "Tidak ada" yang lebih baru (lebih aman, tetapi bisa memperingatkan berlebih).
   Field alergi tingkat pasien di Loket/RM belum ada; apakah perlu?
4. Tebus luar hanya ditandai dokter. Apakah apoteker juga boleh menandai saat telaah (butuh jalur tulis resep dari Apotek)?
5. Laporan (Formulir 10 item obat) tetap menghitung baris tebus luar sebagai obat yang diresepkan; laporan tidak diubah di tugas ini.
