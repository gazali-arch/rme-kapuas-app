# Registri QR dokumen (tabel `dokumen_terbit`, migrasi 00067)

Kode QR dokumen resmi adalah `HMAC(kunci, jenis|nomor)` (22 karakter). Sebelum registri, verifikasi publik memindai
kunjungan, rawat inap, stok, dan seterusnya di memori (jendela 90 hari) sambil menghitung HMAC, sehingga dokumen yang
lebih lama atau yang sudah tidak ada di memori "tidak ditemukan". Registri menyimpan ringkasan publik tiap dokumen yang
QR-nya dicetak, dan verifikasi memakainya lebih dulu.

## Isi tabel (keputusan Zali: Opsi A)

Hanya yang sudah tampil di halaman verifikasi publik: kode, jenis (`KWT`, `LAB`, `LKD`, `RMR`, `RJK`, `SKI`, `SBBK`,
`SKL`, `SKS`), nomor, fasilitas penerbit, judul dan nama faskes, nama **yang sudah disamarkan**, penandatangan (nama,
peran, waktu), `sidik_sah` saat dicetak, versi kunci, status (`SAH`, `DIBATALKAN`, `DIGANTI`) beserta waktu dan alasannya.
Tidak ada NIK, `patient_id`, `encounter_id`, diagnosis, isi dokumen, maupun PIN (PIN dihitung ulang dari HMAC). Tanpa
foreign key ke tabel berpartisi atau tabel sumber.

Data klinis tidak diduplikasi ke tabel ini. Rincian setelah PIN dibaca dari sumbernya (memori). Untuk dokumen di luar
jendela memori, PIN yang cocok menampilkan "Rincian tidak tersedia daring, hubungi Puskesmas penerbit." Membaca rincian
dari tabel sumber PostgreSQL per jenis dokumen adalah PR lanjutan.

## Alur

- **Cetak.** Setiap handler PDF memanggil `Registri.Daftarkan` sebelum PDF dibuat (`Handler.daftarkan`). Idempoten per
  kode. Gagal-tertutup: bila registri tidak dapat ditulis, PDF tidak dicetak dan pengguna kembali ke halaman asal dengan
  pesan "PDF resmi belum berhasil dibuat. Coba lagi" (`?pdf=gagal`, pesan yang sudah ada di halaman tiap dokumen).
- **Verifikasi publik.** `Pemeriksa.Periksa` mencari kode di registri. Terdaftar: dokumen yang masih ada di memori memakai
  isi hidup (sidik dihitung ulang, rincian tersedia), selain itu ringkasan registri. Tidak terdaftar (dicetak sebelum
  registri ada): memindai memori, lalu mendaftarkannya dengan status aktual (pengisian malas). Registri tidak terbaca:
  halaman menampilkan gangguan sementara (HTTP 503), bukan "tidak ditemukan".
- **Status.** `Daftarkan` menulis status aktual, bukan selalu SAH. Status hanya bergeser dari SAH ke DIBATALKAN atau
  DIGANTI; trigger database menolak perubahan kolom ringkasan dan menolak status kembali ke SAH. `UbahStatus` bekerja
  menurut `(jenis, nomor, facility_id)` sehingga semua versi cetak (kode berbeda setelah rotasi kunci) ikut berubah, dan
  nol baris terpengaruh bukan galat (dokumen dibatalkan sebelum pernah dicetak).
- **Mode tanpa database.** `Pemeriksa.Reg` nil: perilaku lama (memindai memori), tanpa store baru di RAM.

## Jalur batal dan ganti yang diperiksa

| Jenis | Jalur batal/ganti | Penanganan |
|---|---|---|
| KWT kuitansi | `loket.BatalkanKuitansi` (hari pembayaran, nomor lama dikosongkan) | Ditandai DIBATALKAN lewat `SetKuitansiBatal` |
| SBBK | `apotek.KoreksiSBBK` (jurnal balik) | Ditandai DIBATALKAN lewat `SetSBBKDikoreksi`; cetak ulang SBBK terkoreksi didaftarkan DIBATALKAN |
| LAB, LKD, SKS, RJK, RMR, SKI, SKL | Tidak ditemukan jalur batal atau ganti di kode (hasil lab dan labkesda final, surat sakit append-only, pemeriksaan terkunci, perubahan lewat Addendum) | Tidak ada hook; status tetap SAH |

Kegagalan menandai status tidak membatalkan pembatalan/koreksi yang sudah tersimpan. Galatnya dicatat di log dan jejak
(`REGISTRI_QR_GAGAL ...`). Selama dokumen masih di memori, verifikasi memakai keadaan hidup, jadi status registri yang
tertinggal baru berdampak setelah dokumen keluar dari jendela memori.

## Belum

- Rincian pasca-PIN dari tabel sumber untuk dokumen di luar jendela memori.
- Isi ulang dokumen lama lewat perintah tersendiri (sementara cukup pengisian malas).
- Pemakaian `DIGANTI` dan rotasi `kunci_versi` (kolom dan aturannya sudah ada, belum dipakai alur mana pun).
- Pesan khusus "registri gagal" pada cetak: sementara memakai pesan `pdf=gagal` yang sudah ada.
