# rme-kapuas-app

Sistem Digital Kesehatan Mandiri Daerah: **SIKDA-RME Kab. Kapuas**
(Dinas Kesehatan Kabupaten Kapuas, Kalimantan Tengah).

Repositori ini adalah satu-satunya repositori kode aplikasi (*modular monolith*, Go).

## Dokumen aturan
- `PRD.md`: kebutuhan produk dan arsitektur.
- `AGENTS.md`: aturan teknis mengikat bagi developer dan agen AI.

Acuan tambahan (regulasi, juknis, terminologi SATUSEHAT, master data) ada di
repositori terpisah `rme-kapuas-referensi`. Aplikasi tidak boleh bergantung pada
repositori tersebut saat berjalan.

## Aturan penting
- Repositori ini **privat**. Dilarang menyimpan data pasien, data pegawai, token, atau rahasia lain.
- Gunakan `.env` (tidak ikut di-*commit*) dan data dummy.
- Perubahan lewat *pull request*.

## Status
Tahap perancangan (Fase 0). Belum ada kode. Petunjuk menjalankan aplikasi akan ditambahkan saat kode tersedia.

## Lisensi
Belum ditetapkan. Seluruh hak cipta berada pada pemilik repositori sampai ada keputusan kelembagaan.
