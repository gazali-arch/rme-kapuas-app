# Catatan Notifikasi Kematian Ibu dan Bayi (MPDN)

Sumber:
- Playbook SATUSEHAT Kematian Maternal dan Perinatal (repo referensi `satusehat/interoperabilitas/`), Tabel 2–4. Ini daftar variabel kematian ibu, bayi lahir mati, dan bayi lahir hidup.
- Lampiran Terminologi Kematian Maternal dan Perinatal (repo referensi `satusehat/terminologi/`): masa terjadi kematian ibu (Tabel 1) dan jenis tempat meninggal/bersalin (Tabel 4).
- Postman SATUSEHAT 11, Use Case Kematian Maternal dan Perinatal, untuk kode yang tidak ada di lampiran.
- ICD-MM dan ICD-PM (repo referensi `master-data/terminologi/icd/`), disalin ke `data/terminologi/icd-mm.csv` dan `icd-pm.csv`.

MPDN (Maternal Perinatal Death Notification) adalah pemberitahuan awal kematian ibu dan bayi ke Direktorat Kesehatan Keluarga. Audit (AMP-SR) tidak termasuk di sini.

## Letak di aplikasi

MPDN memakai isian SMPK yang sama di layar pemeriksaan (cara keluar Meninggal). Ada tiga bagian tambahan:

| Bagian | Tampil bila |
| --- | --- |
| Notifikasi kematian ibu (MPDN) | Perempuan umur 10–54 tahun dengan kondisi saat meninggal **Sedang hamil, Bersalin, atau Nifas** (isian SMPK). |
| Riwayat kehamilan ibu (MPDN) | Bagian ibu atau bagian bayi tampil. |
| Notifikasi kematian bayi (MPDN) | Janin atau bayi sampai umur 28 hari, atau umur tidak diketahui. Playbook mendefinisikan kematian neonatal sebagai kematian sebelum 28 hari. |

Isian SMPK yang sudah ada tidak diulang di MPDN. Isian itu adalah:
- tanggal dan jam meninggal;
- tanggal dan jam lahir;
- berat lahir;
- umur kehamilan saat lahir;
- umur ibu;
- kondisi ibu ICD-PM M1–M5;
- lahir mati.

Untuk bayi lahir hidup, umur saat meninggal dalam menit dihitung otomatis dari jam lahir dan jam meninggal.

## Dugaan sebab kematian

Playbook memberi dua cara pengisian. Keduanya didukung:
- **Kelompok saja**, bila sebab belum diketahui sampai kode ICD-10. Ibu memakai GROUP-1 sampai GROUP-9 (ICD-MM). Bayi memakai subkelompok ICD-PM A1–A6, I1–I7, atau N1–N11. Grup A, I, atau N mengikuti huruf pertama subkelompok.
- **Kelompok dan kode ICD-10.** Kode diperiksa harus termasuk kelompok yang dipilih.

Kelainan bawaan diisi kode ICD-PM yang diawali Q.

## Perilaku

- **Galat di bawah kolom:**
  - kode ICD-MM/ICD-PM tidak dikenal atau tidak termasuk kelompok;
  - kode kelainan bawaan bukan Q;
  - APGAR di luar 0–10;
  - panjang badan dan lingkar kepala dengan lebih dari satu angka desimal. Panjang badan dan lingkar kepala dibaca tanpa float, sebagai persepuluhan.
- **Peringatan lunak saat Selesaikan pemeriksaan:**
  - isian inti MPDN ibu atau bayi belum lengkap;
  - lahir hidup tanpa APGAR menit ke-1 atau berat saat meninggal;
  - lahir mati tanpa maserasi;
  - jenis kematian bayi bertentangan dengan isian lahir mati pada SMPK;
  - jumlah partus dan abortus melebihi gravida.

## Perlu konfirmasi

- **Pilihan tanpa kode.** Playbook hanya memberi satu contoh kode, atau menulis "pilihan jawaban dapat disesuaikan". Pilihan berikut belum berkode dan diberi peringatan:
  - lahir mati saat persalinan (intrapartum);
  - maserasi tingkat satu dan tingkat tiga, serta tidak ada maserasi;
  - janin urutan kedua;
  - seksio sesarea;
  - kehamilan kembar;
  - lama tinggal kurang dari 6 bulan.
- **Kode lama tinggal "6 bulan ke atas".** Postman memakai QRI000031, sedangkan teks playbook menulis QRI000030. Aplikasi memakai QRI000031.
- **ICD-MM GROUP-8 (Unknown/undetermined)** tidak punya kode pada berkas sumber. Kelompok ini hanya bisa dipilih tanpa kode detail.
- **Belum dibuat:**
  - nilai komponen APGAR (warna, denyut, refleks, tonus, napas);
  - jenazah tanpa identitas;
  - notifikasi untuk kematian di IGD atau rawat inap/PONED;
  - status notifikasi (Composition interim report) dan pengiriman;
  - tindak lanjut audit AMP-SR.
- **Batas waktu pelaporan dan alur verifikasi Dinkes** tidak dibuat. Aturannya perlu ditetapkan Dinkes, tidak ditebak.
