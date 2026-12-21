# ANC: kepala terhadap PAP dan letak janin (USG)

Bagian "Data kehamilan dan pemeriksaan" pada layanan ANC kini memuat dua isian yang tercatat sebagai kekurangan di `docs/pemetaan-playbook-satusehat.md`:

| Isian | Pilihan | Kode SATUSEHAT (versi 1.1) |
|---|---|---|
| Kepala terhadap PAP | Masuk panggul, Belum masuk panggul | Observation 249111004; nilai 249112006, 62098001 |
| Letak janin (USG) | Intrauteri, Ekstrauteri | Observation 271692001; nilai 398236008, 298109001 |

Pilihan dibaca dari `data/klinis/anc-pemetaan-kode-v11.csv` (kolom `kunci_app`), sehingga tiap pilihan langsung punya kode. Letak janin hanya diisi bila
tindakan USG kehamilan dilakukan; isian letak janin dengan USG "Tidak" ditolak.

Peringatan pada kartu "Perlu ditinjau" (tidak menghalangi penyelesaian): letak janin ekstrauteri tercatat; USG dicatat tetapi letak janin belum diisi.
Aplikasi tidak menetapkan diagnosis kehamilan ektopik.

## Perlu konfirmasi
- Kepala terhadap PAP biasanya bermakna pada trimester III; aplikasi tidak membatasi menurut usia kehamilan.
- Hasil tes HIV, sifilis, dan hepatitis B tetap tidak dicatat (menunggu keputusan Dinkes, daftar-keputusan nomor 6).
