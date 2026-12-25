# Catatan uji klasifikasi rute laporan

Berkas uji: `cmd/server/laporan_rute_terklasifikasi_test.go` (nama tes diawali `TestLaporanRute`).

## Masalah yang dijaga

Aturan akses `/rme/laporan` di `cmd/server/main.go` bawaannya `auth.IzinLaporan`, yang juga dipegang `dinkes_bidang`.
Rute daftar per orang yang baru (nama, NIK, alamat) otomatis terbuka bagi Dinkes sampai seseorang menambahkan aturan
`auth.IzinLaporanOrang` (audit F-02, temuan peninjau PR #286). Tes ini membuat kelalaian itu gagal di CI.

## Cara kerja

1. `ruteTerdaftarDariSumber` mem-parse (`go/parser`) semua pemanggilan `HandleFunc`/`Handle` di `internal/modules/**`
   dan `cmd/server/*.go` (bukan tes), lalu menyaring pola di bawah `/rme/laporan`, `/rme/dasbor`, `/rme/klaim`, `/rme/kinerja`.
2. Setiap pola harus ada di tepat satu daftar tetap pada berkas uji: `ruteAgregat` atau `rutePerOrang`. Entri usang
   (ada di daftar, tidak lagi di sumber) juga membuat tes gagal.
3. `TestLaporanRutePerOrang`: dinkes1, dinkes2, admindinkes1 dan peran non-Puskesmas mendapat 403; akun di `Boleh` mendapat 200.
   Rute per orang di bawah `/rme/laporan/` juga wajib punya baris `{Awalan: ..., Izin: auth.IzinLaporanOrang}` di `main.go`.
4. `TestLaporanRuteAgregat`: dinkes_bidang mendapat 200 di setiap GET agregat, dan keluaran (HTML atau sel xlsx) tidak memuat
   NIK 16 digit maupun nama pasien contoh. Data contoh dibuat oleh `siapkanDataLintas`.

## Bila menambah rute baru

- Rute berisi angka agregat atau isian tingkat Puskesmas: tambahkan polanya (mis. `"GET /rme/laporan/xyz"`) ke `ruteAgregat`.
  Bila tes agregat gagal karena memuat NIK atau nama, rute itu sebenarnya per orang.
- Rute berisi data per orang: tambahkan ke `rutePerOrang` (isi `Boleh`, `Param` bila perlu parameter), lalu pasang
  `{Awalan: "/rme/laporan/<jalur>", Izin: auth.IzinLaporanOrang}` di `main.go` sebelum aturan umum tidak lagi berlaku
  (pencocokan awalan; `.xlsx` ikut tertutup).
- Rute dengan izin sendiri (klaim, kinerja) masuk `rutePerOrang` dengan `Boleh` sesuai pemegang izinnya.
- POST hanya diklasifikasi; perilakunya diuji di modul masing-masing.

## Rute yang tidak dapat dievaluasi statis

- Loop `for _, fi := range h.FormIsian` di `internal/modules/laporan/handlers.go` membangun pola dari `"/rme/laporan/"+f`.
  Nilai `f` dikembangkan dari `laporan.FormIsianBaku` (sumber data yang sama dengan `main.go`), hanya bila bentuk sumbernya
  persis `f := strings.TrimPrefix(fi.Rute, "/rme/laporan/")` pada loop `h.FormIsian`. Bila bentuk berubah, tes gagal.
- Pola lain yang tidak bisa dievaluasi dan memuat potongan literal rute dipantau, atau berada di modul laporan, kualitas, pws,
  klaimjkn, kinerja, posyandu, pustu, workspace, membuat tes gagal dengan lokasi berkas. Pola tak terbaca di modul lain
  (mis. memakai `Awalan` modul) diabaikan karena tidak berada di bawah awalan yang dipantau.
- Batas: pola yang dirakit lewat variabel di modul lain dan tidak memuat literal dipantau tidak terdeteksi. Aturan umum
  `/rme/laporan` tetap diuji secara perilaku untuk rute yang diketahui.

## Catatan tinjauan
- Pola rute tanpa metode (`"/rme/laporan/x"`) ikut dipantau; pencocokan awalan memakai awalan polos seperti `auth.Wajib`.
- `Tanpa200` (cetak klaim tanpa parameter) hanya menjaga "bukan 403 dan bukan 5xx"; 404 diterima karena rute butuh parameter `jenis`.
- Pembungkus rute (helper yang memanggil `HandleFunc` di dalamnya) dibaca di dalam helper, bukan di pemanggilnya.
- Pemeriksaan teks aturan `main.go` memakai `strings.Contains` dan bergantung pada format gofmt; yang menangkap aturan hilang adalah `TestLaporanRutePerOrang` (uji perilaku).
