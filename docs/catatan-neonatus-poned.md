# Pemeriksaan fisik bayi per organ pada kartu bayi PONED

Kartu bayi pada catatan persalinan PONED sudah memuat hampir semua isian Playbook SATUSEHAT Neonatus. Satu-satunya yang belum sama dengan Kunjungan Sehat adalah
pemeriksaan fisik, yang di PONED berupa satu kotak teks. Kini kartu bayi memuat 8 isian per organ (kulit, kepala, mata, mulut, perut, punggung, lubang anus,
alat kelamin) dengan pilihan Normal, Tidak normal, Tidak diperiksa, dari definisi bersama `data/klinis/nifas-neonatus-isian.csv`.

Kotak teks lama tetap ada sebagai catatan rincian. Kolom `ranap` pada CSV menandai 20 isian neonatus lain dengan `tidak`, karena kartu bayi sudah punya
isiannya sendiri (berat, panjang, dan lingkar kepala lahir pada data bayi; IMD, vitamin K1, salep mata, HB0, tali pusat, resusitasi, kanguru, golongan darah,
rhesus pada perawatan esensial; SHK pada bukti pengambilan sampel). Isian khusus kunjungan neonatal (MTBM, Buku KIA, kelas ibu balita) tidak relevan saat lahir.

Kartu bayi memberi peringatan bila ada organ yang dicatat "Tidak normal". Aplikasi tidak menetapkan diagnosis atau tindakan.

## Perlu konfirmasi
- Postman Neonatus mengirim pemeriksaan fisik per organ sebagai teks (`valueString`). Pilihan tiga nilai adalah penyederhanaan untuk petugas; rincian ditulis pada catatan.
- Pilihan IMD di PONED ("Ya (kurang dari 1 jam)", "Ya (1 jam atau lebih)", "Tidak") berbeda bentuk dengan Kunjungan Sehat (IMD Ya atau Tidak, lalu waktu IMD). Isinya sama; belum disatukan agar data lama tidak berubah.
