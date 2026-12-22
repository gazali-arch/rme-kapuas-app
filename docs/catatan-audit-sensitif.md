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
