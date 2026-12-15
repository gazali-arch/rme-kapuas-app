// Template baku Keterangan Lahir (format Buku KIA 2024), dipakai seragam 26 Puskesmas (AGENTS 5).
// Versi template ditulis di data (d.versi) dan tercetak di kaki halaman. Kop memakai data Puskesmas, bukan berkas
// template lain. Semua isi berasal dari data.json sebagai teks biasa (tidak dievaluasi sebagai markup).
#let d = json("data.json")

#set document(title: "Keterangan Lahir " + d.no, author: d.unit.nama)
#set page(
  paper: "a4",
  margin: (x: 2.2cm, top: 1.8cm, bottom: 2cm),
  fill: white,
  footer: context [
    #set text(size: 7.5pt, fill: luma(80))
    #grid(columns: (1fr, auto),
      [Template #d.versi · dicetak #d.dicetak WIB],
      [Halaman #counter(page).display()],
    )
  ],
)
#set text(font: "Roboto", size: 10.5pt, lang: "id", fill: black)
#set par(leading: 0.62em)

#let mono(t) = text(font: "Roboto Mono", t)
#let isian(..pasangan) = grid(
  columns: (4.6cm, 1fr),
  column-gutter: 6pt,
  row-gutter: 7pt,
  ..pasangan.pos().map(p => (p.at(0), [: #p.at(1)])).flatten(),
)

#align(center)[
  #text(size: 13pt, weight: "bold")[#upper(d.unit.nama)] \
  #text(size: 9pt)[#d.unit.alamat] \
  #text(size: 9pt)[Kode Puskesmas #d.unit.kode]
]
#v(-2pt)
#line(length: 100%, stroke: 0.9pt)
#v(6pt)

#align(center)[
  #text(size: 14pt, weight: "bold", tracking: 1pt)[KETERANGAN LAHIR] \
  No. #mono(d.no)
]
#v(8pt)

Yang bertanda tangan di bawah ini menerangkan bahwa pada hari #d.hari, tanggal #d.tanggal, pukul #d.jam WIB,
telah lahir seorang bayi:

#isian(
  ("Jenis kelamin", d.jk),
  ("Jenis kelahiran", d.jenis),
  ("Anak ke-", d.anak_ke),
  ("Usia gestasi", d.gestasi),
  ("Berat lahir", d.bb),
  ("Panjang badan", d.pb),
  ("Lingkar kepala", d.lk),
  ("Tempat lahir", d.unit.nama + ", " + d.unit.alamat),
  ("Diberi nama", strong(d.nama_bayi)),
)

#v(6pt)
Dari orang tua:

#isian(
  ("Nama ibu", d.ibu.nama + ", umur " + d.ibu.umur),
  ("NIK ibu", mono(d.ibu.nik)),
  ("Nama ayah", d.ayah.nama),
  ("NIK ayah", mono(d.ayah.nik)),
  ("Pekerjaan", d.ayah.pekerjaan),
  ("Alamat", d.ibu.alamat),
)

#v(18pt)
#grid(
  columns: (1fr, 1fr, 1fr),
  align: center,
  [Saksi I #v(36pt) ( #d.saksi1 )],
  [Saksi II #v(36pt) ( #d.saksi2 )],
  [Penolong kelahiran #v(36pt) ( #d.penolong )],
)

#v(14pt)
#block(stroke: 0.5pt + luma(150), inset: 8pt, radius: 3pt, width: 100%)[
  #grid(
    columns: (2.7cm, 1fr),
    column-gutter: 10pt,
    image("qr.svg", width: 2.7cm),
    [
      #set text(size: 8.5pt)
      *Verifikasi keaslian.* Pindai kode QR atau buka alamat di bawah. Untuk melihat isi lengkap, masukkan PIN
      verifikasi yang tercetak pada surat ini.

      #mono(d.verifikasi_url) \
      PIN verifikasi: #mono(text(weight: "bold", d.pin))

      #d.ttd_keterangan \
      Sidik SHA-256 isi: #mono(d.sidik)
    ],
  )
]
#v(4pt)
#text(size: 7.5pt, fill: luma(80))[Keterangan lahir Puskesmas (format Buku KIA 2024). Dokumen kependudukan resmi
memakai tanda tangan elektronik tersertifikasi (BSrE) dan nomor dari SATUSEHAT–SIAK.]
