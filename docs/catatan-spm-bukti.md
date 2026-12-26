# Catatan: inti ekspor bukti validasi SPM

Paket: `internal/modules/dinkes/spm` (paket baru, bukan berkas `spm_bukti*.go` di paket dinkes, agar inti tidak bergantung pada handler/service dinkes dan mudah diuji sendiri). Acuan: AGENTS.md 3.2, PRD baris ~157-160.

Status: hanya inti. Tidak ada rute HTTP, tidak ada pengambilan data pasien, tidak ada izin baru, `main.go`/`config.go` tidak disentuh.

## Isi
- `Indikator`, `DaftarIndikator`, `CariIndikator`: 12 indikator, sama dengan `konfigurasi.DaftarTargetAwal` (dijaga tes). Sensitif: `spm_odgj_berat`, `spm_terduga_tb`, `spm_risiko_hiv`.
- `Pseudonim(kunci, indikator, pasienID)`: `SPM-<SINGKAT>-v1-<12 hex besar>`; HMAC-SHA256 atas `indikator 0x00 pasienID`, 48 bit pertama. `pasienID` kosong atau berspasi di tepi ditolak (tidak di-trim diam-diam). Ada tes vektor jawaban-tetap dan tes pemisah 0x00.
- `SamarkanNama` (`B*** S***`, tiga bintang tetap), `SamarkanNIK` (`620301********04`; bukan 16 digit ASCII => 16 bintang).
- `AlamatTerbatas(desa, kecamatan) (Alamat, error)`: membuang karakter Unicode kategori Cc, Cf, Zl, Zp; menolak (galat, bukan mengosongkan) nilai > 100 rune, bukan UTF-8 sah, atau berpola jalan/RT/RW/nomor/telepon (kata `jl`, `jalan`, `gg`, `rt`, `rw`, `no`, `hp`, `telp`, atau 6 digit berurutan dengan pemisah spasi/titik/strip). Pemeriksaan ini heuristik: nilai yang memuat salah satu kata itu sebagai token terpisah (mis. "Kota Rt") ditolak (positif palsu); nama desa Kapuas yang diuji (Pulau Kaladan, Mantangai, Basarang, dll.) lolos. Celah sebaliknya ada (mis. "Dusun Mawar 12 A", huruf fullwidth): lapisan ini hanya tambahan, perlindungan utama adalah Jalan/RT/RW/NoHP tidak pernah disalin. Ekspor ditolak seluruhnya dengan galat tanpa memuat nilai mentah.
- `BarisSumber` (masukan; field identitas, alamat rinci, dan `Ekstra` bertag `json:"-"`) dan `BarisBukti` (keluaran, daftar putih: pseudonym_id, indikator, tanggal, pemenuhan, desa, kecamatan, nama, nik). Jalan, RT/RW, HP, `Ekstra` tidak pernah disalin.
- Gerbang audit: `siapkan` tidak diekspor. `Ekspor(pencatat, pelaku, fasilitasID, indikator, sumber, kunci, mode) (*Hasil, error)` adalah satu-satunya pintu keluar data; `*Hasil` menyimpan baris tak terekspor dan punya `TulisCSV(w)`, `MarshalJSON`, `Jumlah`. Audit dicatat sebelum `Hasil` dikembalikan; audit gagal berarti tidak ada data.
- Audit: sukses `EXPORT_SPM_EVIDENCE`; penolakan kebijakan (indikator tak dikenal, mode tak dikenal, mode lengkap pada indikator sensitif) `DENIED EXPORT_SPM_EVIDENCE`. Target: `indikator=..;mode=..;baris=..;fasilitas=..;pelaku=..` (indikator tak dikenal ditulis `tak_dikenal`, mode tak sah `tidak_valid`). `pelaku` dan `fasilitasID` (id Puskesmas/unit asal data, isolasi tenant) tidak boleh kosong atau memuat `; = CR LF`. Bila pencatatan penolakan gagal, galat penolakan tetap dikembalikan bersama galat pencatatan. `Pencatat` nil, typed-nil, atau yang panik menghasilkan galat, bukan panic.
- Tanggal diformat setelah dikonversi ke Asia/Jakarta (fallback WIB tetap +7).
- Kunci: pemeriksaan sama di `MuatKunci`, `Pseudonim`, dan `siapkan`: minimal 32 byte dan bukan satu byte yang diulang. Hanya itu; tidak ada klaim entropi lain, jadi kunci berpola (mis. `0123..cdef` diulang) masih lolos. Buat kunci acak (`openssl rand -hex 32`).
- CSV: sel diawali `= + - @` tab atau CR diberi awalan apostrof (kolom desa, kecamatan, nama, NIK diuji). Apostrof awalan tampil literal di spreadsheet; itu harga netralisasi rumus.
- `MuatKunci(getenv, lain []string)`: `lain` WAJIB tidak kosong (galat bila nil/kosong); nilai kosong di dalamnya diabaikan.

