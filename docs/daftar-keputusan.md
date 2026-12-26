# Daftar keputusan terbuka (untuk rapat Dinkes)

Dibuat 18 Desember 2026. Kolom **Jawaban** diisi saat rapat. Kolom **Usulan** adalah saran pengembang, bukan keputusan.
Urutan dari yang paling membuka pekerjaan. Dokumen rinci tiap butir ada di kolom **Rujukan**.

## A. Membuka paling banyak pekerjaan

| No | Pertanyaan | Usulan | Jawaban | Rujukan |
|---|---|---|---|---|
| 1 | Puskesmas percontohan dan akun **sandbox SATUSEHAT** (Organization ID, Client ID, Client secret) | Satu Puskesmas yang admin dan dokternya aktif; akun sandbox saja, bukan produksi | | `rancangan-satusehat-rawat-jalan.md` |
| 2 | Tiga modul klinis yang dibuat pertama dari audit Postman, beserta petunjuk teknis resmi tiap program | Poli Gigi dengan odontogram, Gizi (asesmen dan konseling), dan TB | | `audit-prototipe-dan-postman.md` bagian 3 |

## B. Cukup satu orang di Dinkes

| No | Pertanyaan | Usulan | Jawaban | Rujukan |
|---|---|---|---|---|
| 3 | Ambang penyamaran angka kecil pada peta dan laporan agregat | 5 (angka 1 sampai 4 ditulis "kurang dari 5") | | `rancangan-kader-tandai-rumah.md` |
| 4 | Aturan peringatan wabah SKDR: apakah aturan "naik 2 kali" wajib minimal 2 kasus minggu itu; fase malaria Kapuas (pemberantasan atau eliminasi); siapa memverifikasi 12 aturan | Minimal 2 kasus; verifikasi oleh petugas surveilans Dinkes | | `data/klinis/skdr-aturan.csv` |
| 5 | Kader menandai rumah: pemegang program yang boleh melihat peta rumah; bentuk persetujuan pasien dan siapa mengambilnya; boleh tidaknya titik GPS tersimpan sementara di HP kader; dasar hukum dan penilaian dampak pelindungan data | Persetujuan diambil petugas, bukan kader; titik GPS tidak disimpan di HP | | `rancangan-kader-tandai-rumah.md` |
| 6 | SATUSEHAT: aturan pasien tanpa NIK (secara teknis ada pencarian nama, tanggal lahir, jenis kelamin; lihat rancangan-satusehat-rawat-jalan.md); boleh tidaknya mengirim diagnosis sensitif (HIV, TB, jiwa berat); dokter Dinkes yang menyetujui tabel pemetaan terminologi; pemetaan 8 wilayah fisik ke 28 wilayah SATUSEHAT | Sensitif ditahan sampai ada keputusan hukum | | `rancangan-satusehat-rawat-jalan.md` |
| 7 | Konsil: daftar 10 sampai 20 penyakit terbanyak, dan nama dokter pemeriksa pemetaan ICD-10 | Ambil dari Formulir 14 tahun lalu | | `master-data/konsil/README.md` (referensi) |

## C. Dari pihak luar Dinkes

| No | Pertanyaan | Usulan | Jawaban | Rujukan |
|---|---|---|---|---|
| 8 | Nilai rujukan Labkesda: PJ Laboratorium mengisi lembar kerja (nilai alat dan reagen yang dipakai) | Isi dulu 16 pemeriksaan yang ada di pedoman | | `master-data/laboratorium/README.md` (referensi) |
| 9 | Dokumen resmi BPJS tentang PCare, Antrol FKTP, dan VClaim; apakah akun Antrol sama dengan akun PCare | Minta ke BPJS Cabang | | `catatan-kredensial.md` |
| 10 | Deck SATUSEHAT Klaim: boleh disebarkan atau tidak; berkas Leaflet bila ingin peta interaktif | Tidak mendesak | | `catatan-klaim-jkn.md` |

## D. Labkesda

