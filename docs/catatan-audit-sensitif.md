# Catatan: audit akses layar pemeriksaan sensitif

Temuan audit (Sedang): membuka layar pemeriksaan yang memuat data sensitif tidak tercatat. Rujukan: AGENTS.md 3.2 dan 3.5.

## Perilaku

- `GET /rme/poli/periksa/{vid}` (`periksa` di `internal/modules/rajal/handlers.go`) memanggil `catatAksesSensitif`.
- Satu entri audit dicatat per pembukaan layar bila kunjungan memuat salah satu dari:
  - isian HIV (`HIVTerisi`),
  - isian TB (`TBTerisi`),
  - hasil lab tervalidasi dengan pemeriksaan yang bertanda `Sensitif` di katalog lab.
- Aksi `VIEW layar periksa`; target `<id kunjungan> bagian sensitif: <jenis>` (HIV, TB, lab sensitif). Pelaku dan Puskesmas diisi dari sesi lewat `h.oleh(r)`.
- Hasil, nilai, dan isian tidak ditulis ke jejak.
- Autosave dan POST tidak mencatat. Kunjungan tanpa data sensitif tidak mencatat.
- Pola sama dengan `VIEW daftar pasien TB` (`tb_daftar.go`) lewat `Lk.Catat`.

## Batas

- Layar Kunjungan Sehat dan CKG tidak dicatat (jalur percabangan awal `periksa`).
- Setiap muat ulang halaman menambah satu entri.

## Tes

`cmd/server/audit_sensitif_test.go`.

## Peredaman entri VIEW berulang

- Entri VIEW yang sama (pelaku `UserID` + kunjungan + jenis bagian sensitif) tidak dicatat ulang selama `JendelaAuditView` (`internal/modules/rajal/audit_ringkas.go`). Dengan ini muat ulang halaman tidak membanjiri jejak.
- Nilai jendela 30 menit, sama dengan idle timeout sesi petugas (AGENTS 3.7): satu sesi aktif dihitung satu akses, akses setelah sesi kedaluwarsa dicatat lagi.
- Pelaku lain, kunjungan lain, atau jenis bagian lain tetap menghasilkan entri baru.
- Penyimpanan berupa peta di memori per `Handler`, dilindungi mutex, dibatasi 10.000 kunci (kunci kedaluwarsa dibuang lebih dulu). Setelah restart server, akses pertama dicatat lagi.
- Ini hanya mengurangi duplikasi VIEW. Tidak ada entri `audit_logs` yang dihapus.
- Jam dapat disuntik (`peredamAudit.sekarang`) untuk tes; tes: `internal/modules/rajal/audit_ringkas_test.go`.
- Bagian "Batas" di atas: baris "Setiap muat ulang halaman menambah satu entri" digantikan oleh aturan ini.

## Pembaruan: akses HIV

Entri jenis HIV kini dicatat pada setiap pembukaan layar yang menampilkan bagian HIV kepada petugas berhak, juga bila bagian masih kosong, dan tidak lagi bergantung pada `HIVTerisi`. Lihat `docs/catatan-akses-hiv.md`. Penolakan simpan dicatat `DENIED simpan bagian HIV`.
