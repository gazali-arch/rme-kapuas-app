# Pencatatan KIPI pada layanan imunisasi

Layanan imunisasi pada Kunjungan Sehat kini punya bagian "KIPI (kejadian ikutan pasca imunisasi)", mengikuti contoh Postman SATUSEHAT Imunisasi
("Imunisasi Disertai dengan KIPI oleh Nakes" dan "oleh Pasien"):

| Isian | Isi | Acuan SATUSEHAT |
|---|---|---|
| Status KIPI | Tidak ada KIPI, KIPI terpantau nakes, KIPI dilaporkan pasien atau keluarga | `Immunization.reaction.reported` (false untuk terpantau nakes, true untuk dilaporkan pasien) |
| Waktu kejadian | tanggal dan jam, tidak boleh di masa depan | `Immunization.reaction.date` |
| Gejala | 58 gejala dari `data/klinis/kipi-gejala-satusehat.csv` (boleh lebih dari satu) | Observation LOINC 31044-1, nilai kode gejala |
| Keterangan | teks, paling banyak 300 karakter | |

Peringatan pada kartu "Perlu ditinjau" (tidak menghalangi penyelesaian): gejala dipilih tanpa status KIPI; KIPI tercatat tetapi gejala atau waktu belum
diisi; pengingat menangani dan melaporkan sesuai pedoman surveilans KIPI.

Aplikasi tidak menilai berat ringan atau kausalitas KIPI.

## Perlu konfirmasi
- KIPI yang dilaporkan beberapa hari setelah imunisasi sebaiknya dicatat pada kunjungan baru yang merujuk imunisasi sebelumnya; saat ini KIPI dicatat pada kunjungan imunisasi yang sama.
- Alur pelaporan KIPI ke Dinkes (formulir KIPI, KIPI serius) belum dibuat dan perlu ditetapkan pengelola program imunisasi.
- Kategori imunisasi (`reasonCode`, misalnya IM-Dasar dan IM-Ideal) dan rute pemberian belum dicatat; kode lengkap Tabel 4 lampiran imunisasi tidak terbaca utuh.