| No | Pertanyaan | Usulan | Jawaban | Rujukan |
|---|---|---|---|---|
| 11 | Retribusi tunai pasien mandiri: disetor ke kas daerah lewat alur apa | Mengikuti alur setoran Puskesmas bila Dinkes setuju | | `catatan-labkesmas.md` |
| 12 | Konsultasi dokter umum di Labkesda: dicatat di aplikasi atau cukup di luar aplikasi | Di luar aplikasi dulu | | `catatan-labkesmas.md` |

## E. Target dan perencanaan

| No | Pertanyaan | Usulan | Jawaban | Rujukan |
|---|---|---|---|---|
| 13 | Target PWS per indikator (tahunan dan profil bulanan) dan target kinerja klaster ILP: SK Kepala Puskesmas atau Dinkes mana yang berlaku | Dinkes menetapkan satu set untuk 26 Puskesmas, diisi lewat Konfigurasi Berversi | | `catatan-p1-perencanaan.md` |
| 14 | Foto dan daftar hadir lokmin P2 | **Diputuskan Zali (18 Desember 2026): tidak ada brankas per Puskesmas.** Dokumentasi dirujuk lewat keterangan teks dan tautan https opsional (Drive, OneDrive, SharePoint) | Selesai | `catatan-p1-perencanaan.md` |
| 15 | Rentang nilai prioritas USG (1 sampai 5) dan 3H1P (1 sampai 10) yang dipakai sementara | Konfirmasi atau ganti | | `catatan-p1-perencanaan.md` |

## F. Pertanyaan lama

| No | Pertanyaan | Jawaban |
|---|---|---|
| 16 | Retribusi PoCT dan persalinan di Pustu: tarif yang berlaku | |
| 17 | Apakah SK pelimpahan wewenang Pustu memuat tindakan | |
| 18 | Jangka pemantauan kunjungan rumah 60 hari: berlaku atau diganti | |
| 19 | Daftar IP atau VPN kantor Dinkes untuk membatasi akses A-Dinkes | |
| 20 | Tombol Kirim Ulang SATUSEHAT: siapa yang boleh; peran `superadmin_it` | |
| 21 | Buku SDKI, SLKI, dan SIKI (PPNI) untuk katalog asuhan keperawatan | |
| 22 | OCR panduan klaim dan tabel tarif FKTP (hasil pindai) | |

## G. Hasil audit A-Dinkes (ronde 1)

Rincian ada di `docs/catatan-dinkes-keamanan.md`. Usulan adalah saran pengembang, bukan keputusan.

