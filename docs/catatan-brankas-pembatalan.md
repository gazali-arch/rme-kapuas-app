# Catatan: pembatalan berkas Brankas

Keputusan Zali (butir 33): pembatalan berkas hanya oleh pengunggah atau Admin A-Dinkes. Aturan ini berlaku untuk semua kategori, bukan hanya `umum`.

## Aturan

`brankas.Store.Batalkan` memeriksa berurutan:

1. Alasan minimal 5 huruf (`ErrAlasan`).
2. Berkas tidak ada: `ErrTidakAda` (404).
3. Kategori di luar bidang pemanggil (`Boleh(bidang, kategori)`, bidang kosong ikut ditolak): `ErrLingkup` (403).
4. Pemanggil bukan pengunggah (`Dokumen.Oleh != oleh`) dan bidangnya bukan `admin`: `ErrBukanPengunggah` (403).
5. Sudah dibatalkan: `ErrSudahBatal` (422).

`ErrBukanPengunggah` membungkus `ErrLingkup` (`%w`), jadi `errors.Is(err, ErrLingkup)` tetap benar dan penolakan dicatat `DENIED CANCEL_VAULT_DOC` lewat `tolakBrankas`. Admin tetap hanya dapat membatalkan berkas pada kategori yang boleh ia akses. Konstanta `brankas.BidangAdmin` harus sama dengan `dinkes.BidangAdmin` (brankas tidak mengimpor dinkes).

Tombol "Batalkan" pada daftar berkas hanya tampil bila `brankas.BolehBatal` bernilai benar (field turunan `BisaBatal` per baris). Pemeriksaan server tetap menjadi penentu.

## Keterbatasan identitas

`Dokumen.Oleh` menyimpan nama tampil petugas, bukan ID akun. Dua akun dengan nama tampil sama dapat saling membatalkan berkas. Tidak ada migrasi untuk ini.

## Pertanyaan untuk Zali

Setujukah kami menyimpan ID akun pengunggah di kolom baru (usulan: migrasi nomor 0050, kolom `diunggah_oleh_id` pada tabel dokumen brankas), lalu mencocokkan pembatalan dengan ID itu? Berkas lama tanpa ID hanya dapat dibatalkan oleh Admin, atau dicocokkan dengan nama sebagai cadangan; mohon pilih.

## Tes

- `internal/modules/brankas/brankas_test.go`: `TestBatalkanHanyaPengunggahAtauAdmin`.
- `cmd/server/brankas_test.go`: `TestDinkesBrankasBatalHanyaPengunggahAtauAdmin` (403 dan DENIED, tombol di HTML, admin, sudah batal, tidak ada).
- Tes lama yang disesuaikan: `TestStoreUnggahUnduhBatal` memakai pemanggil "X" untuk membatalkan berkas milik "Petugas"; kini memakai "Petugas".
