# Rujukan terstruktur (Playbook SATUSEHAT Rujukan Pasien)

Bagian "Prognosis, tindak lanjut, dan cara keluar" pada layar pemeriksaan kini memuat lima isian rujukan di samping "Tujuan rujukan" (teks bebas yang
dipakai Surat Rujukan):

| Isian | Pilihan | Kode SATUSEHAT |
|---|---|---|
| Jenis rujukan | 6 jenis (rawat jalan, rawat inap, rawat darurat, maternal, neonatal, non medis) | `ServiceRequest.code` (Lampiran Rujukan Tabel 1) |
| Prioritas rujukan | Rutin, Segera, Sangat segera, Darurat | `ServiceRequest.priority` (FHIR: routine, urgent, asap, stat) |
| Kelompok layanan yang dituju | 24 kelompok | Lampiran Rujukan Tabel 4 (TK000563 sampai TK000586) |
| Transportasi rujukan | 6 jenis | `ServiceRequest.locationCode` (Tabel 2) |
| Alasan rujukan | teks, paling banyak 300 karakter | deskripsi `CarePlan` rujukan |

Pilihan dimuat dari `data/klinis/rujukan-kode-satusehat.csv`. Rencana rawat (`CarePlan.category`, Tabel 3) tidak diisi petugas: diturunkan dari jenis
rujukan lewat kolom `kunci_app` pada baris kategori rencana. Rujukan non medis tidak punya rencana rawat.

Peringatan lunak saat menyelesaikan pemeriksaan (hanya bila rencana tindak lanjut diawali "Rujuk" atau cara keluar "Rujuk"): jenis rujukan belum dipilih, alasan
rujukan belum diisi, dan jenis rujukan tidak cocok dengan rencana "Rujuk ke rawat inap". Aplikasi tidak menentukan perlu atau tidaknya merujuk.

## Perlu konfirmasi
- Pasangan jenis rujukan dengan rencana rawat (rawat jalan ke rencana rawat jalan, dan seterusnya) disimpulkan dari urutan lampiran dan contoh payload Postman Rujukan; belum ada tabel resmi yang menyatakannya.
- Kata prioritas ("Rutin", "Segera", "Sangat segera", "Darurat") adalah terjemahan nilai standar FHIR (`routine`, `urgent`, `asap`, `stat`), bukan istilah lampiran. Contoh Postman memakai `stat` untuk rujukan darurat.
- "Tujuan rujukan" masih teks bebas. Pengiriman ke SATUSEHAT memerlukan faskes tujuan sebagai organisasi (ID SATUSEHAT) dan pencarian kandidat faskes (Task); itu menunggu akun sandbox.
- Spesialisasi tujuan (`performerType`) dan informasi pendukung (anamnesis, pemeriksaan fisik, penunjang) belum dibuat sebagai isian; data klinis yang sudah ada di pemeriksaan dapat dirujuk saat bridging.
- Isian ini belum muncul pada Surat Rujukan PDF.