| No | Pertanyaan | Usulan | Jawaban | Rujukan |
|---|---|---|---|---|
| 23 | Bidang A-Dinkes mana yang boleh membuat versi konfigurasi dan mencatat uji restore | Konfigurasi: perencanaan dan admin. Uji restore: admin saja (sudah dipasang di #265) | | `catatan-dinkes-keamanan.md` |
| 24 | Apakah Dinkes boleh melihat daftar per orang (Formulir 15/19, kunjungan rumah) atau hanya angka agregat; bentuk "SK bidang" untuk data sensitif | Angka agregat saja untuk Dinkes; akun tanpa bidang ditolak di semua laporan Puskesmas | | AGENTS 3.2; F-02, F-03 |
| 25 | Daftar kode jiwa berat (dan kode HIV tambahan di luar B20-B24, Z21) | Daftar disusun dokter Dinkes; sementara blok F20-F29 (PMK 31/2019 Formulir 11 no. 7, kode PPDGJ-III) disamarkan otomatis; menunggu konfirmasi dokter (`catatan-penyamaran-jiwa-berat.md`) | | `catatan-penyamaran-sensitif.md` |
| 26 | Ekspor bukti SPM: siapa berwenang, perlu persetujuan dua orang untuk HIV/ODGJ/TB, sumber data per orang tiap indikator, definisi "pemenuhan standar", pemegang dan rotasi `SPM_PSEUDONYM_KEY`, retensi berkas | Tunda rute sampai butir 24 dan sumber data jelas | | `catatan-spm-bukti.md` |
| 27 | Format pseudonim SPM: contoh PRD `SPM-HIV-7F2A9C` (24 bit) atau `SPM-HIV-v1-<12 hex>` (48 bit, dipakai kode); AGENTS.md baris 36 (`APP_SECRET_KEY`) atau 145 (`SPM_PSEUDONYM_KEY`) | 48 bit dan kunci terpisah (baris 145) | | `catatan-spm-bukti.md` |
| 28 | Produksi menolak start bila `APP_TOTP` bukan `wajib`; penghitung kode TOTP salah per akun; sesi dicabut saat bidang berubah dan diberi umur maksimum | Ya untuk semuanya (perubahan di `internal/config` dan `internal/platform/auth`, berisiko, di luar wilayah A-Dinkes) | | F-06, F-07, F-11 |
| 29 | Pemasangan TOTP pertama dan setelah reset: kode sekali pakai dari Tim IT atau verifikasi tatap muka | Kode sekali pakai dari Tim IT | | F-13 |
| 30 | Halaman login staging menampilkan kata sandi demo dan PIN: boleh bila staging terjangkau internet | Hanya tampil bila diaktifkan eksplisit; staging dengan data nyata dilarang | | T-04 |
| 31 | Jejak audit: ekspor dan baca data per orang gagal-tertutup bila jejak tidak tertulis; Dinkes mendapat layar jejak sendiri; `facility_id` jejak Dinkes tidak bergantung cookie | Ya | | F-08, F-10, T-06 |
| 32 | Pemeriksaan `Origin`/`Sec-Fetch-Site` untuk semua POST sebagai lapis tambahan di atas `SameSite=Strict` | Ya (middleware umum) | | F-14, T-03 |
| 33 | Brankas: pembatalan berkas kategori `umum` hanya oleh pengunggah atau admin | Pengunggah atau admin | | T-09 |
| 34 | Kunjungan rumah untuk peran tanpa izin periksa: semua alasan "pantau minum obat" dianggap sensitif (termasuk hipertensi dan diabetes); kolom Desa, Tempat, Hasil, Tindak lanjut tetap tampil | Pertahankan; samarkan Desa dan Tempat bila Dinkes menghendaki | | `catatan-penyamaran-kunjungan-rumah.md` (#264) |
| 35 | Fungsi `aman()` (penetral awalan rumus pada ekspor xlsx/CSV) ada di tiga paket: `laporan`, `kinerja` (diperkuat di #274), dan `apotek` (`internal/modules/apotek/handlers.go`, masih versi lama: tidak menangani LF dan spasi di depan). Satu fungsi bersama di paket platform, atau perbaikan sama di `apotek` oleh sesi yang memegangnya | Satu fungsi bersama di paket platform | | F-15; tinjauan #274 |

## H. Hasil ronde 2 A-Dinkes (setelah #331 sampai #336)

Sumber: tinjauan keamanan dan data atas #331, #334, #335, #336, ditambah #354. Usulan adalah saran pengembang, bukan keputusan.
Butir 36 sampai 42 adalah keputusan kebijakan. Butir 43 sampai 46 meminta izin mengubah berkas di luar wilayah A-Dinkes.

| No | Pertanyaan | Usulan | Jawaban | Rujukan |
|---|---|---|---|---|
| 36 | Formulir 11: pola `F20#` di `internal/reporting/lb1.go` hanya mencocokkan F20.x, sedangkan PMK 31/2019 no. 7 mencakup F20-F29. Ubah menjadi `F20-29#`? Mengubah angka laporan resmi; dampak ke tutup buku belum ditelusuri | Ubah setelah dampak tutup buku ditelusuri dan dicatat | | `catatan-penyamaran-jiwa-berat.md` |
| 37 | F30.2 (episode manik dengan gejala psikotik) ikut disamarkan? Ditambahkan pengembang di #331 (perluasan, bukan dari PMK 31/2019). F06.x (gangguan mental organik psikotik) tidak ikut | Pertahankan; mudah dihapus di `data/klinis/jiwa-berat-kode.csv` bila dokter menolak | | `catatan-penyamaran-jiwa-berat.md` |
| 38 | Brankas: admin boleh membatalkan berkas semua kategori, atau tetap hanya kategori `laporan_terkunci` | Tetap seperti sekarang sampai ada kebutuhan nyata | | `catatan-brankas-pembatalan.md` |
| 39 | Sesi maksimum 12 jam (#290) memutus shift 24 jam IGD dan Ranap. Umur sesi dibuat dapat diatur lewat variabel lingkungan (bawaan 12 jam)? Perubahan di `internal/config` dan `internal/platform/auth` | Ya, bawaan tetap 12 jam; batas atas 24 jam | | F-11 |
| 40 | POST dari subdomain atau domain lain yang sah (same-site, bukan same-origin) kini ditolak oleh pemeriksaan lintas-origin (#291). Adakah domain yang perlu diizinkan? Dari kode tidak ada | Tidak ada pengecualian sampai ada domain yang jelas | | `catatan-origin-post.md` |
| 41 | Brankas: berkas lama tanpa ID pengunggah (sebelum migrasi 00051) kini bisa dibatalkan lewat kecocokan nama tampil, padahal nama tidak unik. Batasi pembatalan berkas lama hanya untuk admin? | Ya, hanya admin | | #336; tinjauan keamanan ronde 2 |
| 42 | Sel kecil pada Formulir 11 dan 13 lingkup desa: perlu penyamaran angka kecil? Bila ya, ambang dan bentuk tampilan. Terkait butir 3 (ambang 5) | Ikuti butir 3 (angka 1 sampai 4 ditulis "kurang dari 5"). Ambang klinis tidak dikarang pengembang | | butir 3 |
| 43 | Izin mengubah `internal/integrations/satusehat/encounter.go` dan `cmd/server/main.go`: teks bebas resume pulang (`Pulang.Kondisi` dan `Pulang.Kontrol`) dikirim sebagai `dischargeDisposition.text` tanpa disaring, sehingga nama penyakit sensitif bisa ikut terkirim walau kode diagnosisnya ditahan | Kosongkan keterangan untuk kunjungan yang punya diagnosis ditahan. Terkait butir 6 | | tinjauan keamanan ronde 2; butir 6 |
| 44 | Izin migrasi 0053: batasi hak `UPDATE` aplikasi pada `totp_kode_pasang` hanya ke kolom `dipakai_at` dan `gagal_hitung`, dan tambahkan pemeriksaannya ke `db/tests-peran/peran_app.sql`. Mengubah hak database | Ya | | `catatan-totp-kode-pasang.md` |
| 45 | Izin tombol buka-kunci TOTP oleh admin (mengubah `internal/platform/auth` dan layar di `pengaturan`). Hitungan salah kode pasang dan TOTP per akun dapat dipakai pemegang sandi sementara untuk memblokir pemilik akun 15 menit berulang. Pemulihan sekarang: tunggu atau Tim IT menerbitkan kode baru | Tunda; cukup lewat Tim IT sampai kasus ini terjadi | | `catatan-totp-kode-pasang.md` |
| 46 | Izin menambah field di `web.Base` agar tab "Jejak" disembunyikan untuk peran selain admin A-Dinkes dan untuk GFK (sekarang hanya ditolak 403) | Ya, perubahan kecil | | `catatan-jejak-dinkes.md` |
| 47 | Repo referensi: job `gitleaks` gagal dalam 8 detik pada setiap commit sejak 22 Desember 2026, termasuk `main`. Pemindaian lokal dengan konfigurasi yang sama hanya menemukan satu temuan palsu (sudah ditangani PR referensi #43) dan memakan sekitar 40 detik, jadi penyebab di CI belum diketahui. Mohon tempel galat dari tab Actions (langkah yang merah) | Pengembang memperbaiki setelah galat diketahui | | repo referensi, PR #43 |
