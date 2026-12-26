# Catatan: diagnosis sensitif di rawat inap dan pengiriman SATUSEHAT

Keputusan Zali: data HIV hanya untuk dokter atau petugas Poli TB. Keputusan lama (`daftar-keputusan.md` butir 6, usulan diterima): diagnosis sensitif (HIV, TB, jiwa berat) ditahan dari pengiriman SATUSEHAT sampai ada keputusan hukum. Rujukan: `docs/catatan-akses-hiv.md`, `docs/catatan-penyamaran-sensitif.md`.

## Temuan

1. Daftar "Menunggu diterima" dan tab Masuk rawat inap menampilkan diagnosis rawat jalan/UGD (mis. B20) apa adanya kepada perawat dan bidan. Hal yang sama berlaku pada diagnosis masuk dan pulang ranap, isian awal asesmen dan resume, serta lembar ringkasan klaim.
2. Encounter dan Condition rawat inap pulang (`satusehat.EncounterRanap`) mengirim semua kode diagnosis tanpa saringan.

## Tampilan ranap (`internal/modules/ranap/sensitif.go`)

Definisi "sensitif" tunggal: `laporan.DxSensitif` (diagnosis TB `rajal.DxTB`, HIV B20-B24 dan Z21, dan kode jiwa berat dari `data/klinis/jiwa-berat-kode.csv`: blok F20-F29 menurut PMK 31/2019 Formulir 11 no. 7 dan PPDGJ-III). Kodenya tidak dikarang ulang.

Aturan hak: diagnosis sensitif tampil apa adanya hanya bila peran aktif sesi `dokter` (`ranap.BolehDxSensitif`). Peran lain dan tanpa sesi melihat "Diagnosis sensitif" tanpa kode, nama, atau alias (`ranap.SamarkanDx`, urutan dan jumlah tetap).

Alasan aturan ini: ranap tidak punya pemeriksa rawat jalan, Poli TB tidak berlaku, dan `Rawat.DPJP` hanya nama bebas (bukan `UserID`), jadi tidak ada penanda andal "dokter ini DPJP episode ini". Tanpa data DPJP yang andal, aturan paling aman adalah peran dokter saja.

Tempat yang diubah (semuanya hanya tampilan; `Rawat.DxMasuk`, `Pulang.Dx`, dan `Encounter.Dx` tersimpan tidak berubah):

- Daftar calon "Menunggu diterima" dan isian awal Indikasi rawat (`daftarData`).
- Tab Masuk (`Diagnosis masuk`), tab Pulang (resume `Diagnosis pulang`), lembar ringkasan klaim JKN (`ranap_klaim.html`, layar dan cetak).
- Isian awal asesmen (`saranAsesmen`) dan tombol "dari catatan" (`otomatis`: CPPT, serah terima, resume).
- Isian awal "Diagnosis pulang": bagi yang tak berhak hanya kode non-sensitif. Bila ia memulangkan pasien, kode sensitif dari diagnosis masuk ditambahkan di server (`tambahKodeSensitif`) agar diagnosis pulang tersimpan tidak kehilangan diagnosis itu. Ini satu-satunya perubahan perilaku tulis.
- Cetak SKL (Keterangan Lahir) dan PDF dokumen ranap tidak memuat diagnosis, jadi tidak berubah. Tidak ada resume PDF ranap saat ini; bila ditambah, wajib memakai `ranap.SamarkanDx`.

Tidak tercakup (teks bebas): `Indikasi`, `Kondisi`, `Resume`, isian asesmen, dan CPPT yang diketik petugas dapat memuat nama diagnosis. Sistem tidak dapat menyamarkan teks bebas.

## SATUSEHAT (`internal/integrations/satusehat/sensitif.go`)

`EncounterRanap` menyaring `in.Dx` sebelum menyusun Bundle: Condition untuk diagnosis sensitif tidak dibuat, `Encounter.diagnosis` tidak merujuknya (rank dihitung ulang dari 1), dan Encounter tetap dikirim. Karena disaring di dalam paket, pemanggil (`cmd/server/main.go`) tidak berubah.

Desain: paket satusehat sebelumnya hanya mengimpor `internal/db`. Kini ia mengimpor `laporan` dan `rajal`. Tidak ada siklus (keduanya tidak mengimpor satusehat; `go vet ./...` bersih), dan definisi sensitif tetap satu sumber dengan laporan. Biayanya: satusehat bergantung pada paket modul. Alternatif yang lebih bersih adalah memindahkan daftar ke paket netral (`internal/...`), tetapi itu menyentuh `laporan` dan `rajal` di luar cakupan.

