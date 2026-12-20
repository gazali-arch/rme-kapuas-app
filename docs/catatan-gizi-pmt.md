# Gizi: penapisan sasaran PMT pangan lokal

Sumber: Keputusan Dirjen Kesehatan Primer dan Komunitas HK.02.02/B/576/2025, Petunjuk Teknis PMT Berbahan Pangan Lokal bagi Ibu Hamil dan Balita Bermasalah Gizi, edisi ketiga (repo referensi `juknis/gizi/`).

## Yang dibuat (tahap 1, hanya penandaan)
- **Balita 6-59 bulan (CKG Balita):** dari zona SD yang sudah dihitung (BB/U, BB/PB atau BB/TB, PB/U atau TB/U), aplikasi menampilkan sasaran PMT lokal.
  - BB/PB atau BB/TB di bawah -3 SD: gizi buruk, bukan sasaran PMT lokal (tata laksana gizi buruk).
  - BB/PB atau BB/TB -3 SD sampai kurang dari -2 SD: gizi kurang, PMT 56 hari.
  - BB/U di bawah -2 SD tanpa wasting: BB kurang, PMT 28 hari.
  - PB/U atau TB/U di bawah -2 SD: catatan rujuk ke RS untuk tata laksana stunting setelah satu siklus PMT (atau langsung bila tidak ada masalah gizi akut).
- **Ibu hamil (Kunjungan Sehat, layanan ANC):** LiLA kurang dari 23,5 cm: risiko KEK. IMT kurang dari 18,5 pada usia kehamilan kurang dari 12 minggu: KEK. PMT minimal 120 hari, pemeriksaan dokter, konseling gizi, pemantauan BB bulanan, rujukan bila ada komplikasi atau Hb di bawah 10 g/dL.
- Semua angka ambang ada di kode sebagai konstanta bernama dan diuji (`pmt.go`, `pmt_test.go`). Penandaan bersifat lunak: aplikasi tidak menetapkan diagnosis atau rujukan.

## Belum dibuat dan perlu keputusan
1. **Balita BB tidak naik (T), PMT 14 hari.** Memerlukan perbandingan penimbangan bulan ini dengan bulan lalu pada KMS. Data Posyandu per bulan belum terhubung ke kunjungan Puskesmas. Perlu kesepakatan sumber datanya (catatan Posyandu, atau riwayat timbang di aplikasi).
2. **Pencatatan siklus PMT** (mulai, penimbangan mingguan, keberhasilan: BB naik minimal 50 g per kg per minggu, BB/U normal atau BB/PB normal, rujuk bila BB tidak naik dalam 14 hari). Ini modul pemantauan lintas kunjungan; belum dibuat.
3. **Hb ibu hamil** tidak ada di layar Kunjungan Sehat, sehingga alur anemia (Hb 10-10,9: TTD; di bawah 10: rujuk) hanya disebut sebagai tindak lanjut.
4. **Red flag dan penyakit penyerta** (juknis merujuk KMK 1936/2022 dan MTBS) dinilai dokter, bukan aplikasi.
5. **Pelaporan PMT** dan pembiayaan (minimal 80% bahan, maksimal 20% penyelenggaraan) belum dibuat.
6. **Juknis Pemantauan Praktik MP-ASI** (126 halaman) belum dipelajari untuk fitur.

## Asuhan gizi (Playbook SATUSEHAT Gizi, Desember 2026)

Bagian "Asuhan gizi" pada layar pemeriksaan (tertutup sampai diisi) mencatat 78 variabel dari Tabel 2 Playbook SATUSEHAT Gizi
(`rme-kapuas-referensi/satusehat/interoperabilitas/playbook-gizi.pdf`), dimuat dari `data/klinis/gizi-asuhan.csv`:
skrining risiko malnutrisi (usia 18 tahun ke bawah, di atas 18 tahun, ibu hamil), antropometri tambahan, pemeriksaan fisik klinis terkait gizi,
riwayat gizi dan konsumsi makanan, masalah gizi, intervensi (tujuan, diet, kebutuhan energi dan zat gizi, edukasi, konseling), dan data balita
bermasalah gizi. Berat badan dan tinggi badan memakai bagian Fisik. Aplikasi hanya mencatat dan memeriksa penulisan; tidak menghitung kebutuhan gizi
atau menetapkan diagnosis gizi.

Belum dimuat: pemberian makan enteral, data penanganan saat rawat inap gizi buruk, dan pemantauan MP-ASI. Pilihan jawaban selain Ya atau Tidak
dan kode terminologi per variabel ada pada playbook dan belum dipetakan. Data keluarga (status hubungan, nama, telepon) belum dicatat.

## Target kenaikan berat badan ibu hamil

Kunjungan Sehat (layanan ANC) menampilkan IMT sebelum hamil (dari berat badan sebelum hamil dan tinggi badan) dan rentang kenaikan berat badan total kehamilan
tunggal menurut Tabel 1.1 Kepdirjen 576/2025: kurus 12,5-18 kg, normal 11,5-16 kg, gemuk 7-11,5 kg, obesitas 5-9 kg (`data/klinis/kenaikan-bb-hamil.csv`). Tabel
menulis obesitas "> 30,0"; aplikasi memasukkan IMT 30,0 ke obesitas. Kehamilan ganda belum dihitung (tabel memuat rentang tersendiri, belum dimuat).
