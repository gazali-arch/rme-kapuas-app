// Template baku Surat Bukti Barang Keluar (SBBK) Gudang Farmasi Kabupaten (AGENTS 5). Versi di d.versi, tercetak di
// kaki halaman. Semua isi dari data.json sebagai teks biasa (tidak dievaluasi sebagai markup). Tanpa data pasien.
#let d = json("data.json")

#set document(title: "SBBK " + d.no, author: d.dari)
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
  #text(size: 13pt, weight: "bold")[DINAS KESEHATAN KABUPATEN KAPUAS] \
  #text(size: 11pt, weight: "bold")[#upper(d.dari)]
]
#v(-2pt)
#line(length: 100%, stroke: 0.9pt)
#v(4pt)
#align(center)[
  #text(size: 13pt, weight: "bold", tracking: 1pt)[SURAT BUKTI BARANG KELUAR (SBBK)] \
  No. #mono(d.no)
]
#v(6pt)

#grid(
  columns: (3.2cm, 1fr),
  column-gutter: 6pt,
  row-gutter: 6pt,
  [Dari], [: #d.dari],
  [Kepada], [: #strong(d.kepada) #if d.alamat != "" [#linebreak()#text(size: 9pt)[#d.alamat]]],
  [Dikeluarkan], [: #d.waktu WIB],
  [Petugas GFK], [: #d.oleh],
)
#v(8pt)

#table(
  columns: (auto, 1fr, auto, auto, auto, auto),
  inset: (x: 6pt, y: 5pt),
  stroke: 0.5pt + luma(140),
  align: (right, left, left, left, left, right),
  fill: (_, y) => if y == 0 { luma(235) } else { none },
  table.header([*No*], [*Nama obat*], [*Kode KFA*], [*Batch*], [*Kedaluwarsa*], [*Jumlah*]),
  ..d.baris.map(b => (
    [#b.no],
    [#b.nama],
    mono(b.kfa),
    mono(b.batch),
    [#b.ed],
    mono(str(b.jumlah)),
  )).flatten(),
  table.cell(colspan: 5, align: right)[*Jumlah satuan*],
  mono(strong(str(d.total))),
)

#v(14pt)
#grid(
  columns: (1fr, 1fr),
  align(center)[
    Yang menyerahkan \
    #v(34pt)
    ( #d.oleh )
  ],
  align(center)[
    Yang menerima \
    #v(34pt)
    ( .................................. )
  ],
)

#v(14pt)
#block(stroke: 0.5pt + luma(150), inset: 8pt, radius: 3pt, width: 100%)[
  #grid(
    columns: (2.6cm, 1fr),
    column-gutter: 10pt,
    image("qr.svg", width: 2.6cm),
    [
      #set text(size: 8.5pt)
      *Verifikasi keaslian.* Pindai kode QR atau buka alamat di bawah. Untuk melihat rincian obat, masukkan PIN
      verifikasi yang tercetak pada lembar ini.

      #mono(d.verifikasi_url) \
      PIN verifikasi: #mono(text(weight: "bold", d.pin))

      Sidik SHA-256 isi: #mono(d.sidik)
    ],
  )
]
#v(4pt)
#text(size: 7.5pt, fill: luma(80))[Stok Apotek Puskesmas tujuan bertambah saat SBBK ini disimpan. Serah terima barang
dicatat dengan tanda tangan basah pada kolom di atas.]
