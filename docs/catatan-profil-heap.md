# Profil Heap 100 Ribu & 300 Ribu Kunjungan (Gelombang 3 — Langkah 0)

Dokumen ini mencatat pengukuran nyata (**bukan perkiraan**) pemakaian RAM enam `Store` utama (`loket`, `rajal`, `apotek`, `lab`, `labkesda`, `ranap`) pada jendela muat 90 hari (`loket.JendelaMuat`) di skala 26 Puskesmas, sebagai *baseline* sebelum penerapan eviction 45 hari.

## Lingkungan & Asumsi Data

- **Mesin uji:** Linux `amd64`, 4 vCPU, RAM 15 GiB, Go `1.26.12` (tanpa `-race` agar angka heap mencerminkan kondisi runtime produksi).
- **Target produksi:** 8 GB RAM / 4 vCPU, batas acuan container Go **3 GiB** (`3.072 MiB`).
- **Jalur muat:** seluruh modul dimuat melalui `PakaiPenyimpan(...)` memakai *stub* `Penyimpan` sintetis di `cmd/server/heap_beban_test.go` (tanpa I/O PostgreSQL; tidak menambah *store in-memory* di kode produksi).
- **Komposisi data sintetis (skala `N` = `N` pasien + `N` kunjungan 90 hari):**
  - `loket`: `N` pasien (10% anak tanpa NIK + NIK ibu, 70% BPJS aktif, 2% darurat) + `N` kunjungan (termasuk `Pembayaran`/kuitansi).
  - `rajal`: `N` pemeriksaan (keluhan, TTV, SOAP S/O/A/P, 1–2 diagnosis, 75% berisi 2–3 item resep, 20% order lab, 15% tindakan, TTD elektronik) + 2% kunjungan ber-addendum.
  - `apotek`: stok batch 27 lokasi (26 Puskesmas + GFK × 30 obat × 2 batch = 1.620 batch) + 75% penyerahan (2–3 baris obat + alokasi + 3 telaah) + 200 distribusi + 100 SBBK.
  - `lab`: 20% hasil tervalidasi (3 parameter).
  - `labkesda`: 2% spesimen rujukan (2 tes, map hasil, 3 langkah riwayat).
  - `ranap`: 3% episode rawat inap di Puskesmas Ranap (4 observasi, 3 CPPT, 2 obat × 3 MAR, resume pulang) + 5% triase UGD + 3% klaim.

## Hasil Pengukuran Nyata

### Skala 100.000 pasien + 100.000 kunjungan (90 hari)

| Modul | Entri | Waktu Muat | Delta HeapAlloc | Puncak HeapAlloc | Kumulatif HeapAlloc | HeapInuse | NumGC | Goroutine |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `loket` (pasien + kunjungan) | 200.000 | 1,089 s | 194,5 MB | 225,2 MB | 201,5 MB | 212,3 MB | 12 | 2 |
| `rajal` (enc + addendum) | 102.000 | 142 ms | 183,2 MB | 388,7 MB | 384,6 MB | 399,9 MB | 15 | 2 |
| `apotek` (serah + stok + dist + sbbk) | 76.920 | 52 ms | 87,7 MB | 475,8 MB | 472,3 MB | 487,0 MB | 17 | 2 |
| `lab` (hasil) | 20.000 | 7 ms | 10,6 MB | 483,8 MB | 482,9 MB | 497,9 MB | 19 | 2 |
| `labkesda` (spesimen) | 2.000 | 1 ms | 2,4 MB | 485,5 MB | 485,3 MB | 500,3 MB | 21 | 2 |
| `ranap` (episode + triase + klaim) | 11.000 | 4 ms | 14,8 MB | 500,6 MB | 500,2 MB | 515,4 MB | 23 | 2 |
| **TOTAL** | **411.920** | **1,296 s** | — | **500,6 MB** | **500,2 MB** | **515,4 MB (16,8% dari 3 GB)** | **23** | **2** |

`Sys`: **536,5 MB**.

### Skala 300.000 pasien + 300.000 kunjungan (90 hari)

