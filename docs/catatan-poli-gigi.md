# Poli Gigi: rekam medis dan odontogram

Sumber: Panduan Rekam Medis Kedokteran Gigi (Kemenkes dan PDGI, 2015), `juknis/gigi/` di repo referensi.

## Yang dibuat
- Layar Poli Gigi (kunjungan di Puskesmas dengan poli `GIGI`) memuat bagian "Rekam medis gigi dan odontogram".
- Data medis yang perlu diperhatikan (golongan darah, tekanan darah, penyakit jantung, diabetes, hemofilia, hepatitis, gastritis, penyakit lain, alergi obat dan makanan).
- Odontogram gigi tetap (32 gigi) dan gigi susu (20 gigi), penomoran FDI, singkatan dari daftar panduan hlm. 17-19 (`data/klinis/gigi-kondisi.csv`).
- Pemeriksaan umum mulut: oklusi, torus palatinus dan mandibularis, palatum, diastema, anomali, jumlah foto dan rontgen.
- D, M, F: aplikasi menghitung angka bantu, dokter gigi mengisi angka akhir.
- Tabel perawatan kunjungan ini. Keluhan dan ICD-10 memakai bagian Diagnosis yang sudah ada, paraf memakai tanda tangan elektronik.
- Peringatan lunak saat menyelesaikan pemeriksaan: odontogram kosong, singkatan tidak dikenal, karies atau tambalan tanpa permukaan, alergi obat kosong.

## Aturan panduan yang diikuti
- Beberapa kondisi satu gigi dipisah "-" (contoh `O cof-rct`); permukaan MODVL huruf besar di depan; keterangan tambahan di antara tanda kutip.

## Batas dan perlu konfirmasi
- Aplikasi tidak menentukan diagnosis atau kondisi gigi; hanya memeriksa penulisan.
- Odontogram disimpan per kunjungan. Panduan menyatakan odontogram milik pasien dan baru dibuat ulang bila kunjungan terakhir lebih dari satu tahun atau koreksi terlalu banyak. Penyalinan otomatis dari kunjungan gigi sebelumnya belum dibuat. Perlu keputusan dokter gigi Puskesmas.
- Gambar odontogram bergambar (simbol grafis tiap permukaan) belum dibuat; versi ini berbentuk tabel singkatan. Panduan menyebut simbol arsir dan warna, perlu desain bersama drg.
- Hitungan D, M, F: gigi hilang tidak dibedakan sebabnya; gigi dengan karies dihitung D walau juga bertambal. Aturan ini asumsi agen, perlu dikonfirmasi drg.
- Persetujuan tindakan (informed consent) dan penolakan tindakan pada panduan hlm. 22-25 belum dibuat.
- Pemetaan kode singkatan ke SNOMED atau tindakan KPTL belum ada.

## Penyesuaian dengan Playbook SATUSEHAT Gigi (Desember 2026)

Playbook (repo referensi `satusehat/interoperabilitas/playbook-gigi.pdf`, disunting 2 Oktober 2025) memuat variabel yang kini dicatat:
golongan darah, rhesus, status kehamilan, skor total debris indeks (DI), skor total kalkulus indeks (CI), skor total OHIS (dijumlahkan otomatis),
interpretasi OHIS (Baik, Sedang atau cukup baik, Buruk), odontogram (nomor FDI, permukaan, keadaan gigi, bahan restorasi, restorasi, bahan protesa,
protesa), oklusi, torus palatinus dan mandibularis, palatum, diastema, gigi anomali, kondisi gigi dan mulut lainnya, jumlah gigi decayed, missing,
filled, dokter pemeriksa dan tanggal.

Belum sesuai: (1) daftar kode SNOMED keadaan gigi, restorasi, dan protesa pada Lampiran 5-9 playbook tidak ada pada berkas yang tersimpan, jadi singkatan
panduan rekam medis (car, amf, dan seterusnya) belum dipetakan ke kode; (2) skor DI dan CI diisi sebagai total, belum per gigi indeks; (3) batas skor
interpretasi OHIS tidak tercantum pada playbook, jadi dipilih dokter gigi.

## Padanan kode SATUSEHAT (Lampiran Terminologi Gigi, 26 Agustus 2024)

`data/klinis/gigi-kondisi.csv` kini memuat padanan kode untuk 11 dari 22 singkatan: amf, cof, fis (bahan restorasi, lampiran 6), rct, fmc, poc, ipx, meb, pob, pon (restorasi, lampiran 7), dan acr (bahan protesa, lampiran 8). Kode meb dan pob memakai sistem kode Kemenkes (OV000094, OV000095), sisanya SNOMED CT. Singkatan keadaan gigi (sou, une, pre, non, nvt, car, cfr, rrx, mis, ano) belum punya padanan karena lampiran 5 (keadaan gigi) dan lampiran 4 (permukaan gigi) tidak ikut tersimpan pada PDF yang diunggah. Singkatan `frm` (gigi tiruan rangka) tidak ada padanannya pada lampiran; lampiran memakai prd (partial denture) dan fld (full denture). Pengiriman data ke SATUSEHAT belum dibuat; padanan ini baru berupa tabel acuan.

