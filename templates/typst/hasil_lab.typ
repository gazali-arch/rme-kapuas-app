// Template baku Hasil Laboratorium Puskesmas, seragam 26 Puskesmas (AGENTS 5). Versi di d.versi, tercetak di kaki
// halaman. Kop dari data Puskesmas. Semua isi dari data.json sebagai teks biasa (tidak dievaluasi sebagai markup).
#let d = json("data.json")

#set document(title: "Hasil Laboratorium " + d.no, author: d.unit.nama)
#set page(
  paper: "a4",
  margin: (x: 2cm, top: 1.8cm, bottom: 2cm),
  fill: white,
  footer: context [
    #set text(size: 7.5pt, fill: luma(80))
    #grid(columns: (1fr, auto),
      [Template #d.versi · dicetak #d.dicetak WIB],
      [Halaman #counter(page).display() dari #counter(page).final().first()],
    )
  ],
)
#set text(font: "Roboto", size: 10pt, lang: "id", fill: black)
#let mono(t) = text(font: "Roboto Mono", t)

#align(center)[
  #text(size: 13pt, weight: "bold")[#upper(d.unit.nama)] \
  #text(size: 9pt)[#d.unit.alamat] \
  #text(size: 9pt)[Kode Puskesmas #d.unit.kode]
]
#v(-2pt)
#line(length: 100%, stroke: 0.9pt)
#v(4pt)
#align(center)[
  #text(size: 13pt, weight: "bold", tracking: 1pt)[HASIL PEMERIKSAAN LABORATORIUM] \
  No. #mono(d.no)
]
#v(6pt)

#grid(
  columns: (3.2cm, 1fr, 3.2cm, 1fr),
  column-gutter: 6pt,
  row-gutter: 6pt,
  [Nama pasien], [: #strong(d.pasien.nama)], [No. RM], [: #mono(d.pasien.no_rm)],
  [Jenis kelamin], [: #d.pasien.jk], [NIK], [: #mono(d.pasien.nik)],
  [Umur], [: #d.pasien.umur], [Tanggal kunjungan], [: #d.kunjungan],
  [Dokter/nakes peminta], [: #d.peminta], [], [],
)
#v(8pt)

#table(
  columns: (1fr, auto, auto, auto, auto),
  inset: (x: 6pt, y: 5pt),
  stroke: 0.5pt + luma(140),
  align: (left, right, left, left, left),
  fill: (_, y) => if y == 0 { luma(235) } else { none },
  table.header([*Pemeriksaan*], [*Hasil*], [*Satuan*], [*Nilai rujukan*], [*Keterangan*]),
  ..d.baris.map(b => (
    [#b.nama #if b.loinc != "" [#linebreak()#text(size: 7.5pt, fill: luma(90))[LOINC #b.loinc]]],
    mono(if b.tanda != "" { strong(b.hasil) } else { b.hasil }),
    b.satuan,
    mono(b.rujukan),
    if b.tanda != "" { strong(b.tanda) } else { [] },
  )).flatten(),
)

#if d.kritis [
  #block(stroke: 1pt + black, inset: 6pt, width: 100%)[*Ada nilai kritis.* Hasil telah dilaporkan segera kepada dokter/nakes peminta.]
]
#if d.catatan != "" [Catatan: #d.catatan]

#v(10pt)
#grid(
  columns: (1fr, 6cm),
  [],
  align(center)[
    Divalidasi oleh \
    #v(28pt)
    ( #d.validator ) \
    #text(size: 8.5pt)[#d.divalidasi]
  ],
)

#v(12pt)
#block(stroke: 0.5pt + luma(150), inset: 8pt, radius: 3pt, width: 100%)[
  #grid(
    columns: (2.6cm, 1fr),
    column-gutter: 10pt,
    image("qr.svg", width: 2.6cm),
    [
      #set text(size: 8.5pt)
      *Verifikasi keaslian.* Pindai kode QR atau buka alamat di bawah. Untuk melihat isi hasil, masukkan PIN
      verifikasi yang tercetak pada lembar ini.

      #mono(d.verifikasi_url) \
      PIN verifikasi: #mono(text(weight: "bold", d.pin))

      Divalidasi elektronik (PIN) oleh #d.validator, #d.divalidasi. \
      Sidik SHA-256 isi: #mono(d.sidik)
    ],
  )
]
#v(4pt)
#text(size: 7.5pt, fill: luma(80))[Hasil laboratorium harus ditafsirkan oleh dokter/tenaga kesehatan bersama keadaan klinis
pasien. Lembar ini rahasia medis.]
