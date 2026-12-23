# Catatan A-Dinkes (tahap 1 dan 2)

Ruang kerja A-Dinkes di `/dinkes` (PRD Workspace 6). Hanya peran `dinkes_bidang` (wajib TOTP). `superadmin_it` belum diberi
izin (AGENTS 3.2). Daftar IP kantor/VPN belum ada; pengamanan sementara hanya TOTP.

## Yang ada

- **Tutup Buku 26 Puskesmas** dan **Sync Monitoring** (hanya baca; tahap 1).
- **Kesehatan Sistem** (`/dinkes/sistem`): antrean gagal (DLQ), pekerja housekeeping dan partisi bulan depan, kapasitas disk
  (hanya server Linux), query lambat (`pg_stat_statements`, opsional), dan catatan uji restore backup bulanan (append-only).
  Ambang bawaan di `internal/modules/dinkes/sistem.go`: disk bebas <=15% perhatian dan <=5% kritis, uji restore maksimal 35 hari,
  query lambat rata-rata >=500 ms. **Perlu konfirmasi** Tim IT Dinkes.
- **Konfigurasi Berversi** (`/dinkes/konfigurasi`): rasio sasaran dan CBR, indikator dan target PWS, bank pertanyaan SMD,
  jadwal siklus P1, dan versi terminologi. Setiap perubahan adalah versi baru dengan tanggal berlaku, alasan wajib, dan
  pratinjau sebelum simpan. Versi lama tidak dapat diubah atau dihapus (trigger). Paket `internal/platform/konfigurasi`
  menyediakan `Aktif(jenis, kunci, tanggal)` untuk modul lain. Nilai angka berupa teks desimal (tanpa float).

## Perlu konfirmasi (Konfigurasi Berversi)

- **Nilai awal.** Hanya dua nilai yang tertulis eksplisit di PRD/AGENTS yang di-seed: persen Bumil Risti 20% dan jadwal
  P1 Juli sampai Agustus. CBR dan pengali sasaran (1,1 dan 1,05 pada AGENTS 8.2) belum dipetakan ke kalkulator sasaran; mohon
  diisi Dinkes lewat layar ini bersama SK penetapannya.
- **Bank pertanyaan SMD** dan **daftar indikator PWS** belum ada isinya (juknis tidak memuat daftar baku, `docs/catatan-p1-perencanaan.md`).
- **Pemakai nilai.** Modul laporan sasaran (`data/wilayah/sasaran-desa.csv`, parameter LPLPO berversi) dan manajemen P1 masih membaca
  data berkas mereka. Peralihan ke `konfigurasi.Aktif` dilakukan bertahap per modul agar angka laporan yang sudah ditutup tidak berubah.

## Belum dibuat

- Konfigurasi bridging dan API (BPJS, SATUSEHAT, Dukcapil), tombol Kirim Ulang, dan sinkronisasi eksternal: ditunda atas keputusan Zali.
## Brankas Arsip Terpadu (`/dinkes/brankas`, AGENTS 8B.A)

- Isi berkas disimpan di luar `static/` di `APP_BRANKAS_DIR` (di Docker `/data/brankas`, volume `brankasdata`), dengan nama UUID dan
  izin hanya pemilik proses. Di lingkungan uji tanpa `APP_BRANKAS_DIR` dipakai folder sementara; di produksi unggah ditolak sampai
  diisi. Metadata (nama, kategori, ukuran, SHA-256, pengunggah) di tabel `brankas_dokumen`. Unduhan memeriksa ulang SHA-256.
- Hanya PDF, XLSX, DOCX sampai 5 MB. Jenis ditentukan dari isi (magic bytes `%PDF-`, atau arsip ZIP berisi `xl/workbook.xml` atau
  `word/document.xml`) dan harus sesuai ekstensi; batas jumlah entri dan ukuran terurai ZIP mencegah zip bomb.
- **Batas pandang per bidang**: kolom `user_roles.bidang` (kepegawaian, perencanaan, logistik) pada peran `dinkes_bidang`, ditetapkan Tim IT
  dengan `akun bidang -u <pengguna> -bidang <kepegawaian|perencanaan|logistik|admin>`. Absensi hanya kepegawaian; KAK/TOR/RAB BOK dan MMD
  hanya perencanaan; berita acara stok opname hanya logistik; laporan terkunci untuk semua bidang. Petugas tanpa bidang tidak punya akses.
  Berkas di luar lingkup tidak muncul di daftar dan unduhan langsung ditolak 403 serta dicatat `DENIED DOWNLOAD_VAULT_DOC`.