| Modul | Entri | Waktu Muat | Delta HeapAlloc | Puncak HeapAlloc | Kumulatif HeapAlloc | HeapInuse | NumGC | Goroutine |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `loket` (pasien + kunjungan) | 600.000 | 5,062 s | 581,2 MB | 672,0 MB | 588,2 MB | 615,7 MB | 37 | 2 |
| `rajal` (enc + addendum) | 306.000 | 1,139 s | 552,6 MB | 1.156,4 MB | 1.140,9 MB | 1.179,7 MB | 40 | 2 |
| `apotek` (serah + stok + dist + sbbk) | 226.920 | 273 ms | 260,4 MB | 1.409,8 MB | 1.401,3 MB | 1.442,2 MB | 42 | 2 |
| `lab` (hasil) | 60.000 | 37 ms | 32,5 MB | 1.437,0 MB | 1.433,8 MB | 1.475,5 MB | 44 | 2 |
| `labkesda` (spesimen) | 6.000 | 3 ms | 7,1 MB | 1.441,1 MB | 1.440,9 MB | 1.482,6 MB | 46 | 2 |
| `ranap` (episode + triase + klaim) | 33.000 | 15 ms | 44,8 MB | 1.487,2 MB | 1.485,7 MB | 1.528,0 MB | 48 | 2 |
| **TOTAL** | **1.231.920** | **6,528 s** | — | **1.487,2 MB** | **1.485,7 MB** | **1.528,0 MB (49,7% dari 3 GB)** | **48** | **2** |

`Sys`: **1.569,7 MB**.

## Pertumbuhan per 100.000 Kunjungan & Catatan Kapasitas

Dihitung dari selisih skala `100.000` → `300.000`:

- **`HeapAlloc`:** **+492,7 MB / 100k kunjungan**
- **`HeapInuse`:** **+506,3 MB / 100k kunjungan**
- **`Sys`:** **+516,6 MB / 100k kunjungan**

Tiga penyumbang terbesar pada 300k kunjungan (93,8% dari total `HeapAlloc`):
1. `loket` (`581,2 MB`) — peta pasien + indeks pencarian + 300k kunjungan.
2. `rajal` (`552,6 MB`) — 300k `Encounter` beserta map `Fields`/`Multi`, `Dx`, `Resep`, `Tindakan`.
3. `apotek` (`260,4 MB`) — 225k `Penyerahan` beserta baris obat dan alokasi batch.

Pada 300k pasien + 300k kunjungan, `HeapInuse` tercatat **1.528,0 MB (49,7% dari batas container Go 3 GB)**. Belum termasuk overhead PostgreSQL driver, sesi aktif, buffer HTTP/Typst serentak, serta lonjakan sementara saat GC (`GOGC` bawaan) sehingga eviction kunjungan/pemeriksaan/penyerahan 45 hari tetap penting untuk menjaga ruang aman di server 8 GB RAM.

> **Catatan:** angka di atas hanya mencakup 6 store klinis utama dengan data sintetis tanpa beban HTTP serentak maupun PostgreSQL. Puncak `HeapAlloc` di atas diukur setelah slice input selesai dibangun oleh helper lokal dan `PakaiPenyimpan` selesai dipanggil (sebelum `runtime.GC()`).

## Panel Kesehatan Sistem (`/dinkes/sistem`)

Panel Kesehatan Sistem A-Dinkes kini menampilkan:
- `HeapAlloc`, `HeapInuse`, `Sys` (MB), persentase terhadap batas (`debug.SetMemoryLimit(-1)` atau bawaan 3 GiB), `NumGC`, dan jumlah goroutine.
- Penilaian ambang operasional **Memori aplikasi** (Baik `< 70%`, Perlu perhatian `70%–84%`, Kritis `≥ 85%`).
- Tabel jumlah entri di memori per modul dari `JumlahEntri()` (O(1), hanya membaca `len(...)`, tanpa data pasien).

## Cara Mengulang

Tes skala besar dipagari variabel lingkungan `SIKDA_UJI_BEBAN=1` sehingga `go test -race ./...` di CI tidak melambat atau kehabisan RAM. Tes ringan (`TestProfilHeapRingan`, skala 100 kunjungan) tetap selalu berjalan di CI.

```bash
SIKDA_UJI_BEBAN=1 go test -v -run TestProfilHeapSkalaBesar -timeout 15m ./cmd/server
```