## Singkatan pseudonim
IBH ibu hamil, IBS ibu bersalin, BBL bayi baru lahir, BLT balita, UPD usia pendidikan dasar, UPR usia produktif, ULN usia lanjut, HT hipertensi, DM diabetes melitus, ODGJ, TB, HIV.

## Kunci
`SPM_PSEUDONYM_KEY`: 32 byte dalam hex 64 karakter. `MuatKunci` membandingkan dengan tiap nilai di `lain` sebagai teks, hex, base64 std, dan base64 URL (dengan/tanpa padding), lalu membandingkan byte hasil dekode. Mengganti kunci mengubah semua pseudonim (versi `v1` ikut dinaikkan bila algoritma berubah).

Kunci aplikasi lain di `internal/config/config.go` (diperiksa langsung): `TOTPKey` (`APP_TOTP_KEY`, base64 32 byte), `DokumenKey` (`APP_DOKUMEN_KEY`), `BridgingKey` (`APP_BRIDGING_KEY`, base64). Bila kosong, `DokumenKey` dan `BridgingKey` diturunkan dari `APP_TOTP_KEY` di modul masing-masing; yang diberikan ke `lain` adalah nilai mentah field config. Tidak ada field `SessionKey`/`SESSION_KEY` di `config.go` dan tidak ditemukan di kode; hanya AGENTS.md baris 145 yang menyebut `SESSION_KEY`, sumbernya belum ada di repo. Bila kunci sesi ada nanti, pemanggil wajib ikut memberikannya.

## Langkah sambungan nanti (belum dikerjakan)
1. Di `main.go`: `k, err := spm.MuatKunci(os.Getenv, []string{cfg.TOTPKey, cfg.DokumenKey, cfg.BridgingKey /* + kunci sesi bila ada */})`. Bila `errors.Is(err, spm.ErrKunciTakAda)`, fitur nonaktif dan server tetap start; galat lain: hentikan start. Jangan log nilai kunci.
2. Rute ekspor WAJIB menjawab 503 bila kunci tidak diatur; dilarang mengekspor tanpa pseudonim atau dengan kunci cadangan.
3. Adaptor `Pencatat` ke `loket.Store.Catat` (aksi `EXPORT_SPM_EVIDENCE` dan `DENIED EXPORT_SPM_EVIDENCE`); `fasilitasID` diambil dari sesi server, bukan dari masukan klien.
4. Izin dan sumber data setelah keputusan kebijakan di bawah.

## Keputusan sengaja
Pseudonim berbeda per indikator: orang yang sama tidak terhubung lintas indikator. Verifikator hanya dapat memeriksa data ganda di dalam satu indikator.

## Keputusan yang menunggu Zali
1. Siapa yang berwenang mengekspor (peran/izin), dan apakah perlu persetujuan dua orang untuk indikator sensitif.
2. Sumber data per orang untuk tiap indikator (tabel/kolom) mengingat Dinkes saat ini memeriksa angka agregat.
3. Definisi "pemenuhan standar" tiap indikator (Permenkes 6/2024) dan sumber tanggal.
4. ODGJ berat: daftar kode jiwa berat kini ada untuk penyamaran laporan (`catatan-penyamaran-jiwa-berat.md`), tetapi sumber data per orang untuk indikator SPM ODGJ belum ada; siapa yang menyusun dan bagaimana validasinya.
5. Apakah ekspor non-sensitif mode lengkap (nama/NIK asli) diizinkan, dan untuk siapa.
6. Retensi, pengiriman, dan kunci pseudonim: siapa memegang dan prosedur rotasi.
7. Pertentangan sumber kunci: AGENTS.md baris 36 menyebut pseudonim dari HMAC-SHA256 `APP_SECRET_KEY + patient_id`, sedangkan baris 145 mewajibkan `SPM_PSEUDONYM_KEY` terpisah. Kode ini mengikuti baris 145. Perlu konfirmasi Zali.
8. Format pseudonim: contoh PRD `SPM-HIV-7F2A9C` (6 hex) berbeda dari implementasi `SPM-HIV-v1-<12 hex>`. Perlu konfirmasi Zali.
