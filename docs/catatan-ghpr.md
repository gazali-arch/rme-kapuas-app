# Catatan Gigitan Hewan Penular Rabies (GHPR)

Sumber:
- Postman SATUSEHAT 46, Use Case Zoonosis GHPR/Rabies (repo referensi `satusehat/postman/46. Use Case - Zoonosis- Gigitan Hewan Penular Rabies (GHPR)-Rabies.postman_collection.json`). Semua kode diambil dari sini.
- Playbook Zoonosis GHPR/Rabies (`satusehat/interoperabilitas/teks/playbook-zoonosis-gigitan-hewan-penular-rabies-ghpr-rabies.txt`). Isinya hanya latar belakang; tidak memuat kode, kategori luka, atau indikasi VAR/SAR.
- Juknis atau PNPK rabies tidak ada di repo referensi, sehingga tidak ada ambang atau aturan klinis yang dipakai.

## Letak di aplikasi

Bagian **Gigitan hewan penular rabies (GHPR)** ada di layar pemeriksaan, sesudah bagian HIV. Bagian ini tertutup bila kosong dan terbuka bila ada isian. Isian disimpan sebagai bagian `ghpr` dengan awalan `ghpr_`.

Data: `data/klinis/ghpr-isian.csv` (23 isian) dan `data/klinis/ghpr-kode.csv` (40 pilihan atau kode). Kode: `internal/modules/rajal/ghpr.go`.

| Bagian | Isian |
| --- | --- |
| Anamnesis | hewan penggigit, hewan diprovokasi, tanggal pernah digigit sebelumnya, pernah VAR sebelumnya, pekerjaan, keluhan (nyeri luka, pusing, demam), cuci luka mandiri (ya/tidak, waktu, kategori waktu) |
| Skrining luka | lokasi luka, kategori luka, luka lebih dari satu, waktu kejadian gigitan, alamat kejadian |
| Tindakan dan imunisasi VAR | cuci luka di fasyankes, SAR diberikan, VAR diberikan, VAR ke-1 (Hari 0), ke-2 (Hari 7), ke-3 (Hari 21-28), lokasi suntik, vaksin, nomor lot, tanggal kedaluwarsa |
| Variasi kasus | waktu kematian |

Jadwal VAR disalin dari nama request Postman 46 ("VAR ke 1 (Hari 0) - dosis 1" dan "dosis 2", "VAR ke 2 (Hari 7) - dosis 3", "VAR ke 3 (Hari 21-28) - dosis 4"). Aplikasi tidak menetapkan siapa yang perlu VAR.

## Perilaku

- **Galat di bawah kolom:** pilihan di luar daftar, tanggal atau jam tidak valid, cuci luka mandiri atau waktu kematian lebih awal dari waktu gigitan, isian VAR (ke, vaksin, lot, kedaluwarsa, lokasi suntik) tanpa VAR diberikan, teks melebihi batas (alamat 200, lot 40 karakter).
- **Peringatan lunak saat Selesaikan pemeriksaan** (hanya bila bagian GHPR diisi; tidak memblokir): hewan, waktu gigitan, lokasi luka, kategori luka, cuci luka di fasyankes belum diisi; VAR diberikan tanpa urutan; VAR dan SAR belum dicatat; diagnosis Z20.3 belum ada.
- Aplikasi tidak menyarankan kategori luka, indikasi VAR atau SAR. Sumber tidak menuliskannya.

## Perlu konfirmasi

Pilihan berikut dibiarkan tanpa kode dan ditandai "perlu konfirmasi" pada kolom sumber di `ghpr-kode.csv`:
- hewan Anjing, Kucing, Hewan lain (Postman 46 hanya memuat Monyet);
- kategori luka 1 dan 2 (Postman 46 hanya memuat kategori 3, TK000120). Label 1 dan 2 dipakai sebagai pilihan catat tanpa definisi;
- kategori waktu cuci luka "12 jam atau lebih" (hanya "<12 jam", TK000124, yang ada);
- pekerjaan lain, lokasi luka lain, vaksin lain;
- "Pernah VAR sebelumnya": Postman 46 hanya punya GET Immunization tanpa isian;
- nilai Ya/Tidak dikirim sebagai valueBoolean, tanpa kode;
- alamat kejadian: Postman memakai Location dengan kode wilayah administratif (provinsi sampai desa). Aplikasi baru mencatat teks bebas.

## Belum dibuat

- Pembuatan resource dan pengiriman ke SATUSEHAT (Observation, QuestionnaireResponse Q0028, Immunization, Procedure).
- Jadwal VAR lanjutan otomatis (pengingat hari 7 dan 21-28) dan pemantauan kelengkapan seri VAR antar kunjungan.
- Peresepan dan pengeluaran SAR (MedicationRequest, MedicationDispense, MedicationAdministration; KFA 93001637 dan 91000705 sudah ada di kelompok `ref_sar`), tanpa dosis.
- Riwayat VAR dari SATUSEHAT (GET Immunization).
- Rawat inap, kondisi saat keluar, dan cara keluar khusus rabies; dipakai bagian akhir pemeriksaan yang sudah ada.
- Laporan atau pelaporan kasus GHPR ke program zoonosis.
