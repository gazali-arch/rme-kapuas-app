// Template baku Surat Rujukan FKTP ke FKRTL, mengikuti susunan lembar cetak PCare BPJS Kesehatan (AGENTS 5).
// Barcode BPJS diganti QR verifikasi RME. Semua isi dari data.json sebagai teks biasa.
#let d = json("data.json")

#set document(title: "Surat Rujukan " + d.no, author: d.unit.nama)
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
#let baris(..p) = grid(columns: (4.2cm, 1fr), column-gutter: 6pt, row-gutter: 7pt,
  ..p.pos().map(x => (x.at(0), [: #x.at(1)])).flatten())

#grid(columns: (1fr, auto),
  [
    #text(size: 12pt, weight: "bold")[#upper(d.unit.nama)] \
    #text(size: 9pt)[#d.unit.alamat · #d.kabupaten]
  ],
  align(right)[#text(size: 9pt)[No. Rujukan] \ #mono(text(weight: "bold", d.no))],
)
#line(length: 100%, stroke: 0.9pt)
#v(4pt)
#align(center)[#text(size: 13pt, weight: "bold", tracking: 1pt)[SURAT RUJUKAN]]
#v(6pt)

#baris(
  ("FKTP", d.unit.nama + " (" + d.unit.kode + ")"),
  ("Kabupaten/Kota", d.kabupaten),
)
#v(8pt)
Kepada Yth. \
#strong(d.tujuan) \
Mohon pemeriksaan dan penanganan lebih lanjut penderita:
#v(4pt)
#baris(
  ("Nama", strong(d.nama)),
  ("Umur", d.umur + "  (tanggal lahir " + d.tgl_lahir + ")"),
  ("No. Kartu BPJS", mono(d.no_kartu)),
  ("Status", d.status + "  (Utama/Tanggungan)"),
  ("Jenis kelamin", d.jk + "  (L/P)"),
  ("Diagnosa", if d.diagnosa.len() == 0 [—] else [#d.diagnosa.join(linebreak())]),
  ("Telah diberikan", d.diberikan),
  ("Berlaku sampai", strong(d.berlaku_sampai) + "  (90 hari sejak tanggal rujukan)"),
)
#v(10pt)
Demikian surat ini dibuat untuk dapat dipergunakan sebagaimana mestinya.

#v(10pt)
#grid(columns: (1fr, 6.5cm), [],
  align(center)[
    Salam sejawat, #d.tanggal \
    #v(30pt)
    #d.dokter \
    #text(size: 8.5pt)[Ditandatangani elektronik (PIN) #d.ditandatangani]
  ],
)
#v(14pt)
#block(stroke: 0.5pt + luma(150), inset: 8pt, radius: 3pt, width: 100%)[
  #grid(columns: (2.6cm, 1fr), column-gutter: 10pt,
    image("qr.svg", width: 2.6cm),
    [
      #set text(size: 8.5pt)
      *Verifikasi keaslian.* Pindai kode QR atau buka alamat di bawah, lalu masukkan PIN verifikasi.

      #mono(d.verifikasi_url) \
      PIN verifikasi: #mono(text(weight: "bold", d.pin)) \
      Sidik SHA-256 pemeriksaan: #mono(d.sidik)
    ],
  )
]
#v(4pt)
#text(size: 7.5pt, fill: luma(80))[Lembar ini rahasia medis. Nomor rujukan resmi BPJS (PCare) tercetak setelah bridging
BPJS tersambung.]
