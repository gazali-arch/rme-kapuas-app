// Template baku Resume Medis Rawat Jalan (AGENTS 5). Semua isi dari data.json sebagai teks biasa.
#let d = json("data.json")

#set document(title: "Resume Medis Rawat Jalan " + d.no, author: d.unit.nama)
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
#let daftar(items) = if items.len() == 0 [—] else [#items.join(linebreak())]
#let bagian(judul, isi) = block(breakable: true)[
  #v(6pt)
  #text(weight: "bold", size: 11pt)[#judul]
  #v(-2pt)
  #line(length: 100%, stroke: 0.4pt + luma(150))
  #isi
]

#align(center)[
  #text(size: 13pt, weight: "bold")[#upper(d.unit.nama)] \
  #text(size: 9pt)[#d.unit.alamat] \
  #text(size: 9pt)[Kode Puskesmas #d.unit.kode]
]
#v(-2pt)
#line(length: 100%, stroke: 0.9pt)
#v(6pt)
#align(center)[
  #text(size: 14pt, weight: "bold", tracking: 1pt)[RESUME MEDIS RAWAT JALAN] \
  No. #mono(d.no)
]
#v(8pt)
#isian(
  ("Nama", strong(d.pasien.nama)),
  ("No. RM", mono(d.pasien.no_rm)),
  ("Tempat, tanggal lahir", d.ttl),
  ("Umur / jenis kelamin", d.pasien.umur + " / " + d.pasien.jk),
  ("NIK", mono(d.pasien.nik)),
  ("Alamat", d.alamat),
  ("Tanggal kunjungan", d.tanggal),
  ("Poli", d.poli),
)
#if d.keluhan.len() > 0 { bagian("Keluhan dan riwayat", isian(..d.keluhan.map(x => (x.Label, x.Nilai)))) }
#if d.pemeriksaan.len() > 0 { bagian("Pemeriksaan", isian(..d.pemeriksaan.map(x => (x.Label, x.Nilai)))) }
#bagian("Diagnosis (ICD-10)", daftar(d.diagnosa))
#bagian("Tindakan", daftar(d.tindakan))
#bagian("Resep", daftar(d.resep))
#if d.rencana.len() > 0 { bagian("Rencana", isian(..d.rencana.map(x => (x.Label, x.Nilai)))) }
#if d.addendum.len() > 0 or d.addendum_terbatas > 0 {
  bagian("Addendum", [
    #for a in d.addendum [
      #block(breakable: false, below: 6pt)[
        #text(size: 9pt)[#a.waktu · #a.penulis · #a.bagian] \
        #text(size: 9pt)[Alasan: #a.alasan] \
        #a.isi
        #if not a.sah [ #text(size: 8.5pt, weight: "bold")[(sidik addendum tidak sah)]]
      ]
    ]
    #if d.addendum_terbatas > 0 [
      #text(size: 9pt)[#str(d.addendum_terbatas) addendum tidak ditampilkan (terbatas).]
    ]
  ])
}
#v(12pt)
#block(breakable: false)[
  #grid(columns: (1fr, 6.5cm), [],
    align(center)[
      Pemeriksa, #d.ditandatangani \
      #v(28pt)
      #d.dokter \
      #text(size: 8.5pt)[#d.peran_dokter · ditandatangani elektronik (PIN)]
    ],
  )
  #v(10pt)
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
]
#v(4pt)
#text(size: 7.5pt, fill: luma(80))[Lembar ini rahasia medis. Bagian yang bersifat terbatas tidak ditampilkan.]
