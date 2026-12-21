# Riwayat dan faktor risiko PTM pada skrining PTM

Bagian skrining PTM (Kunjungan Sehat sub-layanan "Skrining PTM", dan layanan PTM atau Lansia di Pustu) kini memuat 10 pertanyaan kuesioner
"Faktor Risiko PTM" SATUSEHAT (Questionnaire Q0013), dari `data/klinis/ptm-faktor-risiko.csv`:

| Butir | Pertanyaan | Jawaban |
|---|---|---|
| 1.1 | Pernah merokok | Ya, Tidak |
| 1.2 | Rata-rata jumlah batang rokok per hari | angka 1–200 |
| 1.3 | Lama merokok (tahun) | angka 0–90 |
| 1.5 | Terpapar asap rokok orang lain dalam 1 bulan terakhir | Tidak, Ya tidak setiap hari, Ya setiap hari |
| 1.6 | Menambahkan gula lebih dari 4 sendok makan sehari | sama |
| 1.7 | Menggunakan garam lebih dari 1 sendok teh sehari | sama |
| 1.8 | Makanan yang diolah dengan minyak lebih dari 5 sendok makan sehari | sama |
| 1.9 | Makan sayur dan atau buah kurang dari 5 porsi sehari | sama |
| 1.10 | Aktivitas fisik kurang dari 30 menit sehari atau 150 menit seminggu | sama |
| 1.11 | Konsumsi alkohol dalam 1 bulan terakhir | sama |

Kode jawaban: Tidak `QRI000014`, Ya tidak setiap hari `QRI000015`, Ya setiap hari `QRI000016` (CodeSystem clinical-term Kemenkes). Rentang angka adalah
pemeriksaan kewajaran penulisan, bukan ambang klinis. Aplikasi hanya mencatat jawaban dan tidak menghitung skor risiko.

Peringatan lunak (tidak menghalangi penyelesaian): faktor risiko belum ditanyakan sama sekali; pernah merokok tetapi jumlah batang atau lama merokok kosong.

## Perbaikan: peringatan lunak tampil di layar Kunjungan Sehat

Peringatan lunak nifas dan neonatus (PR #217) ternyata hanya dipasang pada alur penyelesaian pemeriksaan sakit, sehingga **tidak pernah tampil** pada
Kunjungan Sehat. Kini layar Kunjungan Sehat menampilkan kartu "Perlu ditinjau" berisi peringatan nifas, neonatus, dan faktor risiko PTM selama kunjungan
belum dikunci. Kartu ini tidak menghalangi penyelesaian.

## Perlu konfirmasi
- Butir 1.4 "Status merokok" (LOINC 72166-2, jawaban SNOMED) tidak dibuat sebagai isian: playbook hanya memperlihatkan satu jawaban (Non-smoker, 8392000). Pilihan lain belum terbaca.
- Pilihan ketiga "Ya, setiap hari" (`QRI000016`) terpotong di PDF playbook dan diambil dari contoh payload Postman Skrining PTM.
- Postman memakai `QRI000026` ("Tidak makan sayur dan atau buah kurang dari 5 porsi") untuk butir 1.9, sedangkan playbook memakai pilihan yang sama dengan butir lain. Aplikasi mengikuti playbook.
- Bentuk kuesioner untuk lansia (playbook Geriatri) belum dibandingkan.
