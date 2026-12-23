# Catatan Geriatri SATUSEHAT (Postman 42)

## Sumber

- Postman SATUSEHAT 42, Use Case Geriatri (Kesehatan Lansia), repo referensi `satusehat/postman/`. Semua kode SATUSEHAT diambil dari sini. Postman hanya memuat satu contoh jawaban per butir, jadi pilihan lain pada butir yang sama tidak punya kode dan dibiarkan kosong ("perlu konfirmasi").
- Aturan skor dan rentang: `repo-terkait/web-kesehatan-lansia/SPEC.md` bagian 6.1 sampai 6.7 (sama dengan `medical-scoring.ts` untuk semua ambang yang dipakai) dan `validations.ts`.

## Letak di aplikasi

Bagian **Skrining geriatri lanjutan** (`id="geriatri_lanjut"`, awalan isian `gl_`, bagian simpan `geriatri_lanjut`):

- layar pemeriksaan sakit: tampil untuk umur 60 tahun ke atas, atau bila sudah ada isiannya;
- layar Kunjungan Sehat dan layanan PTM lansia di Pustu atau Puskesmas: tampil di bawah SKILAS dan AKS;
- layar CKG lansia: belum dipasang (lihat daftar tertunda).

Data: `data/klinis/geriatri-isian.csv` (23 isian), `geriatri-kode.csv` (26 pilihan), `geriatri-ambang.csv` (rentang skor per kategori). Kode: `internal/modules/rajal/geriatri_lanjut.go`. Templat: `templates/partials/geriatri_lanjut.html`.

## Pemetaan Postman 42

| Variabel Postman 42 | Status | Keterangan |
| --- | --- | --- |
| SKILAS (QuestionnaireResponse) | Sudah ada | `internal/lansia`, `skilas.csv`. Tidak diubah. |
| Barthel Index (LOINC 96762-0) | Sudah ada sebagai AKS, pemetaan SATUSEHAT ditunda | AKS memakai skor 0 sampai 20 dan kategori `aks-kategori.csv`. Contoh Postman (skor 13, "Ketergantungan sedang" OI000046) berbeda dari kategori AKS (12 sampai 19 = ringan). Kode jawaban LOINC LA per butir belum dipetakan. |
| Visus mata kanan dan kiri (LOINC 79882-7, 79883-5) | Sudah ada | `mt_visus_ka`, `mt_visus_ki` (skrining PTM). Tidak diulang. |
| Tes berbisik | Sudah ada | `mt_berbisik_*`. |
| Mini-Cog: mengingat kata (LOINC 72234-8) | Baru | `gl_minicog_ingat`. Hanya "Benar 2 kata" (TK000168) berkode. |
| CDT (LOINC 79150-9, komponen 79106-1 dan 79107-9) | Baru | `gl_cdt_angka`, `gl_cdt_jarum`, `gl_cdt_skor` (0 sampai 2), `gl_cdt_interp` (TK000171 untuk gambar benar). |
| Hasil Total Mini-Cog (LOINC 72233-0) | Baru | `gl_minicog_total` (0 sampai 5), `gl_minicog_interp`. |
| Hasil Total AMT (SNOMED 446840000) | Baru, hanya skor | `gl_amt_total` (0 sampai 10). Interpretasi tidak ada ambangnya di sumber. |
| AD8-INA Hasil Total (LOINC 71722-3) | Baru | `gl_ad8_total` (0 sampai 8), `gl_ad8_interp`. |
| SPPB (SNOMED 714283000) | Baru, hanya total | `gl_sppb_total` (0 sampai 12), `gl_sppb_interp`. |
| MNA-SF Hasil Total (TK000195) | Baru, hanya total | `gl_mnasf_total` (0 sampai 14), `gl_mnasf_interp`. |
| SARC-CalF Hasil Total (TK000249) | Baru, hanya total | `gl_sarc_total` (0 sampai 20), `gl_sarc_interp`. |
| Lingkar betis (LOINC 8283-4) | Baru | `gl_lingkar_betis` (cm, satu desimal). |
| IADL Lawton (LOINC 69337-4) | Baru, hanya total | `gl_iadl_total` (0 sampai 8), `gl_iadl_interp` (LA12302-8 untuk mandiri). |
| RAPUH Hasil Total (TK000235) | Baru, hanya total | `gl_rapuh_total` (0 sampai 5), `gl_rapuh_interp` (TK000238 untuk sindrom kerapuhan). |
| Suspek presbikusis garputala (OC000151, bodySite 25577004 dan 89644007) | Baru | `gl_presbikusis_ka`, `gl_presbikusis_ki` (Ya atau Tidak). |
| GDS-4 (LOINC 48542-5) | Menunggu keputusan Zali | Lihat bawah. |

