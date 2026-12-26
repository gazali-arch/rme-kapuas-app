# Catatan: jejak aksi A-Dinkes (butir 31, audit T-06/F-10)

## Cakupan

1. **FacilityID jejak = unit yang datanya dibaca.** Sebelumnya `facility_id` diambil dari cookie `rme-unit`. Tanpa
   cookie nilainya kosong, atau tidak sama dengan unit yang dibaca handler (`UnitByID` jatuh ke Puskesmas bawaan).
   Sekarang:
   - `laporan/*` (VIEW dan EXPORT_DATA Formulir 5, 10, 11, 13, 14, 15, 19, isian, kunjungan rumah, PWS, pengesahan):
     `h.olehUnit(r, b.Unit.ID)`.
   - `kualitas/*`: `pelakuUnit(r, u.ID)`. `klaimjkn/*`: `pelakuUnit(r, d.Unit.ID)`.
   - `kinerja/*` sudah memakai `sess.Pelaku(unit.ID)`; tidak diubah.
   - `dinkes/*`: `h.catat` mengosongkan FacilityID secara eksplisit. `h.catatUnit` dipakai untuk aksi per unit
     (buka kunci dan kunci kembali: unit target; DENIED buka kunci: FacilityID unit target bila dikenal, selain itu kosong; target dibentuk dari unit yang sudah
     divalidasi dan bulan berformat `2006-01`, selain itu tertulis "unit tidak sah" dan "bulan tidak sah", sehingga
     input form mentah tidak masuk jejak).
