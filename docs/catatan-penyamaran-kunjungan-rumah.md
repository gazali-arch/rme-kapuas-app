# Catatan penyamaran rekap kunjungan rumah (temuan audit F-01)

Rute `GET /rme/laporan/kunjungan-rumah` menampilkan nama lengkap, No. RM, dan alasan kunjungan ("pantau minum obat
(TB, jiwa, HIV)") kepada peran tanpa izin periksa, termasuk `dinkes_bidang` untuk Puskesmas mana pun. Keputusan pemilik
(Zali): untuk data HIV/TB/jiwa, Admin, Kapus, dan Dinkes hanya melihat karakter awal; sisanya bintang.

## Perilaku
Penyamaran dilakukan di server sebelum data masuk templat. `laporan.Handler.rekapUntukPeran` menambah penanda riwayat pasien,
lalu memanggil `pws.SamarkanRekap` (menerima `Sensitif` yang sudah dihitung; VID dan PasienID dikosongkan pada salinan).
Rute ini tidak punya ekspor; hanya tampilan web.

| Peran | No. RM | Baris sensitif | Baris biasa |
|---|---|---|---|
| Dokter, perawat, bidan, nakes Pustu (izin periksa) | lengkap | lengkap | lengkap |
| Kapus (izin identitas, tanpa izin periksa) | "—" | nama 3 karakter awal (`loket.SamarkanNamaAwal`), alasan generik | nama lengkap |
| Admin, Dinkes, PJ klaster (tanpa izin identitas) | "—" | sama seperti Kapus | inisial (`Pasien.NamaSamar`, penyamaran lama) |
| Tanpa sesi | "—" | tersamar | inisial |

Nama pendek tetap tertutup minimal satu karakter (perilaku `SamarkanAwal`; mis. "Al" menjadi "A*").
Rekap Pustu (`pustu/mingguan.go`) memanggil `RekapKunjunganRumah` tanpa penyamaran; perannya (nakes Pustu) punya izin periksa.

## Penanda baris sensitif
Sebuah baris `Sensitif` bila salah satu berlaku. Tidak ada kode karangan.
1. Dari kunjungan rumah itu sendiri (`pws.krSensitif`, kode katalog `data/klinis/kunjungan-rumah.csv`): alasan atau kegiatan
   `PANTAU_OBAT`, kelompok sasaran `TBC`, diagnosis TB (`rajal.DxTB`), atau poli sensitif (`Poli.Sensitif`).
2. Dari riwayat pasien (`laporan.tandaiRiwayatSensitif`): pasien pernah punya kunjungan sensitif di Puskesmas mana pun
   (semua unit, bukan hanya yang sedang dilihat), di kunjungan mana pun, menurut `laporan.kunjunganSensitif` (poli sensitif, `rajal.DxTB`, atau
   `laporan.DxHIV`; pola yang sama dengan `pasienSensitif` pada Formulir 19). `BarisMinggu.PasienID` (tidak dirender)
   dipakai untuk ini. Riwayat dihitung sekali per pasien unik per permintaan, hanya untuk peran tanpa izin periksa.

HIV dinilai di paket `laporan` karena `DxHIV` ada di sana dan `laporan` mengimpor `pws` (kebalikannya siklik).

## Riwayat lintas Puskesmas
Keputusan koordinator: penandaan memakai riwayat SEMUA unit (`loket.Store.RiwayatPasien`). Alasannya, pasien yang HIV/TB-nya
tercatat di Puskesmas lain akan lolos tanpa penyamaran bila riwayat dibatasi satu unit (gagal terbuka). Hasil penelusuran
hanya satu nilai benar/salah yang dipakai memutuskan penyamaran. Tidak ada isi kunjungan, diagnosis, atau nama unit lain
yang ditampilkan atau dicatat; arah kesalahannya adalah menyamarkan lebih banyak, yang aman.

## Biaya
- Riwayat dihitung sekali per `PasienID` unik per permintaan (cache) dan penelusuran per pasien berhenti pada riwayat
  sensitif pertama. Pasien yang sudah `Sensitif` dari kunjungan rumahnya sendiri tidak ditelusuri.
- Keterbatasan: API yang boleh dipanggil (`RiwayatPasien`) memindai urutan kunjungan penyimpanan dan memuat semua riwayat
  pasien sebelum penelusuran, jadi keluar dini hanya terjadi pada pemeriksaan sensitivitas, bukan pada pemindaian.
  Perkiraan beban: puluhan pasien unik per minggu per Puskesmas. Waktu eksekusi belum diukur.

## Kunjungan batal dan diagnosis draf
- Kunjungan berstatus BATAL tidak menandai (`RiwayatPasien` membuangnya); tes `TestTandaiRiwayatBatalTidakMenandai` dan
  `TestKunjunganRumahBatalTidakMenyamarkan`.
- Diagnosis pada kunjungan yang belum selesai (draf) ikut menandai, karena `kunjunganSensitif` membaca `Dx` encounter
  tanpa memeriksa `Selesai`. Ini perilaku konservatif (lebih banyak tersamar) dan disengaja.

## Teks alasan
Teks `PANTAU_OBAT` menyebut "hipertensi, diabetes, TB, gangguan jiwa, HIV". Bagi peran tersamar, baris dengan alasan
itu tampil "Pantauan pengobatan". Alasan lain di katalog tidak menyebut penyakit dan tidak diubah, sehingga baris sensitif yang ditandai lewat riwayat
(alasan biasa) tidak membocorkan penyakit lewat teks alasan; tes `TestAlasanKatalogTidakMenyebutPenyakit` menjaga ini
bila katalog berubah.

## Jumlah baris tersamar
Ringkasan (dikunjungi, edukasi, rujuk, per hasil, per desa), urutan, dan jumlah baris tidak berubah, dan tidak ada angka
atau penanda "n baris tersamar". Catatan audit `VIEW rekap mingguan kunjungan rumah` hanya memuat unit dan minggu,
tidak memuat jumlah atau isi baris sensitif. Tanda bintang pada nama menunjukkan baris sensitif; ini disengaja dan
dianggap tidak membocorkan isi.

## PERLU KONFIRMASI PEMILIK
- Katalog tidak membedakan penyakit pada `PANTAU_OBAT`, jadi semua baris "pantau minum obat" (termasuk hipertensi dan
  diabetes) diperlakukan sensitif. Kegiatan `PANTAU_OBAT` dan kelompok `TBC` juga ikut menandai (konservatif).
- Kolom Desa dan Tempat pada baris sensitif tetap tampil (tingkat desa), tidak disamarkan. Perlu konfirmasi pemilik.
- Batasan: jiwa berat kini tercakup lewat `DxSensitif` (blok F20-F29, lihat `docs/catatan-penyamaran-jiwa-berat.md`); F31 dan depresi tidak. Kode HIV memakai ICD-10
  B20 sampai B24 dan Z21 (`DxHIV`, masih perlu konfirmasi pemilik).
- Kolom Hasil dan Tindak lanjut pada baris sensitif tetap tampil (tidak disamarkan). Perlu konfirmasi pemilik.
- Pemakaian riwayat lintas Puskesmas hanya untuk memutuskan penyamaran (lihat bagian "Riwayat lintas Puskesmas") perlu
  persetujuan pemilik. Diagnosis yang diisi sesudah rekap dilihat ikut menandai pada pemuatan berikutnya.
- Akses rute oleh `dinkes_bidang` ke Puskesmas mana pun (izin `IzinLaporan`) tidak diubah; hanya isinya yang tersamar.

## Tes
`internal/modules/pws/samar_kunjungan_test.go`, `internal/modules/laporan/samar_kunjungan_test.go`,
`cmd/server/kunjungan_rumah_samar_test.go` (HTTP: kapus1, admin1, dinkes1, tanpa sesi; baris sensitif, baris biasa, sensitif hanya lewat riwayat HIV/TB, riwayat di Puskesmas lain, kunjungan batal; dokter dan pj_klaster diuji tingkat unit karena
tidak ada akun demo atau tidak punya `IzinLaporan`), `internal/modules/pws/krsensitif_internal_test.go` (tiap penanda
sendiri-sendiri). Kontrol negatif: pasien biasa dan pasien dengan kunjungan sensitif yang batal tidak tersamar.