Variabel lain Postman 42 (keluhan, riwayat, alergi, tanda vital, kesadaran, TB, BB, IMT, status psikologis, head to toe, tujuan perawatan, rencana rawat, laboratorium Hb, MCV, albumin, diagnosis, tindakan, resep, edukasi, prognosis, tindak lanjut, kondisi dan cara keluar, resume medis) sudah ditangani oleh bagian S, O, A, P, penunjang, resep, dan akhir pemeriksaan yang ada. Tidak diperiksa ulang satu per satu dalam PR ini.

## Perilaku

- **Hanya mencatat.** Skor total dan interpretasi dimasukkan petugas. Aplikasi tidak menghitung skor dan tidak memilihkan interpretasi.
- **Galat per isian (Indonesia):** skor bukan bilangan bulat atau di luar 0 sampai maksimum instrumen; lingkar betis lebih dari satu desimal atau di atas 100,0; pilihan di luar daftar.
- **Peringatan lunak saat Selesaikan pemeriksaan** (hanya bila bagian diisi, tidak memblokir): skor dicatat tanpa interpretasi; interpretasi dipilih tanpa skor; interpretasi tidak sesuai dengan kategori menurut ambang sumber untuk skor itu (Mini-Cog, AD8-INA, SPPB, MNA-SF, SARC-CalF, IADL, RAPUH). Ambang dibaca dari `geriatri-ambang.csv`, bukan dari kode.
- **Aturan "perlu konfirmasi".** Baris `geriatri-kode.csv` yang sumbernya bertanda "perlu konfirmasi" wajib tanpa sistem dan kode. Pelanggaran ditolak saat katalog dimuat ("bertanda perlu konfirmasi tetapi sistem atau kodenya terisi") dan ditelusuri oleh tes untuk seluruh berkas. Penanda pada `geriatri-isian.csv` (CDT dan AMT) hanya untuk rentang skor, bukan kode, jadi tidak dikenai aturan ini.
- **Batas isian angka.** Skor: hanya angka, paling banyak 5 karakter, lalu dibandingkan dengan maksimum instrumen. Lingkar betis: hanya angka dengan satu pemisah desimal (koma atau titik), paling banyak 6 karakter, tanpa awalan tanda; ini mencegah luapan int pada `antropometri.Persepuluhan`, yang tidak membatasi panjang. Angka nol di depan ("031,5", "007") diterima dan dibaca apa adanya.
- **Peringatan di layar Sehat.** Peringatan geriatri lanjutan tampil di "Perlu ditinjau"; tautan "Lihat" hanya ada bila bagiannya dirender (layanan PTM lansia). Tanpa itu peringatan tampil tanpa tautan.
- **Simpan otomatis di layar sakit.** Galat `gl_` tampil di bawah kolomnya tetapi tidak mengubah lencana Fisik. Berbeda dengan ghpr, indera, dan anthrax, yang galatnya ikut menentukan lencana Fisik (perilaku lama, tidak diubah di PR ini).
- **Tanpa float.** Skor bilangan bulat; lingkar betis dibandingkan sebagai persepuluhan bulat (`antropometri.Persepuluhan`).
- **Berlaku di Kunjungan Sehat.** Bagian ini tidak masuk `bagianSakit`, jadi simpan pada Kunjungan Sehat tidak ditolak. Label pesan galatnya ada di `bagianLintas` (`validasi_simpan.go`). Bagian geriatri lama (SKILAS dan AKS, `geriatri`) tidak disentuh. Isian ditolak per isian pada simpan eksplisit; simpan otomatis tetap menyimpan dan menampilkan galat di bawah kolom.
- **Layar sakit:** isian yang ditolak ditampilkan kembali lewat `timpaIsian` (kasus `geriatri_lanjut`). Pada layar Sehat, penolakan simpan eksplisit menampilkan pesan di atas halaman tanpa mengisi ulang kolom (sama dengan bagian Sehat lain).

## Ketidakkonsistenan sumber (perlu konfirmasi)

