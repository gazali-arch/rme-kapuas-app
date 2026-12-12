# Data laporan berversi

## `formulir-11.csv`: daftar penyakit LB-1 (Formulir 11, Laporan Bulanan Kesakitan Umum)

Ditranskripsi dari Lampiran Permenkes 31/2019 tentang Sistem Informasi Puskesmas (halaman gambar Formulir 11,
`rme-kapuas-referensi/regulasi/permenkes-31-tahun-2019.pdf`). Kolom:

| Kolom | Isi |
|---|---|
| `versi` | `PMK31-2019` |
| `jenis` | `kelompok` (A–O), `penyakit`, atau `sub` (a, b, c di bawah penyakit); penyakit tanpa kode menjadi judul induk |
| `no` | nomor sesuai lampiran |
| `nama` | jenis penyakit sesuai lampiran |
| `icd10` | kode sesuai lampiran, dipisah `;` bila lebih dari satu |
| `catatan` | perbaikan penulisan atau keanehan kode yang perlu diketahui |

Aturan pencocokan diagnosis ke baris (`internal/reporting`):
- Kode lampiran berlaku untuk kode itu dan turunannya: `B37.9` mencakup `B37.9`; `A18` mencakup `A18` dan `A18.x`.
- `F40#` berarti semua kode berawalan `F40`; `F80-90#` berarti kategori F80 sampai F90.
- Bila beberapa baris cocok, baris yang kodenya paling spesifik menang (mis. `B35.4` ke Tinea corporis, `B35.8` ke
  Dermatofitosis). Bila dua baris memakai kode yang persis sama di lampiran (glaukoma akut/kronis H40.2, fraktur
  terbuka/tertutup S52.9, dua erupsi obat L27.0, artritis reumatoid/polimialgia M53.3), kasus dihitung di baris
  pertama. Pembedaan memerlukan kode yang berbeda di daftar resmi berikutnya.
- Diagnosis yang tidak tercantum (mis. ISPA J06, kanker payudara selain C50.9) tidak hilang: masuk kelompok
  **P. LAINNYA** per kategori ICD-10 3 karakter.
- Blok Z00–Z99 dikecualikan (AGENTS 8B.C.1), **kecuali Z21** (HIV/AIDS tanpa komplikasi) yang tercantum sendiri di
  Formulir 11.

Perbaikan penulisan dari lampiran: `K.35.9` → `K35.9`, `H.54` → `H54`, `C69.21` → `C69.2`, `O9212` → `O92.1`,
`O92.02` → `O92.0` (lampiran memakai gaya ICD-10-CM; SATUSEHAT memakai ICD-10 WHO). Kode yang tampak tidak lazim
tetapi tertulis demikian di lampiran (Leukemia D55, Limfadenitis B70, Penyakit ginjal kronik N03, Artritis reumatoid
M53.3) dibiarkan dan diberi catatan; perubahan menunggu konfirmasi Dinkes.

Kasus baru dan lama dihitung per bulan (lihat `docs/rencana-laporan.md`). Kolom laporan mengikuti lampiran: kasus baru per 10 kelompok umur (0–7 hr, 8–28 hr, 1–11 bl, 1–4, 5–9, 10–14, 15–19,
20–44, 45–59, >59 th), jumlah kasus baru L, P, JML, lalu kasus lama L, P, JML.
