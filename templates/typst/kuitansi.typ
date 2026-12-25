// Template baku Kuitansi Retribusi ber-QR (AGENTS 5). Tanpa diagnosis; jumlah uang sudah berupa teks "Rp ..." dari server.
#let d = json("data.json")

#set document(title: "Kuitansi " + d.no, author: d.unit.nama)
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
#let mono(t) = text(font: "Roboto Mono", t)
#let isian(..p) = grid(columns: (4.6cm, 1fr), column-gutter: 6pt, row-gutter: 7pt,
  ..p.pos().map(x => (x.at(0), [: #x.at(1)])).flatten())

#align(center)[
  #text(size: 13pt, weight: "bold")[#upper(d.unit.nama)] \
  #text(size: 9pt)[#d.unit.alamat] \
  #text(size: 9pt)[Kode Puskesmas #d.unit.kode]
]
#v(-2pt)
#line(length: 100%, stroke: 0.9pt)
#v(6pt)
#align(center)[
  #text(size: 14pt, weight: "bold", tracking: 1pt)[KUITANSI RETRIBUSI] \
  No. #mono(d.no)
]
#v(10pt)
#isian(
  ("Tanggal bayar", d.tanggal),
  ("Telah terima dari", strong(d.nama)),
  ("No. RM", mono(d.no_rm)),
  ("Layanan", d.layanan),
  ("Metode bayar", d.metode),
)
#v(8pt)
#table(
  columns: (1fr, 1.6cm, 3.4cm),
  align: (left, right, right),
  stroke: (x, y) => if y == 0 { (bottom: 0.7pt) } else { (bottom: 0.3pt + luma(190)) },
  inset: (x: 4pt, y: 5pt),
  table.header([*Uraian*], [*Jml*], [*Subtotal*]),
  ..d.baris.map(b => (b.uraian, mono(str(b.jumlah)), mono(b.subtotal))).flatten(),
  table.cell(colspan: 2, align: right)[*Total*], mono(text(weight: "bold", d.total)),
)
#v(6pt)
Tarif mengikuti Perda Kabupaten Kapuas No. 1 Tahun 2024 tentang retribusi pelayanan kesehatan.
#v(16pt)
#block(stroke: 0.5pt + luma(150), inset: 8pt, radius: 3pt, width: 100%)[
  #grid(columns: (2.6cm, 1fr), column-gutter: 10pt,
    image("qr.svg", width: 2.6cm),
    [
      #set text(size: 8.5pt)
      *Verifikasi keaslian.* Pindai kode QR atau buka alamat di bawah, lalu masukkan PIN verifikasi.

      #mono(d.verifikasi_url) \
      PIN verifikasi: #mono(text(weight: "bold", d.pin)) \
      Nomor kuitansi: #mono(d.no)
    ],
  )
]
#v(4pt)
#text(size: 7.5pt, fill: luma(80))[Kuitansi ini tidak memuat diagnosis. Keaslian dapat diperiksa lewat kode QR.]
