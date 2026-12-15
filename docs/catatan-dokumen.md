# Catatan PDF resmi ber-QR (Typst)

Rujukan: AGENTS 1 (Typst CLI dari Go, semaphore 4–8), 5 (modul cetak terpusat, template baku berversi, QR verifikasi
pada setiap PDF resmi), 8B.E (QR publik dua lapis, nama tersamar, rincian dengan PIN 4 angka).

## Yang dibuat (tahap 1)

- `internal/platform/typst`: menjalankan `typst compile` di direktori sementara (dihapus sesudahnya), font lokal dari
  `static/fonts` saja (`--ignore-system-fonts`), batas waktu 30 detik, jumlah proses serentak `APP_TYPST_MAKS`
  (bawaan 4, dibatasi 1–8). Program dicari di `APP_TYPST_BIN` atau PATH.
- `internal/platform/qrsvg`: kode QR (koreksi M) sebagai SVG untuk disisipkan ke PDF.
- `templates/typst/keterangan_lahir.typ` (versi `keterangan_lahir 2026.1`): Keterangan Lahir format Buku KIA 2024,
  kop dari data Puskesmas, QR dan PIN verifikasi, keterangan tanda tangan elektronik (PIN) dan sidik SHA-256.
  Isi masuk lewat `data.json` sebagai teks biasa, tidak dievaluasi sebagai markup.
- Unduhan **PDF resmi (ber-QR)** di halaman Keterangan Lahir (`/rme/ranap/{rid}/skl/{idx}/pdf`, izin UGD/Ranap/
  PONED); dicatat `PRINT_CERT` di audit log. Bila Typst belum terpasang, kembali ke halaman cetak HTML dengan pesan.
- Verifikasi publik `/public/verify-qr/{kode}`: lapis pertama status, nomor, faskes, penandatangan, nama tersamar;
  lapis kedua (POST PIN 4 angka yang tercetak pada surat) rincian isi. PIN salah 5 kali per dokumen: diblokir
  15 menit. Form "Cek Keaslian Dokumen" di beranda juga mengenali kode ini.
- Kode verifikasi (128 bit) dan PIN = HMAC-SHA256 nomor dokumen dengan kunci `APP_DOKUMEN_KEY` (tanpa tabel baru).
  Bila kosong: diturunkan dari `APP_TOTP_KEY` dengan label terpisah; di lingkungan uji kunci uji tetap.
- Image Docker memuat Typst 0.15.1 (image resmi dipatok digest); CI memasang Typst untuk menguji PDF sungguhan.

## Tahap 2: Hasil Laboratorium

- `templates/typst/hasil_lab.typ` (versi `hasil_lab 2026.1`): kop Puskesmas, identitas pasien (NIK tersamar), dokter
  peminta, tabel pemeriksaan (hasil, satuan, nilai rujukan menurut jenis kelamin, keterangan Rendah/Tinggi/Kritis,
  kode LOINC), penanda nilai kritis, catatan, validator dan waktu validasi, QR dan PIN verifikasi, sidik SHA-256.
- Unduhan **PDF resmi (ber-QR)** di layar hasil yang sudah divalidasi (`/rme/lab/{vid}/pdf`, izin laboratorium);
  audit `PRINT_CERT`. Nomor dokumen `LAB/<kode Puskesmas>/<no. kunjungan>/<tahun>` tampil di layar hasil.
- Verifikasi publik memakai alamat yang sama: lapis pertama tanpa nama asli dan tanpa nilai hasil; lapis kedua (PIN)
  menampilkan nama, tanggal, validator, dan hasil per pemeriksaan.

## Tahap 3: Surat Keterangan Sehat

- Dasar: KMK HK.01.07/MENKES/84/2026 (Juknis CKG): "Untuk mendapatkan Surat Keterangan Sehat, pemohon diberikan paket
  pelayanan CKG". Surat diterbitkan dari kunjungan CKG yang sudah selesai dan ditandatangani **dokter**, dengan
  tanda tangan sah dan **tanpa hasil tidak normal** (termasuk skrining geriatri lansia). Selain itu tombol tidak tampil
  dan unduhan menolak dengan pesan.
- `templates/typst/keterangan_sehat.typ` (versi `keterangan_sehat 2026.1`): identitas (NIK tersamar), tanggal CKG,
  tinggi badan, berat badan, tekanan darah, kesimpulan SEHAT, dokter pemeriksa, QR + PIN, sidik tanda tangan CKG.
  Tidak memuat diagnosis atau hasil laboratorium.
- Unduhan `/rme/poli/periksa/{vid}/surat-sehat` (izin pemeriksaan; audit `PRINT_CERT`). Nomor
  `SKS/<kode Puskesmas>/<no. kunjungan>/<tahun>` tampil di layar CKG. Isi surat berasal dari pemeriksaan yang
  terkunci, sehingga sidik tanda tangan pemeriksaan sekaligus membuktikan isi surat; tidak ada tabel baru.

## Tahap 4: Surat Rujukan (susunan PCare)

