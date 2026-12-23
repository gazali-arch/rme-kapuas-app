# Catatan Antraks (Anthrax)

Sumber:
- Postman SATUSEHAT 47, Use Case Anthrax (repo referensi `satusehat/postman/47. Use Case - Anthrax.postman_collection.json`). Semua kode diambil dari sini.
- Repo referensi tidak memuat playbook teks atau juknis antraks, sehingga tidak ada definisi kasus, ambang, atau aturan klinis yang dipakai.

## Letak di aplikasi

Bagian **Antraks (anthrax)** ada di layar pemeriksaan, sesudah bagian GHPR. Bagian ini tertutup bila kosong dan terbuka bila ada isian. Isian disimpan sebagai bagian `anthrax` dengan awalan `anthrax_`.

Data: `data/klinis/anthrax-isian.csv` (26 isian) dan `data/klinis/anthrax-kode.csv` (50 pilihan atau kode). Kode: `internal/modules/rajal/anthrax.go`.

| Bagian | Isian |
| --- | --- |
| Anamnesis | pekerjaan, keluhan (eskar, sakit kepala, demam), waktu mulai eskar, waktu mulai keluhan penyerta, lokasi eskar |
| Faktor risiko antraks (Questionnaire Q0047) | kontak hewan sakit atau mati mendadak (+ jenis hewan, jenis kontak), kontak produk hewan (+ jenis hewan, jenis kontak), pupuk kandang, mengolah tanah, mengunjungi atau tinggal di daerah kasus kematian hewan |
| Riwayat antibiotik | antibiotik yang pernah diminum, waktu mulai, dosis dan aturan (teks) |
| Pemeriksaan fisik | eskar (+ lokasi), ascites, limfadenopati aksila, edema skrotum, suara napas vesikular, ronki atau mengi, ekspirasi memanjang |
| Variasi kasus | waktu kematian |

Kelompok `ref_*` di `anthrax-kode.csv` hanya menyimpan kode rujukan dari Postman 47 untuk pekerjaan berikutnya (antibiotik, pemeriksaan fisik, diagnosis A22.0, rujukan, tatalaksana, 10 kode laboratorium, 6 kode radiologi). Kelompok ini tidak muncul sebagai pilihan di layar.

## Perilaku

- **Galat di bawah kolom:** pilihan di luar daftar, tanggal atau jam tidak valid, waktu kematian lebih awal dari waktu mulai eskar, jenis hewan atau jenis kontak tanpa jawaban Ya pada pertanyaan induknya, lokasi eskar tanpa eskar ditemukan, waktu atau dosis antibiotik tanpa antibiotik, dosis lebih dari 200 karakter.
- **Peringatan lunak saat Selesaikan pemeriksaan** (hanya bila bagian antraks diisi; tidak memblokir): ada pertanyaan faktor risiko belum dijawab, jenis hewan atau jenis kontak belum dipilih padahal dijawab Ya, tidak ada temuan fisik yang dicatat, eskar ditemukan tanpa lokasi, diagnosis A22.0 belum ada.
- Aplikasi tidak menyarankan diagnosis, definisi kasus, atau pengobatan. Sumber tidak menuliskannya. Peringatan A22.0 hanya mencocokkan kode yang dipakai contoh Postman 47.
- Bagian ini data zoonosis, bukan HIV atau TB, jadi tanpa masking khusus. Pola GHPR tidak membuat catatan akses tersendiri; setiap simpan bagian tercatat sebagai `UPDATE pemeriksaan anthrax` di jejak audit lewat `Store.edit`, sama seperti bagian lain.

## Perlu konfirmasi

Pilihan berikut dibiarkan tanpa kode dan ditandai "perlu konfirmasi" pada kolom sumber di `anthrax-kode.csv`:
- jenis hewan Sapi, Kambing, Kerbau, Hewan lain (Postman 47 hanya memuat Domba, SNOMED 125099002);
- jenis kontak lain (Postman 47 hanya memuat "Killing of animals", SNOMED 248011008, dipakai untuk kontak hewan dan produk hewan);
- pekerjaan lain (hanya Pekerja peternakan);
- lokasi eskar lain (hanya Wajah dan Tangan kanan);
- antibiotik lain (hanya amoxicillin 100 mg/mL sirup kering, KFA 93000256);
- label Indonesia pada pilihan berkode ("Membunuh hewan", "Pekerja peternakan", dst.) adalah terjemahan dari display di Postman; kodenya tidak diubah;
- nilai Ya/Tidak dikirim sebagai valueBoolean, tanpa kode; temuan fisik bernilai kode (eskar, ascites, limfadenopati aksila, suara napas vesikular) dicatat sebagai Ya/Tidak, nilai SNOMED-nya ada di kelompok `ref_fisik`;
- keluhan utama dan keluhan penyerta memakai kategori Condition berbeda di Postman 47 (chief-complaint untuk eskar, problem-list-item untuk lainnya). Aplikasi menyimpan satu daftar keluhan; pemisahan kategori dilakukan saat pengiriman.

## Belum dibuat

- Pembuatan resource dan pengiriman ke SATUSEHAT (Observation, Condition, QuestionnaireResponse Q0047, MedicationStatement).
- Pemeriksaan penunjang (laboratorium LCS, Gram, IgG, titer, PCR, kultur; radiologi toraks, CT, MRI, abdomen, USG). Kode ada di kelompok `ref_lab` dan `ref_radiologi`; hasil lewat modul lab dan radiologi yang sudah ada.
- Peresepan, pengeluaran, dan pemberian obat injeksi (MedicationRequest, MedicationDispense, MedicationAdministration, Procedure Farmasi), pengkajian resep, rujukan rumah sakit, kondisi saat keluar, dan cara keluar; dipakai bagian akhir pemeriksaan yang sudah ada.
- Pelaporan kasus ke program zoonosis dan penyelidikan epidemiologi.
- Validasi saat simpan (menolak kiriman dengan galat per isian): cabang `fix/validasi-simpan-bagian` (`internal/modules/rajal/validasi_simpan.go`) belum ada di `origin/main`. Setelah cabang itu digabung, tambahkan `"anthrax": "antraks (anthrax)"` ke `bagianSakit` dan `case "anthrax": errs = c.ValidasiAnthrax(single, multi)` ke `PeriksaSimpan`. `ValidasiAnthrax` sudah memakai tanda tangan yang sama dengan `ValidasiGHPR`.
