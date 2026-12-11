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
