// Template baku Surat Keterangan Sakit/Istirahat (AGENTS 5). Tanpa diagnosis kecuali dicantumkan atas permintaan pasien.
#let d = json("data.json")

#set document(title: "Surat Keterangan Sakit " + d.no, author: d.unit.nama)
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
  #text(size: 14pt, weight: "bold", tracking: 1pt)[SURAT KETERANGAN SAKIT] \
  No. #mono(d.no)
]
#v(10pt)

Yang bertanda tangan di bawah ini, dokter pada #d.unit.nama, menerangkan bahwa:

#v(4pt)
#isian(
  ("Nama", strong(d.pasien.nama)),
  ("Tempat, tanggal lahir", d.ttl),
  ("Umur", d.pasien.umur),
  ("Jenis kelamin", d.pasien.jk),
  ("NIK", mono(d.pasien.nik)),
  ("Alamat", d.alamat),
)
#v(8pt)

telah diperiksa pada tanggal #d.tanggal dan dalam keadaan sakit sehingga memerlukan istirahat selama
#strong(d.lama + " hari"), terhitung mulai #strong(d.mulai) sampai dengan #strong(d.sampai).

#if d.diagnosa.len() > 0 [
  #v(4pt)
  #isian(("Diagnosis", d.diagnosa.join(linebreak())))
  #text(size: 8.5pt)[Diagnosis dicantumkan atas permintaan pasien.]
]
#v(6pt)
Demikian surat keterangan ini dibuat untuk dipergunakan sebagaimana mestinya.

#v(10pt)
#grid(columns: (1fr, 6.5cm), [],
  align(center)[
    #d.unit.nama, #d.ditandatangani \
    #v(30pt)
    #d.dokter \
    #text(size: 8.5pt)[Ditandatangani elektronik (PIN)]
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
      Sidik SHA-256 surat: #mono(d.sidik)
    ],
  )
]
#v(4pt)
#text(size: 7.5pt, fill: luma(80))[Lembar ini rahasia medis. Keaslian surat dapat diperiksa lewat kode QR.]
