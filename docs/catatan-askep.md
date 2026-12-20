# Asuhan keperawatan (prototipe contoh)

Permintaan Zali: menambah satu layanan Asuhan Keperawatan sebagai prototipe dan referensi awal, sebelum SDKI, SLKI, dan SIKI dapat dipakai. Setelah itu baru diputuskan kelanjutannya.

## Yang dibuat
Bagian "Asuhan keperawatan" pada layar pemeriksaan (tertutup sampai diisi, ditandai "Prototipe contoh"). Alur proses keperawatan:
1. Pengkajian: catatan data subjektif dan objektif tambahan (tanda vital dan anamnesis memakai bagian yang sudah ada).
2. Diagnosis keperawatan: perawat menandai diagnosis dari katalog, lalu mengisi "berhubungan dengan" (penyebab) dan "dibuktikan dengan" (tanda dan gejala).
3. Luaran yang diharapkan dan target waktu (pilihan dari katalog).
4. Intervensi (pilihan dari katalog).
5. Implementasi (teks bebas: tindakan dan respons pasien).
6. Evaluasi: Teratasi, Teratasi sebagian, Belum teratasi, atau Muncul masalah baru, beserta catatan.

Peringatan lunak saat pemeriksaan diselesaikan: diagnosis ditandai tetapi luaran, intervensi, implementasi, atau evaluasi belum diisi.

## Isi katalog contoh (`data/klinis/askep-contoh.csv`)
Enam diagnosis contoh dengan tanda, luaran, dan intervensi: nyeri akut, bersihan jalan napas tidak efektif, hipertermia, risiko kekurangan cairan (diare),
kurang pengetahuan, dan risiko jatuh. **Disusun agen AI dari pengetahuan umum keperawatan, bukan SDKI, SLKI, atau SIKI, dan belum ditinjau perawat.**
Intervensi yang menyangkut obat selalu berbunyi "kolaborasi sesuai instruksi dokter"; aplikasi tidak memuat dosis atau obat.

## Cara beralih ke SDKI, SLKI, dan SIKI nanti
Berkas CSV memakai kolom `kode_resmi` (kosong sekarang). Setelah bukunya dapat dipakai dan lisensinya jelas, isi katalog diganti dengan butir resmi
beserta kodenya tanpa mengubah kode program: tiap diagnosis tetap punya daftar tanda, luaran, dan intervensi. Hal yang perlu diputuskan saat itu:
1. Apakah buku SDKI, SLKI, dan SIKI boleh disalin ke aplikasi (hak cipta penerbit; PPNI). Bila tidak, aplikasi hanya menyimpan kode dan nama pendek.
2. Kerangka luaran SLKI bersifat terukur (ada indikator dan skala); katalog contoh ini belum memuat skala.
3. Siapa perawat yang meninjau dan menetapkan isi katalog (Dinkes atau komite keperawatan).
4. Format pemetaan ke SATUSEHAT (bagian Rencana Rawat dan Instruksi Medik dan Keperawatan pada playbook belum berisi resource yang jelas).

## Batas prototipe
- Katalog hanya enam diagnosis; belum ada diagnosis untuk ibu hamil, anak, jiwa, atau paliatif.
- Satu kunjungan boleh memilih beberapa diagnosis, tetapi belum ada prioritas diagnosis atau riwayat evaluasi antarkunjungan.
- Belum ada cetakan asuhan keperawatan.
