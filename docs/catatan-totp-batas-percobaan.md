# Catatan: batas percobaan kode TOTP per akun

Temuan audit F-07: penghitung kode TOTP salah disimpan per sesi dan hilang tiap login sandi berhasil, sehingga pemegang
sandi dapat menebak kode 6 digit tanpa batas dengan masuk ulang. Keputusan Zali (butir 28): hitung per akun.

## Perilaku

- Kunci hitungan adalah ID akun (`sess.UserID`), bukan ID sesi. Login sandi yang berhasil tidak menyentuhnya.
- 5 kode salah (kode autentikator atau kode pemulihan) memblokir tahap TOTP akun itu selama 15 menit. Angka ini sama
  dengan penguncian login sandi (`NewLimiter(5, 15*time.Minute)`); kode memakai `Limiter` yang sama.
- Hitungan direset hanya saat kode benar, atau berakhir sendiri bila 15 menit lewat sejak kegagalan terakhir (jendela
  bergeser pada tiap kegagalan, sama seperti `Limiter` login sandi).
- Selama diblokir, `VerifikasiTOTP` mengembalikan `ErrTOTPDiblokir` tanpa memeriksa kode, jadi kode benar pun ditolak.
  Halaman `/rme/totp` menjawab 429 dengan pesan "Terlalu banyak percobaan. Coba lagi nanti.".
- Satu percobaan dicatat sebelum kode diperiksa, sehingga permintaan serentak tidak dapat melewati batas.
- Saat kegagalan ke-5 sesi diakhiri (perilaku lama). Percobaan berikutnya setelah masuk sandi ulang langsung 429.
- Kegagalan infrastruktur (galat database saat membaca rahasia) tetap menghabiskan satu jatah percobaan.

## Audit

Aksi tetap `FAILED_LOGIN` (AGENTS.md butir 5) dengan target `totp kode salah <username>` untuk tiap kode salah dan
`totp diblokir <username>` saat batas tercapai atau percobaan ditolak karena blokir. Kode yang diketik tidak
pernah masuk jejak. Pembaca jejak yang menyaring `FAILED_LOGIN` tetap melihat kegagalan TOTP; target berawalan `totp` membedakannya.

## Penyimpanan dan batas

Hitungan ada di memori proses (`TOTP.gagal`, `Limiter` dengan mutex), seperti penguncian login sandi. Akibatnya:

- Hilang saat server restart; penyerang yang dapat memicu restart mendapat jatah baru.
- Per instance: bila ada beberapa instance, jatah efektif dikali jumlah instance.
- Entri tidak dibuang otomatis (sama dengan `Limiter` lain); jumlahnya dibatasi jumlah akun.

Tidak ada migrasi. Bila perlu tahan restart atau multi-instance, pindahkan hitungan ke tabel database (nomor migrasi
0050-0059 dicadangkan untuk itu).

## Belum dicakup

Konfirmasi pemasangan TOTP (`KonfirmasiDaftarTOTP`) belum punya batas percobaan; kode calon terikat pada sesi.
