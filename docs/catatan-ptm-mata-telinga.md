# Pemeriksaan mata dan telinga pada skrining PTM

Bagian skrining PTM kini memuat 12 isian pemeriksaan mata dan telinga menurut Playbook SATUSEHAT Skrining PTM (deteksi dini gangguan penglihatan dan
pendengaran) dan contoh payload Postman-nya, dari `data/klinis/ptm-mata-telinga.csv`:

| Isian | Pilihan | Acuan kode |
|---|---|---|
| Tajam penglihatan kanan dan kiri (Snellen tanpa koreksi) | 6/6 sampai 3/60, lalu hitung jari, lambaian tangan, persepsi cahaya, tidak ada persepsi cahaya | LOINC 79882-7, 79883-5; Lampiran PTM Tabel 23 |
| Tajam penglihatan dengan pinhole kanan dan kiri | sama | SNOMED 441841000; interpretasi Lampiran PTM Tabel 21 |
| Shadow test kanan dan kiri | Negatif, Positif | OC000154 |
| Tes berbisik kanan dan kiri | Normal, Gangguan pendengaran | SNOMED 247301006 |
| Serumen impaksi kanan dan kiri | Tidak, Ya | SNOMED 18070006 |
| Otitis media supuratif kronik (congek) kanan dan kiri | Tidak, Ya | SNOMED per telinga |

Pilihan tajam penglihatan ada di `data/klinis/ptm-visus.csv`. Interpretasi pinhole ditulis apa adanya dari Lampiran Terminologi Skrining PTM Tabel 21:
6/12 sampai 6/6 = kelainan refraksi (39021009), 3/60 sampai kurang dari 6/12 = kelainan organik (OI000044). Pilihan di bawah 3/60 tidak ditafsirkan.
Butir ringkasan lama "Skrining indra penglihatan" dan "Skrining indra pendengaran" tetap dipakai untuk kesimpulan petugas.

## Perlu konfirmasi
- Deret pilihan Snellen (6/6, 6/9, 6/12, 6/18, 6/24, 6/36, 6/60, 3/60) adalah deret baku kartu Snellen; Puskesmas yang memakai kartu dengan baris lain (misalnya 6/7,5) perlu memberi tahu.
- Refraksi lanjutan (koreksi lensa sferis dan silinder, tajam penglihatan dekat, kacamata), tenometri, refleks fundus, dan pemeriksaan segmen anterior belum dibuat; biasanya dilakukan dokter atau dirujuk.
- Pemeriksaan telinga dengan OAE/AABR (tuli kongenital) dan garputala (presbikusis) belum dibuat.
- Ambang "tajam penglihatan normal" tidak ditetapkan aplikasi; tindak lanjut ditentukan petugas.
