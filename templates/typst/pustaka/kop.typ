// Kop surat baku (AGENTS 5): satu fungsi bersama untuk semua template surat Puskesmas kecuali Surat Rujukan dan SBBK.
// Dipakai: #import "kop.typ": kop  lalu  #kop(d.kop). Berkas ini disalin ke direktori kerja oleh internal/platform/typst.
// Isi kop (model, teks, nama berkas logo) datang dari data.json sebagai string biasa, dicetak sebagai teks bukan markup.
// Model: "pemerintah", "puskesmas", "sederhana" (bawaan), "dua_logo". Field kosong tidak dicetak. Semua hitam di atas
// putih; logo berwarna tercetak abu-abu pada printer hitam-putih.
#let kop(k, jarak: 6pt) = {
  let ada(x) = x != ""
  let logo(f, h) = if ada(f) { image(f, height: h) } else { [] }
  let kontak = (
    if ada(k.telepon) { "Telp. " + k.telepon },
    if ada(k.email) { "Email: " + k.email },
    if ada(k.situs) { k.situs },
  ).filter(x => x != none)
  let tebal(t, u) = if ada(t) { text(size: u, weight: "bold")[#upper(t)] + linebreak() } else { [] }
  let biasa(t, u) = if ada(t) { text(size: u)[#t] + linebreak() } else { [] }
  let kodeBaris = if ada(k.kode) { text(size: 9pt)[Kode Puskesmas #k.kode] } else { [] }
  let kontakBaris = if kontak.len() > 0 { text(size: 8.5pt)[#kontak.join("  ·  ")] + linebreak() } else { [] }
  let model = if k.model == "" { "sederhana" } else { k.model }
  let sisi = 2.3cm

  let teks = if model == "pemerintah" or model == "dua_logo" {
    tebal(k.pemerintah, 10.5pt) + tebal(k.dinas, 11.5pt) + tebal(k.nama, 13pt) + biasa(k.alamat, 9pt) + kontakBaris + kodeBaris
  } else if model == "puskesmas" {
    tebal(k.nama, 16pt) + biasa(k.alamat, 9pt) + kontakBaris + kodeBaris
  } else {
    tebal(k.nama, 13pt) + biasa(k.alamat, 9pt) + kontakBaris + kodeBaris
  }

  if model == "pemerintah" {
    grid(columns: (sisi, 1fr, sisi), column-gutter: 6pt, align: horizon,
      align(left, logo(k.logo_kiri, 2cm)), align(center, teks), align(right, logo(k.logo_kanan, 2cm)))
    v(2pt)
    line(length: 100%, stroke: 1.6pt)
    v(1.5pt)
    line(length: 100%, stroke: 0.5pt)
  } else if model == "puskesmas" {
    grid(columns: (sisi, 1fr, sisi), column-gutter: 6pt, align: horizon,
      align(left, logo(k.logo_kiri, 2cm)), align(center, teks), [])
    v(2pt)
    line(length: 100%, stroke: 1.6pt)
  } else if model == "dua_logo" {
    align(center, grid(columns: 2, column-gutter: 14pt, logo(k.logo_kiri, 1.7cm), logo(k.logo_kanan, 1.7cm)))
    v(3pt)
    align(center, teks)
    v(2pt)
    line(length: 100%, stroke: 1.6pt)
    v(1.5pt)
    line(length: 100%, stroke: 0.5pt)
  } else {
    align(center, teks)
    v(-2pt)
    line(length: 100%, stroke: 0.9pt)
  }
  v(jarak)
}
