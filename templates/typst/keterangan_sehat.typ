// Template baku Surat Keterangan Sehat dari Cek Kesehatan Gratis, seragam 26 Puskesmas (AGENTS 5). Versi di d.versi.
// Semua isi dari data.json sebagai teks biasa (tidak dievaluasi sebagai markup).
#let d = json("data.json")

#set document(title: "Surat Keterangan Sehat " + d.no, author: d.unit.nama)
#set page(
  paper: "a4",
  margin: (x: 2.4cm, top: 1.8cm, bottom: 2cm),
  fill: white,
  footer: context [
    #set text(size: 7.5pt, fill: luma(80))
    #grid(columns: (1fr, auto),
      [Template #d.versi · dicetak #d.dicetak WIB],
      [Halaman #counter(page).display()],
    )
  ],
)
#set text(font: "Roboto", size: 11pt, lang: "id", fill: black)
#set par(leading: 0.7em, justify: true)
#let mono(t) = text(font: "Roboto Mono", t)
#let isian(..p) = grid(columns: (4.6cm, 1fr), column-gutter: 6pt, row-gutter: 8pt,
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
  #text(size: 14pt, weight: "bold", tracking: 1pt)[SURAT KETERANGAN SEHAT] \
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

telah menjalani Cek Kesehatan Gratis pada tanggal #d.tanggal dengan hasil pemeriksaan:

#v(4pt)
#isian(..d.ukur.map(u => (u.Label, u.Nilai)))
#v(8pt)

Berdasarkan hasil pemeriksaan tersebut, yang bersangkutan pada saat diperiksa dinyatakan
#text(weight: "bold")[SEHAT]. Surat keterangan ini dibuat untuk dipergunakan sebagaimana mestinya.

#v(14pt)
#grid(columns: (1fr, 6.5cm), [],
  align(center)[
    Dokter pemeriksa \
    #v(32pt)
    ( #d.dokter ) \
    #text(size: 8.5pt)[Ditandatangani elektronik (PIN) #d.ditandatangani]
  ],
)

#v(14pt)
#block(stroke: 0.5pt + luma(150), inset: 8pt, radius: 3pt, width: 100%)[
  #grid(columns: (2.6cm, 1fr), column-gutter: 10pt,
    image("qr.svg", width: 2.6cm),
    [
      #set text(size: 8.5pt)
      #set par(justify: false)
      *Verifikasi keaslian.* Pindai kode QR atau buka alamat di bawah. Untuk melihat isi surat, masukkan PIN
      verifikasi yang tercetak pada surat ini.

      #mono(d.verifikasi_url) \
      PIN verifikasi: #mono(text(weight: "bold", d.pin)) \
      Sidik SHA-256 pemeriksaan: #mono(d.sidik)
    ],
  )
]