- Tercatat di jejak aktivitas dengan peran aktif: `UPLOAD_VAULT_DOC`, `DOWNLOAD_VAULT_DOC`, `CANCEL_VAULT_DOC`. Berkas tidak dihapus,
  hanya dibatalkan satu kali dengan alasan (trigger database menolak ubah dan hapus). Akun contoh: `dinkes1` (perencanaan), `dinkes2` (kepegawaian).

**Perlu konfirmasi:** pemetaan kategori ke bidang (terutama logistik dan MMD), apakah Admin A-Dinkes perlu melihat semua kategori
(sementara tidak ada peran yang melihat semuanya), dan akun peninjau sementara untuk Inspektorat/BPK (belum dibuat; AGENTS 8B.A melarang akun bersama).
## Peringatan Dini dan GIS (`/dinkes/peringatan`)

- **W2/SKDR**: kasus dan kematian mingguan 24 penyakit potensial KLB dari isian Formulir 17 tiap Puskesmas (`laporan.KasusW2`, mesin formulir
  isian yang sama dengan layar laporan). Ringkasan kabupaten per penyakit, jumlah Puskesmas yang melapor, dan daftar Puskesmas yang mencapai ambang.
- **Ambang berversi**: jenis Konfigurasi Berversi baru `ambang_skdr` (kunci `skdr_<kode SMS huruf kecil>`, mis. `skdr_a`), berisi ambang kasus dan
  (opsional) kematian per minggu per Puskesmas. Peringatan muncul bila kasus >= ambang kasus, atau meninggal >= ambang meninggal. Penyakit tanpa ambang
  tidak memicu peringatan dan ditandai "Ambang belum ditetapkan". **Perlu konfirmasi:** nilai ambang tiap penyakit. Lampiran 2 Buku Pedoman SKDR belum
  ditranskripsi (teks PDF dua kolom), jadi tidak ada angka yang ditebak.
- **Peta sebaran**: 17 kecamatan, warna lima tingkat menurut jumlah kasus (0 sampai nilai tertinggi), per penyakit atau semua penyakit, dengan daftar teks
  sebagai pendamping (tidak hanya warna). Hanya di layar petugas Dinkes; tidak ada di portal publik. Kasus dipetakan menurut kecamatan Puskesmas pelapor,
  bukan kecamatan tempat tinggal pasien (RME belum memetakan kasus ke desa pasien untuk W2).
- **SPM Usia Produktif**: sasaran 15 sampai 64 tahun (KMK 920/2025) dan capaian skrining per Puskesmas dari Laporan Klaster, persentase dengan bilangan bulat.
- **Belum ada sumber data**: 11 indikator SPM lain dan stunting. Nama 12 jenis layanan SPM sudah ada di `internal/platform/konfigurasi/target_awal.go`
  (target 100%); yang belum ada adalah definisi "pemenuhan standar" per indikator (PMK 6/2024) dan sumber datanya (modul gizi, e-PPGBM/ASIK). Perlu
  ditetapkan sebelum ditambahkan; tidak ada angka contoh. Inti ekspor bukti SPM: `docs/catatan-spm-bukti.md`.

## Buka kunci tutup buku (/dinkes/tutup-buku, PRD 4.D.7)

- Hanya Admin A-Dinkes: peran dinkes_bidang dengan bidang dmin (kun bidang -u <pengguna> -bidang admin; akun contoh dmindinkes1). Bidang lain, Kapus, dan Admin Puskesmas mendapat 403 dan percobaannya tercatat.
- Yang berubah hanya status kunci: Puskesmas boleh mengubah isian bulan itu selama 1 sampai 7 hari. Snapshot resmi tutup buku tidak diubah. Alasan wajib (minimal 10 huruf). Tabel pembukaan_tutup_buku hanya bisa ditambah dan ditutup kembali satu kali.
- Jejak: UNLOCK_REPORT_PERIOD, RELOCK_REPORT_PERIOD, DENIED ....

**Perlu konfirmasi:** siapa persisnya yang disebut Admin A-Dinkes, dan apakah koreksi setelah dibuka harus tercatat sebagai addendum terhadap snapshot (sementara: tidak, snapshot tetap).

