# Catatan persetujuan pada rekam medis lintas Puskesmas

Dasar: Permenkes 24/2022 Pasal 33-34 (ringkasan di `docs/catatan-consent-satusehat.md`).

## Keputusan (Zali, pemilik)

Membuka rekam medis lintas Puskesmas harus mencatat persetujuan pasien, atau keluarga terdekat bila pasien tidak cakap, kecuali gawat darurat. Alasan teks bebas diganti pilihan baku karena teks bebas bisa memuat nama penyakit dan audit_logs tidak dapat diubah.

## Perilaku

Rute `POST /rme/poli/rm-lintas` (kode: `internal/modules/rajal/rekam_medis.go`, `dasar_lintas.go`; layar: `templates/pages/rm_pasien.html`).

| Dasar (`dasar`) | Kolom wajib | Kolom opsional |
| --- | --- | --- |
| `PERSETUJUAN_PASIEN` | `bentuk`: `TERTULIS` atau `ELEKTRONIK` | - |
| `PERSETUJUAN_KELUARGA` | `bentuk`, `hubungan`: `SUAMI_ISTRI`, `ANAK_DEWASA`, `ORANG_TUA`, `SAUDARA_KANDUNG`, `AHLI_WARIS` | - |
| `GAWAT_DARURAT` | - | `catatan` (maks 100 karakter) |

- Dasar kosong atau di luar pilihan, bentuk atau hubungan wajib yang kosong, dan catatan lebih dari 100 karakter ditolak dengan 422 dan pesan per kolom. Isian sah tetap terpilih di formulir. Rincian Puskesmas lain tetap tertutup dan tidak ada entri audit.
- Audit tetap bertipe `VIEW_CROSS_FACILITY_RECORD`, dengan pelaku, peran aktif, unit, dan target pasien seperti sebelumnya. Target berisi kode baku saja, mis. `pasien=P-0008 dasar=PERSETUJUAN_KELUARGA bentuk=TERTULIS hubungan=ANAK_DEWASA`. Tidak ada migrasi DB.
- `catatan` hanya tampil di layar pada pembukaan itu. Catatan tidak disimpan dan tidak masuk audit. Formulir memperingatkan agar tidak menulis nama penyakit atau diagnosis.
- Hak akses tidak berubah (`IzinPeriksa`). Pustu tetap tidak melihat kunjungan di luar desa penugasan, dan pembukaan tanpa rincian yang terbuka tetap tidak dicatat.
- Entri audit lama berformat `alasan=...` tetap ada dan tidak diubah.

## Batas

- Aplikasi mencatat bahwa petugas menyatakan persetujuan ada. Aplikasi tidak menyimpan berkas persetujuan, tidak memverifikasinya, dan tidak membuktikan hubungan keluarga.
- Pilihan "Gawat darurat" bisa dipilih siapa pun yang berhak membuka, tanpa pemeriksaan klinis. Pengawasan lewat audit.
- Belum dikerjakan: persetujuan administrasi/asuransi (Pasal 34 ayat 7) dikerjakan agen lain di Loket. Mekanisme akses gawat darurat SSRME SATUSEHAT belum diketahui, jadi tidak ada integrasi.
