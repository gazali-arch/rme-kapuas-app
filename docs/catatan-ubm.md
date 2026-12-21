# Catatan Layanan Upaya Berhenti Merokok (UBM)

Sumber:
- Buku Panduan SATUSEHAT (Playbook) UBM v1.1 (repo referensi `satusehat/interoperabilitas/buku-panduan-playbook-ubm-v1-1.pdf`), Lampiran 1–23.
- Juknis Layanan Konseling UBM (repo referensi `juknis/ubm/`).

## Letak di aplikasi

UBM menjadi sub-layanan Kunjungan Sehat (`ubm`), bukan modul terpisah. Petugas mencentang "Upaya berhenti merokok (UBM)" pada daftar layanan, menyimpan, lalu bagian UBM muncul di layar.

## Berkas data

| Berkas | Isi |
| --- | --- |
| `data/klinis/ubm-kode.csv` | 126 pilihan berkode dalam 20 kelompok, masing-masing dengan nomor lampiran, sistem, kode, dan padanan SATUSEHAT. |
| `data/klinis/ubm-isian.csv` | 36 isian dalam 5 bagian: konseling awal, riwayat berhenti, tingkat perilaku, rencana intervensi, monitoring. Jenis isian: angka, pilihan, multi, tanggal. |
| `data/klinis/ubm-interpretasi-satusehat.csv` | Rentang interpretasi skor Fagerstrom (Lampiran 6), kadar CO (Lampiran 7), skor Penn-State (Lampiran 8). |

Batas angka (misalnya batang per hari 0–200) hanya untuk menolak salah ketik. Batas ini bukan ambang klinis.

## Perilaku

- Interpretasi skor dan kadar CO ditampilkan apa adanya dari lampiran. Keputusan konseling dan farmakoterapi tetap oleh petugas.
- Validasi (galat di bawah kolom): angka di luar rentang, pilihan di luar daftar, tanggal tidak wajar, skor Fagerstrom diisi untuk rokok elektronik, atau skor Penn-State diisi untuk rokok konvensional.
- Peringatan lunak di kartu "Perlu ditinjau" (tidak menghalangi penyelesaian):
  - konseling awal belum lengkap (jenis rokok, kesiapan, motivasi);
  - ada gejala yang mengarah TB, dengan saran skrining TB;
  - farmakoterapi dipilih tanpa anjuran obat;
  - pilihan ganda di luar daftar.

## Perlu konfirmasi

- Alur program intensif dan program lanjutan (CAR): jadwal kunjungan ulang belum dibuat. Saat ini hanya isian output program.
- Pemeriksaan kotinin urine dan spirometri belum dibuat.
- Lampiran 18 pilihan "Lainnya" memakai sistem `http://terminology.kemkes.go.id` dengan kode SNOMED `74964007`. Kode disalin apa adanya dari playbook dan perlu dicek ulang saat uji sandbox.
- Label pilihan motivasi (Lampiran 13) dipendekkan agar muat di layar. Kode tetap sesuai lampiran.
- Status merokok PTM (butir 1.4) tetap belum dibuat. Isian UBM tidak menggantikannya.
