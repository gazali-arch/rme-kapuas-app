# Data klinis contoh

- `template-soap-contoh.csv` dan `paket-resep-contoh.csv`: **CONTOH untuk menguji layar**. Disusun oleh agen AI dari pengetahuan umum,
  **belum ditinjau dokter** dan bukan pedoman klinis. Isi sebenarnya harus ditetapkan dokter Puskesmas/Dinkes dengan
  format kolom yang sama (kolom `edukasi` berisi pilihan dipisah titik koma).
- Obat memakai kode KFA template (92xxxxxxx) sesuai matriks peresepan SATUSEHAT (peresepan 92, pengeluaran 93).
- Dosis di berkas ini hanya contoh dewasa.
- `frasa-cepat.csv`: pilihan frasa umum (chip) dan teks "normal" untuk temuan fisik. Petugas tinggal klik; teks tetap bisa diubah atau diganti
  sepenuhnya. Frasa bukan diagnosis dan bukan saran klinis. Kolom: `kolom` (nama isian), `label`, `teks`, `jenis` (`frasa` atau `normal`).
- `template-soap-contoh.csv` kini dirangkum dari KMK 1186/2022 dan, untuk hipertensi dan DM tipe 2, KMK 1936/2022 yang menggantikan bagiannya (kolom `sumber` memuat halaman). Tetap CONTOH sampai ditinjau dokter.

- `vaksin-program.csv`: daftar vaksin program imunisasi nasional untuk pilihan pada Kunjungan Sehat. Kolom `kode`
  adalah kode internal aplikasi, **bukan** kode KFA/CVX. Pemetaan KFA dan CVX (AGENTS 8B.G.2, 10.3) disimpan di tabel
  terminologi berversi yang dikelola A-Dinkes dan menyusul bersama bridging SATUSEHAT.

- `ambang-ckg.csv`: ambang klasifikasi hasil Cek Kesehatan Gratis dewasa dan lansia menurut KMK HK.01.07/MENKES/84/2026
  (Juknis CKG), Tabel 5.3–5.5. Nilai `min`/`max` dalam **persepuluhan** satuan (IMT 18,5 = 185; TD 130 mmHg = 1300;
  GDS 140 mg/dL = 1400; Hb 12,0 g/dL = 120; lingkar perut 90 cm = 900) agar klasifikasi memakai bilangan bulat.
  Kolom `versi` dinaikkan bila juknis berubah. Tekanan darah memakai kategori tertinggi dari sistolik dan diastolik
  ("dan/atau"). GDS dinilai dari pemeriksaan ulang bila pemeriksaan pertama ≥140 mg/dL. Batas IMT kurang dari 18,5 dan
  diastolik normal ≤84 disimpulkan dari batas bawah kategori berikutnya karena teks tabel di PDF tidak terbaca utuh.
  `tindak_lanjut` adalah ringkasan; keputusan klinis tetap pada dokter.
