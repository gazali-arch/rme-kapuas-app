# Satu fungsi penetral rumus untuk semua ekspor (keputusan butir 35)

Sebelumnya ada enam salinan dengan aturan berbeda. Sekarang `internal/platform/ekspor.Aman` dipakai di `apotek`, `gfk`,
`kinerja`, `labkesda`, `laporan`, dan CSV bukti SPM (`dinkes/spm`).

- Sel yang (setelah spasi di depan) berawalan `=`, `+`, `-`, `@`, tab, CR, atau LF diberi awalan apostrof.
- Spasi di depan yang dilewati mencakup spasi Unicode (mis. NBSP), tetapi bukan tab, CR, LF. Itu aturan versi labkesda,
  yang paling ketat. Akibatnya sel yang diawali NBSP lalu `=` kini juga berapostrof (sebelumnya lolos di apotek, gfk, kinerja, laporan, dan CSV SPM);
  menambah apostrof pada sel yang tidak perlu tidak berbahaya.
- CSV bukti SPM sebelumnya tidak menangani LF dan spasi di depan; kini ditangani.
- Tes: `internal/platform/ekspor/ekspor_test.go` menggabungkan kasus semua salinan lama.

## Belum
`internal/modules/loket/rekap.go` (`setTeksAman`) masih punya salinan lama yang tidak menangani LF dan spasi di depan.
Modul loket tidak disentuh dalam PR ini karena dipegang sesi lain; perlu izin Zali.

## Tes sisi pemanggil
`laporan/aman_xlsx_test.go` memastikan F15 menetralkan NIK, nama, alamat, diagnosis, dan ICD berawalan rumus. Tes serupa untuk
`kinerja` belum ada: `BuatXLSX` ternyata membuat dua lembar bernama "Ringkasan" (lihat PR terpisah), sehingga isi lembar
Ringkasan tidak dapat dibaca kembali. Tes ditambahkan di PR perbaikan itu.
