# MTBS: pertanyaan kuesioner SATUSEHAT dan kode klasifikasi tambahan

Bahan: koleksi Postman SATUSEHAT "12. Use Case - MTBS Prioritas" (QuestionnaireResponse Q0011 bayi muda dan Q0027 balita, serta Observation klasifikasi
per bagian). "Hasil pemeriksaan" pada kuesioner adalah rujukan ke Observation klasifikasi yang sudah dicatat aplikasi (klasifikasi dan warna per bagian).
Yang belum ada adalah beberapa pertanyaan Ya atau Tidak; kini ditambahkan dari `data/klinis/mtbs-pertanyaan.csv`:

| Bagian | Pertanyaan | Butir kuesioner |
|---|---|---|
| Diare (bayi muda) | Bayi diare | Q0011 3.1.1 |
| Berat badan dan masalah pemberian minum | Ibu HIV positif dan tidak menyusui | Q0011 6.1 |
| Batuk dan/atau sukar bernapas | Anak batuk dan/atau sukar bernapas | Q0027 2.1.1 |
| Diare | Anak diare | Q0027 3.1.1 |
| Demam dan malaria | Anak demam; pemeriksaan malaria dilakukan | Q0027 4.1.1 dan 4.1.1.1 |
| Campak | Anak campak saat ini | Q0027 5.1.1 |
| Status pertumbuhan | Anak berumur kurang dari 2 tahun | Q0027 9.1.1 |

Pertanyaan tampil pada kolom "Diperiksa". Bila bagian ditandai diperiksa dan pertanyaannya belum dijawab, muncul peringatan lunak saat menyelesaikan pemeriksaan.

Tambahan kode:
- `mtbs-domain.csv` kolom `kode_observasi`: kode Observation klasifikasi tiap bagian (misalnya OC000089 status kegawatan, OC000091 batuk). Status pertumbuhan memakai Observation z-score, jadi kosong.
- `mtbs-padanan-satusehat.csv`: 7 klasifikasi yang tidak ada di lampiran kini berkode dari contoh payload Postman (kolom `sumber`): Penyakit sangat berat (OV000137), Batuk bukan pneumonia (OV000288), Infeksi bakteri berat (OV000134), Ikterus berat (OV000179), Tidak anemia (SNOMED 860635002), dan dua klasifikasi berat badan bayi muda (OV000202, OV000204).

## Perlu konfirmasi
- Kode dari contoh Postman belum diverifikasi terhadap lampiran resmi. Klasifikasi lain yang tidak muncul di contoh (gagal jantung paru, pneumonia, anemia berat, dan lainnya) tetap tanpa kode.
- Contoh Postman bayi muda memakai OV000185 untuk "Diare dehidrasi ringan/sedang", sedangkan lampiran memakai OV000215. Aplikasi mengikuti lampiran.
- Klasifikasi aplikasi "Penyakit Sangat Berat/Infeksi Bakteri Berat" (bayi muda) dipetakan ke OV000134 "Infeksi bakteri berat" seperti contoh Postman.
- Pertanyaan "Ibu HIV positif dan tidak menyusui" menyangkut status HIV ibu (data sensitif). Disimpan di rekam medis bayi seperti isian MTBS HIV lain; tidak tampil pada Portal Pasien, kader, atau laporan publik.
