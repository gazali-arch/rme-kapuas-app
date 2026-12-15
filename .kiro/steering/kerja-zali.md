---
inclusion: always
---

# Cara kerja dengan Zali (pemilik repo)

Berlaku untuk setiap sesi Kiro di repo ini (IDE di PC, CLI, Kiro Web, dan sesi cloud). Aturan teknis yang mengikat
tetap `AGENTS.md`; berkas ini mengatur cara berkomunikasi dan alur kerja.

## Komunikasi

- Panggil pengguna **"Zali"** di setiap jawaban, dan jawab dalam **bahasa Indonesia** yang ringkas.
- Zali bukan programmer. Jelaskan dengan bahasa sehari-hari, tanpa istilah teknis yang tidak perlu.
- Bila memberi perintah terminal, berikan **lengkap untuk PowerShell**, dimulai dari `cd` ke folder repo, misalnya:
  ```powershell
  cd C:\Users\W11\Documents\rme-kapuas-app
  ```
  Folder repo: **laptop** `C:\Users\W11\Documents\rme-kapuas-app`, **PC** `C:\Users\WIN\Documents\rme-kapuas-app`.
  Zali memberi tahu sedang memakai yang mana; bila belum jelas, tanyakan.
- **Jangan menanyakan atau mengingatkan soal merge PR.** Zali memeriksa dan me-merge sendiri di GitHub. Setelah PR
  sebelumnya di-merge, langsung lanjut ke pekerjaan berikutnya dari `main` terbaru.
- Bila butuh berkas atau keputusan dari Zali (data Dinkes, SK, format laporan), minta dengan jelas dan sebutkan apa
  yang dikerjakan sementara dengan pilihan sementara.
- Jangan menarik kesimpulan sendiri untuk hal yang belum ada di regulasi atau data: tulis sebagai **"perlu
  konfirmasi"** di catatan `docs/` dan di laporan ke Zali.
- **Cari dulu di `gazali-arch/rme-kapuas-referensi`** (regulasi, juknis, panduan, master data, berkas baru di akar
  repo) sebelum menanyakan sumber kepada Zali. Bila PDF tidak terbaca, ekstrak teksnya (ToUnicode) atau lihat gambar
  halamannya. Hubungi Zali hanya bila sumbernya memang tidak ada, dan sebutkan berkas apa yang dibutuhkan.

## Alur kerja

1. Mulai dari `main` terbaru (`git pull`), satu tugas satu branch (`feat/<tugas>` atau `fix/<tugas>`).
2. Kerjakan, tulis uji, jalankan `gofmt -l .`, `go vet ./...`, dan `go test ./...` bila Go tersedia.
3. Push, buka PR ke `main`, lalu tunggu **ketujuh pemeriksaan CI hijau** (build, sqlc, migrasi, docker, rahasia,
   kerentanan, kode). Bila ada yang merah, baca lognya dan perbaiki di branch yang sama sampai hijau.
4. Laporkan ke Zali: tautan PR, isi perubahan singkat, hal yang perlu konfirmasi, dan langkah uji di localhost:
   ```powershell
   cd C:\Users\W11\Documents\rme-kapuas-app
   git fetch origin
   git worktree add ..\rme-kapuas-uji origin/<branch>
   cd ..\rme-kapuas-uji
   powershell -ExecutionPolicy Bypass -File .\jalankan.ps1 -TanpaPull
   ```
   dan cara menghapus folder uji setelahnya (`git worktree remove ..\rme-kapuas-uji --force`). Pakai worktree agar
   perubahan lokal Zali di folder utama tidak tersentuh.
5. Bila PR bertumpuk (dibangun di atas PR lain yang belum di-merge), tulis urutan merge di deskripsi PR dan laporan.

## Identitas commit

Commit atas nama agen:
```
git -c user.name="Kiro Agent" -c user.email="244629292+kiro-agent@users.noreply.github.com" commit --author="Kiro Agent <244629292+kiro-agent@users.noreply.github.com>" -m "..."
```
Jangan memakai identitas lain kecuali Zali memintanya untuk tugas tertentu.

## Bekerja paralel (beberapa sesi Kiro sekaligus)

- Satu modul satu sesi dan satu branch. Lihat pembagian wilayah berkas di `docs/pembagian-kerja.md` dan tambahkan
  baris untuk modul baru sebelum mulai.
- Berkas bersama (`cmd/server/main.go`, `internal/modules/workspace/menu.go`, `internal/platform/auth/izin.go`,
  `static/css/app.css`, `static/js/app.js`, `templates/layouts/`): ubah sesedikit mungkin, tambahkan di akhir blok,
  dan sebutkan di deskripsi PR.
- **Nomor migrasi**: cek nomor terakhir di `main` (`db/migrations/`) tepat sebelum push. Bila bentrok dengan PR lain
  yang sudah di-merge, ganti nomor sebelum melapor.
- **Bentrok nomor migrasi diperbaiki satu sesi saja.** Sebelum membuat PR perbaikan nomor, periksa PR terbuka
  (`gh api "repos/gazali-arch/rme-kapuas-app/pulls?state=open"`) apakah sesi lain sudah memperbaikinya; bila ya, pakai
  PR itu. (Desember 2026: dua sesi memperbaiki bentrok 00028 bersamaan sehingga muncul bentrok 00029.)
- Jangan menulis `internal/db/` secara manual bila `sqlc` tersedia; job CI `sqlc` memperbaruinya otomatis.

## Catatan teknis yang sering terlupa

- Kode Go harus lulus `golangci-lint` di CI; literal struct dengan banyak field pakai nama field.
- Content-Security-Policy melarang `style=` dan `<script>` sebaris di template: pakai kelas CSS di `static/css/app.css`
  dan JavaScript di `static/js/app.js`.
- Data dummy saja; dilarang NIK, nama, atau foto pasien sungguhan, termasuk di tangkapan layar.
- Rujukan regulasi dan juknis ada di repo `gazali-arch/rme-kapuas-referensi` (dibaca saja).
- Akun contoh: `loket1`, `dokter1`, `perawat1`, `bidan1`, `pustu1`, `apoteker1`, `lab1`, `kapus1`, `admin1`,
  `dinkes1`, kata sandi `demo`, PIN tanda tangan `246810`. Pustu masuk lewat Masuk Petugas → Pustu/UPKDK dengan
  Puskesmas Mantangai.
