# Catatan: rekam medis dan batas desa Pustu

Temuan audit (Tinggi): `tampilRM` tidak menerapkan `bolehKunjungan`, sehingga nakes Pustu (`auth.IzinPustu`) dapat membuka rincian rekam medis pasien mana pun di Puskesmas induk (AGENTS.md 3.2, 11.7).

## Perubahan
- `internal/modules/rajal/rekam_medis.go`: untuk peran Pustu, entri kunjungan di luar titik layanan desa penugasannya tampil tanpa rincian (`Rinci=false`): hanya tanggal, poli, dan unit. Berlaku juga di rute `rekamMedisLintas`, karena rute itu memakai `tampilRM`. Entri ini tidak dihitung pada banner "kunjungan di Puskesmas lain", karena alasan tidak dapat membukanya. Peran non-Pustu tidak berubah. `bolehKunjungan` (handlers.go) dipanggil, tidak diubah.
- `HasilLabRingkas.Sensitif` diisi dari katalog lab (`LabDef.Sensitif`, kolom `sensitif`) di `internal/modules/lab/store.go`. `templates/pages/rm_pasien.html` menampilkan label kecil "sensitif" di samping hasil.

## Keputusan yang menunggu pemilik
- Hasil sensitif (HIV, sifilis, hepatitis) tetap ditampilkan di rekam medis; hanya diberi label. Apakah perlu disembunyikan dari peran tertentu belum diputuskan.
- Teks placeholder "Rincian tertutup (kunjungan di Puskesmas lain)" belum dibedakan untuk kasus di luar desa Pustu.
- Audit `VIEW_CROSS_FACILITY_RECORD` masih tercatat bila Pustu mengirim alasan lintas, walau rincian tidak dibuka.

## Tes
- `cmd/server/rm_pustu_test.go`: dokter melihat keluhan dan diagnosis; pustu1 tidak, baik lewat GET maupun POST lintas.
- `internal/modules/rajal/rm_pustu_test.go`: bidang `Sensitif`.