- Dasar susunan: contoh lembar cetak rujukan PCare BPJS Kesehatan dari Zali (Desember 2026; berkasnya dihapus dari repo
  referensi karena lapisan teksnya masih memuat data pasien walau sudah dicoret). Urutan isi
  sama: nama FKTP dan kabupaten, "Kepada Yth." tujuan rujukan, nama, umur dan tanggal lahir, No. Kartu BPJS, status
  (Utama/Tanggungan), jenis kelamin, diagnosa, "Telah diberikan", kalimat penutup, "Salam sejawat", dan dokter.
- Barcode BPJS pada lembar PCare **tidak dipakai**; tempatnya diganti QR verifikasi RME + PIN. Barcode PCare berisi
  nomor rujukan BPJS, yang baru ada setelah bridging PCare tersambung.
- Syarat terbit: pemeriksaan selesai, ditandatangani **dokter atau dokter gigi** dengan tanda tangan sah, rencana tindak
  lanjut `Rujuk ke FKRTL`, dan tujuan rujukan terisi. Selain itu tombol tidak tampil dan unduhan menolak dengan pesan.
- **Masa berlaku 90 hari (3 bulan)** sejak tanggal rujukan (ditetapkan Zali). Tanggal "Berlaku sampai" tercetak di
  surat dan tampil di verifikasi publik lapis kedua.
- Daftar FKRTL tujuan disediakan BPJS dan baru tersambung lewat bridging. Bridging BPJS (PCare), SISRUTE, dan
  SATUSEHAT memakai akun **masing-masing Puskesmas**, bukan akun Dinkes. Sebelum bridging, tujuan rujukan diketik bebas.
- Nomor internal `RJK/<kode Puskesmas>/<no. kunjungan>/<tahun>`. Unduhan `/rme/poli/periksa/{vid}/surat-rujukan`
  (izin pemeriksaan; audit `PRINT_CERT`). Template `templates/typst/surat_rujukan.typ` (versi `surat_rujukan 2026.1`).
- Verifikasi publik lapis kedua (setelah PIN) hanya memuat nama, tanggal lahir, tanggal rujukan, tujuan, dan dokter
  perujuk. **Diagnosis dan terapi tidak pernah tampil** di verifikasi publik.
- Pemetaan ke SATUSEHAT (Postman `30. Use Case - Rujukan Pasien`, belum dikirim; menunggu server uji):
  Task `request-referral-candidate` dengan QuestionnaireResponse kriteria rujukan (Q100) dan wilayah (Q101), lalu
  Bundle `ServiceRequest` (identifier `http://sys-ids.kemkes.go.id/referral-number-pcare`, category SNOMED 3457005
  "Patient referral", code 737492002 rawat jalan, `performerType`, `performer` Organization tujuan) dan `CarePlan`.
  Koleksi VCLAIM memakai strata faskes, kelompok layanan, dan kriteria rujukan; kolom ini belum ada di form.
- Tanda tangan: kode `urn:iso-astm:E1762-95:2013` / `1.2.840.10065.1.12.1.1` (Author's Signature) sudah sama dengan
  Postman `51. Use Case - TTE`. Alur TTE SATUSEHAT (Provenance "Create Signature Request" + Task `electronic-sign-doc`)
  belum dibuat; tanda tangan PIN tetap berstatus pra-TTE.

## Menjalankan di laptop/PC

PDF resmi memerlukan Typst (±40 MB). Tanpa Typst, tombol PDF kembali ke versi cetak HTML. Pemasangan (opsional):
`winget install --id Typst.Typst`, lalu buka PowerShell baru.

## Perlu konfirmasi

1. Font surat: AGENTS menyebut Liberation Sans/Carlito untuk surat dinas, tetapi font itu belum ada di
   `static/fonts`; sementara memakai Roboto.
2. Dokumen berikutnya yang dibuat PDF-nya (rujukan, laporan PMK) dan format resminya.
5. Surat Keterangan Sehat: (a) penanda tangan dibatasi dokter (kewenangan surat keterangan dokter; ketentuan rinci
   tidak ada di referensi); (b) kolom keperluan surat (melamar kerja, sekolah) belum ada karena tidak ada di juknis;
   (c) format resmi surat dan tarif retribusinya tidak ada di referensi (Perda 1/2024 lampiran tarif tidak memuat
   surat keterangan sehat).
4. Format resmi lembar hasil laboratorium Puskesmas tidak ada di referensi; susunan memakai unsur umum (identitas,
   pemeriksaan, hasil, satuan, nilai rujukan, validator). Katalog pemeriksaan saat ini tidak memuat pemeriksaan
   sensitif (HIV, sifilis); bila ditambahkan, hasilnya perlu ditahan dari verifikasi publik lapis kedua.
3. Tanda tangan elektronik tersertifikasi (BSrE) belum ada; PDF menyebut tanda tangan PIN internal.
6. Surat Rujukan: (a) status peserta Utama/Tanggungan belum disimpan di data pasien, sementara tercetak "—" (akan
   terisi dari data peserta PCare setelah bridging); (b) nomor rujukan PCare, daftar FKRTL, dan pilihan
   strata/kelompok layanan/kriteria rujukan menunggu bridging PCare/VCLAIM dan SISRUTE per Puskesmas.
