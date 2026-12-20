# Data sampel dan hasil SHK (Skrining Hipotiroid Kongenital)

Pada catatan persalinan (PONED), setiap bayi lahir hidup yang sudah punya bukti pengambilan sampel SHK kini punya bagian "Data sampel dan hasil SHK".
Isiannya berasal dari `data/poned/shk-isian.csv` (19 isian, 5 bagian) menurut Playbook SATUSEHAT SHK dan contoh payload Postman SHK:

| Bagian | Isian |
|---|---|
| Data sampel dan riwayat | waktu kirim, jenis kelainan bawaan, riwayat penyakit bayi, obat bayi, obat anti tiroid ibu, waktu terakhir ibu menerima transfusi |
| Penerimaan di laboratorium | waktu diterima, kelayakan sampel (Layak atau Tidak layak), alasan tidak layak |
| Skrining awal TSH (bercak darah kering) | waktu periksa, nilai TSH (mIU/L), interpretasi (Normal, Tinggi, Rendah), waktu hasil keluar |
| Tes konfirmasi (serum) | TSH (mIU/L) dan Free T4 (ng/dL) beserta interpretasi, waktu hasil keluar |
| Diagnosis akhir | Belum ditetapkan, Bukan hipotiroid kongenital, Hipotiroid kongenital |

Kode SATUSEHAT yang menjadi acuan: TSH bercak darah kering LOINC 29575-8, TSH serum 3016-3, Free T4 83122-2, interpretasi HL7 v3 (N, H, L), diagnosis ICD-10 E03.1.
Isian lama (bukti pengambilan, status, nomor spesimen, laboratorium) tidak berubah.

## Cara kerja dan batasan
- Nilai ditulis dengan paling banyak lima angka bulat dan dua angka di belakang koma; disimpan sebagai teks dengan koma desimal. Tidak ada perhitungan desimal.
- **Aplikasi tidak menetapkan ambang normal.** Interpretasi diisi sesuai laporan laboratorium (nilai rujukan dari laboratorium rujukan atau dokumen resmi).
- Waktu harus berurutan: diambil, dikirim, diterima, diperiksa, hasil keluar. Urutan yang mundur ditolak.
- Data sampel dan hasil hanya dapat diisi setelah bukti pengambilan sampel dicatat. Memperbarui bukti pengambilan tidak menghapus data hasil.
- Peringatan pada kartu bayi: sampel tidak layak (ambil ulang); nilai dan interpretasi TSH tidak lengkap; TSH skrining tinggi tanpa tes konfirmasi
  (rujuk untuk tes konfirmasi dan tata laksana spesialis anak, sesuai KMK HK.01.07/MENKES/84/2026 Juknis CKG); diagnosis hipotiroid kongenital tercatat.

## Perlu konfirmasi
- Nilai rujukan dan interpretasi: sebaiknya ditetapkan Labkesda atau laboratorium rujukan. Aplikasi saat ini menerima interpretasi yang diketik petugas.
- Belum ada sambungan otomatis ke modul Labkesda (rujukan spesimen); hasil dari laboratorium diketik. Sambungan itu perlu keputusan alur: apakah SHK memakai rujukan spesimen Labkesda atau laboratorium rujukan provinsi.
- Skala nilai yang masuk akal (misalnya batas atas TSH) belum ada di referensi; hanya penulisan angka yang diperiksa.
- Playbook SHK juga memuat data fasyankes pengirim dan data penerima sampel di laboratorium sebagai organisasi (ID SATUSEHAT); itu menunggu akun sandbox.
- Berat badan dan usia gestasi bayi (bagian informasi pendukung) sudah ada pada data bayi lahir, jadi tidak diulang.
