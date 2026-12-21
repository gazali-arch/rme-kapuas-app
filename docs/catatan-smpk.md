# Catatan Sertifikat Medis Penyebab Kematian (SMPK)

Sumber:
- Postman SATUSEHAT 48, Use Case SMPK (repo referensi `satusehat/postman/`). Ini sumber utama variabel dan kode, karena isi playbook SMPK hanya pengantar.
- Pedoman Penulisan SMPK 2022, Badan Litbangkes (repo referensi `juknis/kematian/`). Dipakai untuk label pilihan, urutan penyebab I.a sampai I.d, dan cara menulis umur saat meninggal.
- ICD-PM (repo referensi `master-data/terminologi/icd/icd-pm-kematian-perinatal.xlsx`), untuk kondisi ibu M1 sampai M5.

## Letak di aplikasi

Isian SMPK ada di layar pemeriksaan, di dalam bagian 8 (Prognosis, tindak lanjut, dan cara keluar). Isian muncul setelah cara keluar **Meninggal** dipilih dan bagian 8 disimpan. Isian disimpan sebagai bagian `smpk` pada pemeriksaan yang sama.

Bagian yang tampil menyesuaikan pasien:
- **Kematian perempuan** hanya untuk perempuan umur 10–54 tahun (Pedoman butir 9).
- **Data kelahiran (janin dan bayi)** untuk umur sampai 28 hari, atau bila tanggal lahir tidak diketahui. Pedoman 5.2.2 hanya mewajibkannya untuk umur 0–6 hari, sehingga peringatan SMPK hanya untuk 0–6 hari. Batas 28 hari mengikuti notifikasi kematian bayi (MPDN, lihat `docs/catatan-mpdn.md`).
- Informasi kematian, penyebab kematian, data medis lainnya, dan penyebab eksternal selalu tampil.

Umur saat meninggal dihitung otomatis menurut Pedoman butir 8: kurang dari 24 jam dalam jam, kurang dari 1 bulan dalam hari, 1–11 bulan dalam bulan, 1 tahun ke atas dalam tahun, dibulatkan ke bawah.

## Berkas data

| Berkas | Isi |
| --- | --- |
| `data/klinis/smpk-isian.csv` | 47 isian dalam 6 bagian, dengan kode Observation SATUSEHAT tiap isian (LOINC, SNOMED, atau TK kemkes). |
| `data/klinis/smpk-kode.csv` | 39 pilihan berkode: ya/tidak, cara mati, tempat kejadian, kondisi saat meninggal, kembar, kondisi ibu ICD-PM, dasar diagnosis, satuan selang waktu. |

Batas angka (misalnya berat lahir 100–7000 gram) hanya untuk menolak salah ketik. Batas ini bukan ambang klinis.

## Perilaku

- **Galat di bawah kolom:**
  - tanggal sesudah hari ini;
  - kode ICD-10 tidak dikenal;
  - selang waktu tanpa satuan, atau sebaliknya;
  - tanggal kejadian, tanggal operasi, atau waktu lahir sesudah waktu meninggal;
  - tanggal operasi diisi padahal operasi = Tidak.
- **Peringatan lunak saat Selesaikan pemeriksaan** (tidak menghalangi), hanya bila cara keluar Meninggal:
  - waktu meninggal, cara mati, penyebab I.a, atau dasar diagnosis belum diisi;
  - penyebab belum berkode ICD-10;
  - urutan I.a sampai I.d berlubang;
  - cara mati karena penyebab luar tanpa uraian atau tempat kejadian;
  - operasi tanpa tanggal atau alasan;
  - bagian perempuan atau perinatal belum diisi;
  - pilihan yang belum punya kode SATUSEHAT.

## Perlu konfirmasi

- **Pilihan tanpa kode SATUSEHAT.** Contoh Postman hanya memuat sebagian kode. Pilihan berikut belum berkode dan tidak ditebak:
  - cara mati: Wabah penyakit, Kriminalitas, Bunuh diri, Lainnya;
  - tempat kejadian: semua selain Rumah dan Jalan raya;
  - kondisi saat meninggal: Sedang hamil, Bersalin, Tidak sedang hamil;
  - kembar: Ya, kembar dua dan Ya, kembar lebih dari dua.

  Kode ini perlu dimintakan ke Kemenkes atau dicek saat uji sandbox.
- **Jalan raya** memakai kode SNOMED 272509006 (Freeway) dari contoh kasus 3 Postman. Padanan label ini perlu dicek.
- **Penanda tangan SMPK.** Saat ini SMPK ditandatangani bersama pemeriksaan (PIN saat Selesaikan pemeriksaan). Pedoman meminta dokter jaga atau DPJP. Perlu keputusan apakah SMPK punya tanda tangan sendiri dan surat cetak (Typst ber-QR).
- **Belum dibuat:**
  - SMPK untuk kematian di IGD dan rawat inap/PONED (data tersimpan di Rawat, bukan di pemeriksaan rawat jalan);
  - jenazah tanpa identitas dan WNA (NIK sementara atau paspor);
  - rencana pemulasaran;
  - lama dirawat;
  - kode Final UCoD oleh petugas pengkode;
  - pengiriman Composition SMPK.
- Kondisi lain yang berkontribusi dibatasi 2 baris. Postman memberi contoh sampai 7 baris.
