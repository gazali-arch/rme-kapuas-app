# Catatan Data Kelahiran (SATUSEHAT)

Sumber: Postman `49. Use Case - Data Kelahiran` dan `playbook-data-kelahiran.txt` (rme-kapuas-referensi/satusehat). Kode ada di
`data/poned/kelahiran-satusehat.csv` (berversi 2026.1); kode Go membacanya lewat `Master.Kelahiran`, tidak ada kode di handler.

## Pemetaan dengan isian yang sudah ada (tidak diduplikasi)
| Variabel playbook | Sumber di aplikasi |
|---|---|
| Jam lahir (LOINC 57715-5), BB (8339-4), PB (89269-5), Anak ke (SNOMED 365475008) | `Bayi.Lahir`, `BB`, `PB`, `AnakKe` |
| Golongan darah dan rhesus (883-9, 882-1) | isian bayi `golongan_darah`, `rhesus` |
| Penolong persalinan (OC000013) | catatan persalinan `penolong` |
| Lokasi lahir (72150-6, nilai organization-type 102) | unit Puskesmas |
| Ayah (NFTH), saksi, nama bayi, Surat Keterangan Lahir | `nama_ayah`, `nik_ayah`, `saksi1/2`, `nama_bayi`, SKL yang sudah terbit |

## Isian baru (bagian "kelahiran" di `data/poned/bayi.csv`)
`pelapor_nama`, `pelapor_nik`, `tgl_lapor`, `nik_saksi1`, `nik_saksi2`, `dok_buku_nikah`, `dok_surat_kuasa`, `nomor_trx`.
Tampil di bagian "Perawatan esensial dan data Keterangan Lahir" pada kartu bayi. NIK harus 16 digit; `nomor_trx` harus berawalan
`TRX-` (format `TRX-TahunBulanTanggal-GenerateNumber`), diisi petugas dari balikan Task. Galat tampil per kolom.

## Aturan AGENTS 8B.G.1
`SiapKirimKelahiran` (kelahiran.go) menolak kesiapan bila nama bayi draf. Nama draf: setelah normalisasi (huruf kecil, titik jadi
spasi, spasi ganda dirapikan) diawali token "by" atau "bayi" yang diikuti token tepat "ny" atau "nyonya" ("By. Ny. Sari", "Bayi Ny Sari",
"BY.NY.", "Bayi Nyonya"); nama kosong juga draf. Nama asli seperti "By Nyoman" bukan draf. `SimpanBayi` menolak menyimpan `nomor_trx`
selama nama bayi masih draf, dan menolak mengubah nama kembali menjadi draf saat `nomor_trx` sudah terisi. Kesiapan ini hanya untuk
pengiriman SATUSEHAT; penerbitan SKL tidak diblokir olehnya. Validasi NIK/TRX di `SimpanBayi` hanya untuk nilai yang berubah dari yang
tersimpan, jadi nilai lama (mis. NIK ayah teks bebas) yang dikirim ulang tidak ditolak. Peringatan lunak: SKL belum
terbit, status buku nikah/surat kuasa belum dicatat, lewat 60 hari sejak lahir (UU 24/2013).

## Task akta lahir
SNOMED `444561001` Birth certificate; identifier balikan sistem `http://sys-ids.kemkes.go.id/task/transaction-number`.

## Perlu konfirmasi
- Kode nilai Penolong untuk bidan: Postman hanya memuat `309343006` (Physician Occupation). Kode untuk bidan belum diambil dari sumber.
- Sistem kode `http://terminology.kemkes.go.id` untuk pelapor/saksi/dokumen disalin dari Postman apa adanya.
- Lokasi lahir tetap 102 (Puskesmas); fasilitas lain belum didukung.
- Kolom saksi di Postman memuat NIK; aplikasi hanya mencatat nama dan NIK, tanpa tanggal lahir, alamat, atau telepon yang ada di contoh RelatedPerson.

## Belum dikerjakan
- Pengiriman ke SATUSEHAT (outbox, Patient bayi, Encounter, RelatedPerson, DocumentReference, Bundle, Task): belum ada.
- Integrasi resmi Dukcapil/SIAK lewat SATUSEHAT, termasuk pengambilan NIK bayi dan status akta.
- Unggah berkas buku nikah dan surat kuasa (saat ini hanya status Ada/Tidak ada).
