# Catatan: pembatalan berkas Brankas

Keputusan Zali (butir 33): pembatalan berkas hanya oleh pengunggah atau Admin A-Dinkes. Aturan ini berlaku untuk semua kategori, bukan hanya `umum`.

## Aturan

`brankas.Store.Batalkan` memeriksa berurutan:

1. Alasan minimal 5 huruf (`ErrAlasan`).
2. Berkas tidak ada: `ErrTidakAda` (404).
3. Kategori di luar bidang pemanggil (`Boleh(bidang, kategori)`, bidang kosong ikut ditolak): `ErrLingkup` (403).
4. Pemanggil bukan pengunggah dan bidangnya bukan `admin` (aturan di bawah): `ErrBukanPengunggah` (403).
5. Sudah dibatalkan: `ErrSudahBatal` (422).

`ErrBukanPengunggah` membungkus `ErrLingkup` (`%w`), jadi `errors.Is(err, ErrLingkup)` tetap benar dan penolakan dicatat `DENIED CANCEL_VAULT_DOC` lewat `tolakBrankas`. Admin tetap hanya dapat membatalkan berkas pada kategori yang boleh ia akses. Konstanta `brankas.BidangAdmin` harus sama dengan `dinkes.BidangAdmin` (brankas tidak mengimpor dinkes).

Tombol "Batalkan" pada daftar berkas hanya tampil bila `brankas.BolehBatal` bernilai benar (field turunan `BisaBatal` per baris). Pemeriksaan server tetap menjadi penentu.

## Identitas pengunggah (migrasi 0051)

Keputusan Zali (butir 33, lanjutan): pembatalan dicocokkan dengan ID akun, bukan nama tampil.

- Migrasi `00051_brankas_id_pengunggah.sql` menambah `brankas_dokumen.diunggah_oleh_id` (uuid NULL, tipe sama dengan `users.id`). Tanpa foreign key, agar pengelolaan akun tidak menghalangi arsip. Penjaga `brankas_dokumen_jaga` ikut melindungi kolom ini: tidak dapat diubah setelah unggah.
- `Dokumen.OlehID` diisi dari `auth.Session.UserID` (`auth.FromContext`) pada saat unggah, bukan dari username atau nama tampil. `Dokumen.Oleh` (nama tampil) tetap disimpan untuk tampilan dan jejak.
- `BolehBatal(bidang, pemanggilID, pemanggilNama, d)`: kategori harus dalam lingkup bidang pemanggil, lalu berhak bila bidang `admin`, atau berkas ber-ID dan `d.OlehID == pemanggilID`.
- Berkas lama (diunggah sebelum 0051, `OlehID` kosong/NULL): cadangan pencocokan nama tampil persis (`d.Oleh == pemanggilNama`). Admin tetap berhak. Berkas ber-ID tidak pernah dicocokkan lewat nama, jadi mengganti nama tampil tidak menghilangkan hak dan akun bernama sama tidak dapat saling membatalkan.
- Keterbatasan sisa: pada berkas lama, dua akun dengan nama tampil identik masih dapat saling membatalkan, dan pengunggah lama yang sudah ganti nama kehilangan hak (Admin tetap dapat). Tidak ada isian ulang ID untuk berkas lama karena nama tampil tidak cukup untuk menentukan akunnya.
- Sesi tanpa ID (mis. uji unit) tidak pernah cocok dengan berkas ber-ID. Pada Postgres, ID non-UUID ditolak kolom uuid; akun database selalu ber-UUID, akun contoh dalam memori (`demo-...`) hanya dipakai tanpa database.

Tombol "Batalkan" memakai `BolehBatal` yang sama (`dinkes.brankasHalaman`, field `BisaBatal`).

## Pertanyaan yang sudah dijawab

- Simpan ID akun pengunggah di kolom baru? Ya, migrasi 0051 (usulan semula 0050; nomor 0050 dipakai PR lain).
- Berkas lama tanpa ID: Admin saja atau cadangan nama? Cadangan nama persis, ditambah Admin.

## Masih terbuka

- Apakah Admin A-Dinkes boleh membatalkan SEMUA kategori? Saat ini Admin hanya dapat membatalkan kategori yang boleh ia akses, yaitu `laporan_terkunci`. Perilaku ini belum diubah menunggu keputusan Zali.

## Tes

- `internal/modules/brankas/brankas_test.go`: `TestBatalkanHanyaPengunggahAtauAdmin`.
- `cmd/server/brankas_test.go`: `TestDinkesBrankasBatalHanyaPengunggahAtauAdmin` (403 dan DENIED, tombol di HTML, admin, sudah batal, tidak ada).
- `internal/modules/brankas/brankas_test.go`: `TestBatalkanMemakaiIDBukanNama` (nama sama, ID beda ditolak; ganti nama tetap berhak), `TestBolehBatalBerkasLama` (cadangan nama, admin).
- `internal/modules/dinkes/brankas_id_test.go`: `TestBrankasBatalMemakaiIDAkun` (403 untuk akun kembar, tombol di HTML, ganti nama, berkas lama, admin).
- `cmd/server/brankas_postgres_test.go`: kolom `diunggah_oleh_id` tersimpan dan terbaca ulang, berkas lama NULL, kolom tidak dapat diubah (dilewati tanpa `DATABASE_URL_UJI`).
- Tes lama yang disesuaikan: `TestStoreUnggahUnduhBatal` memakai pemanggil "X" untuk membatalkan berkas milik "Petugas"; kini memakai "Petugas".