2. **Kueri `AuditTerbaruPeran`** (`db/queries/audit.sql`, hasil `sqlc generate` di `internal/db/audit.sql.go`) dan
   metode `TerbaruPeran(ctx, peran, awalan, n)` pada `audit.Pencatat` (Memori dan Postgres). `n` dibatasi 1..500.
   Filter `occurred_at >= now() - interval '90 days'` menjaga partition pruning. Memori memakai batas 90 hari yang
   sama (`audit.JendelaPeran`, dihitung dari `Entri.Waktu` terhadap `time.Now`). Metode ini lintas unit; komentar
   antarmuka menyatakannya.
   - **Filter aksi di SQL.** `awalan` opsional: `action LIKE awalan || '%'`, dengan `\`, `%`, `_` di-escape
     (`escapeLike`). Sebelumnya filter hanya menyaring 500 baris terbaru.
   - **Migrasi 00052** (`db/migrations/00052_indeks_audit_dinkes.sql`): indeks parsial
     `audit_logs_dinkes_waktu (occurred_at DESC, id DESC) WHERE active_role = 'dinkes_bidang'` pada tabel induk
     berpartisi `audit_logs`. PostgreSQL 11+ membuat indeks turunan pada setiap partisi yang ada (termasuk
     `audit_logs_default`) dan partisi baru dari `ensure_audit_partitions` (00001/00041, `CREATE TABLE ... PARTITION OF`)
     mewarisinya. Tanpa `CONCURRENTLY` (tidak didukung pada induk berpartisi; goose berjalan dalam transaksi). Pembangunan
     indeks menahan INSERT ke partisi selama berjalan; tabel audit kecil di awal, jadi dapat diterima. Hak `rme_app`
     tidak berubah (indeks tidak membawa hak; trigger tolak ubah/hapus tidak terkait). **EXPLAIN belum dijalankan**
     (tidak ada PostgreSQL di sandbox): pemakaian indeks oleh planner dan keabsahan migrasi pada PG 16 belum diuji
     di sini; jalankan `EXPLAIN (ANALYZE, BUFFERS)` kueri `AuditTerbaruPeran` di basis uji sebelum rilis.
3. **Layar `GET /dinkes/jejak`** (`templates/pages/dinkes_jejak.html`, tab "Jejak" di `templates/layouts/dinkes.html`).

## Perilaku layar /dinkes/jejak

- Hanya bidang `admin`. Bidang lain: 403 dan jejak `DENIED VIEW A-Dinkes jejak`. Bidang kosong ditolak middleware
  seperti layar Dinkes lain. Peran Puskesmas 403, tanpa sesi 303.
- Tab Jejak tampil di menu semua bidang karena `layouts/dinkes.html` juga dipakai halaman GFK (`gfk.page`) yang tidak
  punya bidang sesi; bidang non-admin yang mengkliknya mendapat 403. Itu berupa `http.Error` teks polos lewat
  `tolakBidang`, pola yang sama dengan semua layar Dinkes lain (tidak ada helper halaman 403 ramah di paket dinkes),
  sehingga dibiarkan; `web.Base` tidak diubah.
- Entri disamarkan lewat `audit.SamarkanDaftar` sebelum tampil (deret 8+ digit, No. RM, kode ICD lama), seperti
  `/rme/admin/jejak`.
- Menampilkan sampai 200 entri terbaru peran `dinkes_bidang` lintas unit: waktu (WIB), username, aksi, unit, target.
  Unit diambil dari nama Puskesmas menurut FacilityID; kosong ditulis "Kabupaten".
- Target dipotong 200 rune dan di-escape oleh `html/template`. Kolom `detail` tidak dibaca dan tidak ditampilkan.
- Filter `?aksi=` berupa awalan, maksimal 40 karakter dari huruf, angka, spasi, `_`, `.`, `-`, dijalankan di SQL
  (500 baris terbaru yang cocok, bukan 500 baris terbaru lalu disaring). Nilai lain diabaikan dengan catatan tetap;
  nilai tidak dipantulkan.
- Mencatat `VIEW A-Dinkes jejak` dengan FacilityID kosong. Tanpa ekspor.

## Keputusan teknis

- **FacilityID kosong untuk aksi kabupaten.** Tutup buku semua unit, konfigurasi, sistem, brankas, peringatan dini,
  peta desa, dan jejak tidak membaca data satu Puskesmas. Jika memakai cookie, jejak akan menuduh Puskesmas tertentu
  "dibuka Dinkes" padahal bukan, dan hasil `Terbaru(facilityID)` di `/rme/admin/jejak` Puskesmas itu menjadi
  menyesatkan. Kosong juga menjadikan layar jejak Dinkes sumber tunggal aksi tingkat kabupaten.
- **FacilityID dari unit yang dipakai handler**, bukan dari `auth.UnitID(r)` mentah. Untuk Puskesmas, jejak muncul di
  `/rme/admin/jejak` unit yang datanya dibuka (butir b: Puskesmas melihat Dinkes membuka/mengekspor datanya).
- **Lingkup kabupaten (`lingkup=kab`)**: FacilityID jejak dikosongkan (`h.olehLingkup` di `laporan/handlers.go`,
  dipakai di Formulir 5, 10, 11/13 dan isian, 15, 19). Target tetap `unit-tampilan periode kab`. Lingkup lain
  (unit, desa, luar wilayah) tetap FacilityID unit tampilan. Akibatnya Puskesmas TIDAK melihat akses lingkup
  kabupaten di `/rme/admin/jejak` miliknya; aksi itu hanya terlihat di `/dinkes/jejak`.
- Pembaca jejak layar Dinkes adalah antarmuka kecil `SumberJejak` (diisi `dk.Jejak = aud` di `cmd/server/main.go`),
  sehingga paket `loket` tidak diubah.

## Tes

- `internal/platform/audit`: `TestMemoriTerbaruPeran*`, bagian `TerbaruPeran` di `TestPostgres` (dilewati tanpa
  `DATABASE_URL_UJI`).
- `cmd/server/jejak_dinkes_test.go`: FacilityID laporan tanpa cookie dan dengan cookie, FacilityID kosong untuk aksi
  `/dinkes/*`, DENIED buka kunci, layar jejak (200/403/303, XSS, filter, tab).
- Tes lama disesuaikan: `laporan/gagal_tertutup_test.go` (`TestEksporTercatatTepatSekaliBilaJejakNormal`) membaca
  `TerbaruPeran` dan memeriksa FacilityID unit, tidak lagi `Terbaru("")` yang bergantung pada FacilityID kosong.
  `cmd/server/dinkes_akses_lintas_test.go`: rute `GET /dinkes/jejak` ditambahkan ke `ruteDinkesTetap`.
  Pencatat uji (`pencatatGagal`, `pencatatTunggu`) mendapat metode `TerbaruPeran`.

## Sisa (belum dikerjakan)

- Jalur per orang di modul lain (pustu, posyandu, rajal, dokumen) belum memakai FacilityID unit yang dibaca;
  modul itu di luar wilayah PR ini.
- Layar jejak memuat paling banyak 500 entri terbaru dalam 90 hari, lalu menampilkan 200; tanpa penelusuran lebih lama
  dan tanpa ekspor.