1. Contoh Postman Hasil Total Mini-Cog bernilai 4 dengan interpretasi SNOMED 38369006 ("At increased risk for cognitive impairment"). Ambang sumber: 0 sampai 2 berisiko, 3 sampai 5 tidak. Karena bertentangan dengan ambang, kode ini tidak dipakai: sistem dan kode "Kemungkinan gangguan kognitif" dikosongkan dan baris ditandai perlu konfirmasi (SNOMED 38369006 hanya disebut di kolom padanan sebagai catatan).
2. Contoh Postman MNA-SF bernilai 4 dengan interpretasi 129845004 ("At risk for malnutrition"). Ambang sumber: 0 sampai 7 adalah "Malnutrisi", 8 sampai 11 "Berisiko". Karena bertentangan dengan ambang, kode ini tidak dipakai: sistem dan kode "Berisiko malnutrisi" dikosongkan dan baris ditandai perlu konfirmasi (SNOMED 129845004 hanya disebut di kolom padanan sebagai catatan).
3. Contoh Postman GDS-4 bernilai 3 dengan interpretasi "Kemungkinan depresi" (TK000197). SPEC: skor 1 kemungkinan depresi, 2 sampai 4 gangguan depresi.
4. Opsi lingkar betis SARC-CalF Postman: "<= 33 cm pada perempuan" (TK000246). SPEC: kurang dari 33 cm. Batas tepat 33 cm berbeda, jadi poin betis tidak dihitung otomatis.
5. Contoh Barthel Postman (skor 13 = sedang) berbeda dari kategori AKS aplikasi.
6. Rentang skor CDT 0 sampai 2 dan AMT 0 sampai 10 diturunkan dari SPEC (Mini-Cog maksimum 5 = 3 + 2) dan jumlah butir Kuesioner AMT (Q0043). Ditandai perlu konfirmasi di `geriatri-isian.csv`. Aplikasi menolak keras skor di luar rentang itu (CDT lebih dari 2, AMT lebih dari 10), jadi bila rentang sebenarnya berbeda, batasnya harus diubah di CSV.
7. Lingkar betis: Postman memakai LOINC 8283-4 tanpa menyebut sisi (di contoh Postman ini betis kanan). Aplikasi tidak menyimpan sisi. Saat pengiriman FHIR dibuat, sisi (bodySite) harus diputuskan: tambah isian sisi, atau tetapkan betis kanan menurut kebiasaan SKILAS dan SARC-CalF.
8. Label RAPUH skor 0: sumber tidak seragam. SPEC 6.3: "Tidak Ada Kerapuhan (Fit / Robust)"; tabel ringkasan SPEC: "Fit / Sehat"; `medical-scoring.ts`: "Sehat / Bugar (Fit)". Aplikasi memakai "Tidak ada kerapuhan" (SPEC 6.3) dan tidak mengubahnya sampai ada keputusan satu label baku. Postman 42 tidak memuat kode untuk kategori ini.
9. Pilihan tanpa kode di Postman 42: "Benar 0, 1, 3 kata", "Gambar jam tidak benar atau tidak tepat", kategori tidak berisiko atau normal pada semua instrumen, "Pra-kerapuhan", "Tidak ada kerapuhan", "Status gizi normal", "Malnutrisi", tiga kategori IADL selain mandiri.

## Menunggu keputusan Zali

- **Instrumen depresi: GDS-4 atau GDS-15.** SPEC dan SKILAS aplikasi menyebut GDS-4; Postman 42 hanya memuat GDS-4; GDS-15 tidak ada di sumber mana pun. Karena ini keputusan kebijakan, GDS-4 tidak dibuat di PR ini. Bila diputuskan GDS-4, isian `gds4_total`, `gds4_interp`, dan ambang SPEC (0 tidak depresi, 1 kemungkinan, 2 sampai 4 gangguan) cukup ditambahkan di tiga CSV; empat komponen LOINC 48512-8, 48515-1, 48521-9, 48528-4 tersedia di Postman, tetapi arah nilai boolean per butir belum jelas (SPEC memakai "hampa", Postman "worthless").

## Daftar tertunda

1. GDS-4 atau GDS-15 (menunggu keputusan di atas).
2. Butir per instrumen (kuesioner AMT Q0043, AD8-INA Q0052, MNA-SF Q0044, RAPUH Q0034, SARC-CalF Q0035, komponen SPPB berupa waktu jalan 4 meter dan bangkit kursi): Postman hanya memuat satu contoh jawaban dan teks pertanyaan tidak ada di Postman. Teks AD8, SARC-F, RAPUH ada di SPEC tetapi urutan `linkId` Postman belum dicocokkan.
3. Pemetaan Barthel (LOINC 96762-0 dan kode jawaban LA per butir) ke AKS, menunggu keputusan kategori.
4. Bagian geriatri lanjutan pada layar CKG lansia (`rajal_ckg.html`).
5. Penghitungan otomatis poin lingkar betis SARC-CalF (selisih batas 33 cm).
6. Pengiriman FHIR (Observation, QuestionnaireResponse) belum ada; aplikasi baru menyimpan isian dan kodenya.
7. Pemeriksaan satu per satu variabel anamnesis, fisik, penunjang, dan tatalaksana Postman 42 terhadap bagian yang ada.