Catatan outbox: Enqueue menerima peringatan; saat ada diagnosis ditahan ditambahkan "N diagnosis ditahan dari pengiriman (kebijakan data sensitif, menunggu keputusan hukum)". Hanya jumlah, tanpa kode. Tidak ada kode sensitif di log: penyaringan terjadi sebelum payload, dan tidak ada `log` baru.

## Dampak jujur

- Perawat dan bidan tidak lagi melihat diagnosis sensitif di ranap; bagi yang membutuhkan untuk bekerja (mis. memberi obat), dokter harus menyampaikan. Pencatatan CPPT teks bebas tetap bergantung pada kebijaksanaan penulis.
- Petugas klaim non-dokter melihat lembar klaim dengan "Diagnosis sensitif". Klaim BPJS membutuhkan kode ICD; berkas klaim kasus sensitif harus disusun atau dicetak oleh dokter (butir keputusan 3).
- Dinkes/SATUSEHAT tidak menerima diagnosis HIV/TB/jiwa berat dari ranap; pelaporan program TB/HIV lewat jalur lain tidak terpengaruh. Data lokal utuh sehingga pengiriman dapat dilakukan nanti.
- Pasien yang sudah dipulangkan sebelum rilis dan payload yang sudah masuk outbox (di `satusehat_outbox`) TIDAK ikut tersaring: payload lama tetap memuat kode sensitif. Perlu pembersihan atau penyusunan ulang oleh pemilik outbox (butir keputusan 5). Kunci idempotensi `ranap:<ID>:pulang` mencegah Enqueue ulang menimpa.
- `Keterangan` (kondisi dan rencana kontrol pada resume) dikirim sebagai `dischargeDisposition.text` dan teks bebas; bila petugas mengetik nama diagnosis sensitif di sana, ia ikut terkirim. Saringan tidak dapat memeriksa teks bebas (butir keputusan 6).

## Tes

- `internal/modules/ranap/sensitif_test.go`: tampilan perawat, bidan, dokter gigi, nakes Pustu vs dokter pada daftar calon, tab Masuk, CPPT, Pulang, klaim; J06.9 tetap tampil; `DxMasuk` utuh; kode sensitif dibawa saat perawat memulangkan; `SamarkanDx`.
- `internal/integrations/satusehat/sensitif_test.go`: tanpa Condition B20/A15/F20/Z21 dan tanpa kode itu di JSON atau peringatan; J06.9 tetap terkirim; semua diagnosis sensitif; non-sensitif utuh.

## Butir keputusan Zali

1. **Hak diagnosis sensitif di ranap.** Sekarang hanya peran dokter (bukan DPJP episode itu, karena DPJP hanya nama bebas). Apakah cukup, atau `Rawat` perlu `DPJPUserID` agar dokter lain tidak melihat? Dokter gigi dan Kapus berperan dokter perlu dikonfirmasi.
2. **Perawat memulangkan pasien sensitif.** Kode sensitif dibawa otomatis dari diagnosis masuk. Apakah memulangkan pasien itu hanya boleh oleh dokter?
3. **Lembar klaim JKN bagi petugas klaim non-dokter** tersamar. Siapa yang menyusun klaim kasus sensitif?
4. **Daftar kode** mengikuti `laporan.DxHIV` (sementara, butir 14 `catatan-akses-hiv.md`) dan daftar jiwa berat blok F20-F29 (PMK 31/2019 Formulir 11 no. 7; F31 belum).
5. **Payload outbox lama** yang sudah memuat kode sensitif: dibersihkan atau ditandai batal?
6. **Teks bebas** (Keterangan pulang, Indikasi, resume, CPPT): terima keterbatasan, atau tambah peringatan di formulir?
7. **Keputusan hukum** pengiriman diagnosis sensitif tetap menunggu; saat disetujui, hapus `saringSensitif` di `EncounterRanap`.

## Tambahan setelah tinjauan independen
- Kode sensitif yang dibawa otomatis saat memulangkan tidak lagi bisa tercatat dua kali (pembandingan huruf besar dan buang duplikat di `Pulangkan`).
- Butir keputusan tambahan:
  8. Perawat tidak bisa menggugurkan diagnosis masuk sensitif yang ternyata hanya dugaan; dokter yang mengoreksi.
  9. Bila kode sensitif di diagnosis masuk tidak ada di katalog ICD, perawat tidak bisa memulangkan (galat diagnosis pulang) tanpa tahu sebabnya.
  10. Kolom peringatan outbox menyebut jumlah diagnosis yang ditahan; itu tetap menandakan pasien punya diagnosis sensitif bagi yang membuka outbox.
  11. Data rawat inap yang diteruskan ke laporan (`DataRanap` di `cmd/server/main.go`) mengikuti penyamaran laporan yang sudah ada; tidak diuji ulang di PR ini.
