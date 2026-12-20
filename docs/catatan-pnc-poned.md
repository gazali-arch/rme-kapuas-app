# Isian PNC pada kunjungan nifas di modul PONED

Kunjungan nifas (KF1 sampai KF4) pada catatan persalinan PONED (rawat inap kebidanan) sudah mencatat tanda vital, jumlah perdarahan, warna lokhia, daftar
layanan, dan catatan. PR ini menambah 11 isian hasil pemeriksaan menurut Playbook SATUSEHAT PNC, dengan definisi yang **sama** seperti Kunjungan Sehat
(`data/klinis/nifas-neonatus-isian.csv`), sehingga pilihan dan sumbernya tidak perlu dipelihara di dua tempat:

perdarahan pervaginam, kondisi perineum, tanda infeksi perineum, tanda infeksi luka jahitan sectio caesaria, kondisi payudara, kontraksi uterus,
lokhia berbau, produksi ASI, buang air kecil, buang air besar, dan konseling perawatan bayi baru lahir.

Lima isian nifas lain tidak diulang karena sudah punya tempat di PONED: tanggal persalinan dan gravida, partus, abortus (catatan persalinan dan data bayi),
serta jumlah perdarahan (kolom perdarahan kunjungan nifas). Kolom `ranap` pada CSV menandai isian itu dengan `tidak`.

Peringatan lunak per kunjungan (tanda infeksi perineum atau luka SC, lokhia berbau, payudara tidak normal, buang air kecil tidak normal) memakai fungsi yang sama
dengan Kunjungan Sehat. Aplikasi tidak menetapkan ambang klinis; hanya isian yang dipilih petugas yang ditandai.

## Perlu konfirmasi
- Pilihan "Produksi ASI" dan "Kondisi payudara" memakai pilihan yang sama dengan Kunjungan Sehat (lihat `docs/pemetaan-playbook-satusehat.md`, bagian isian terstruktur nifas dan neonatus).
- Kunjungan nifas yang sudah dicatat sebelum PR ini tidak punya isian PNC; tidak ada data lama yang berubah.
- Isian neonatus pada kartu bayi PONED belum disamakan dengan definisi Kunjungan Sehat.
