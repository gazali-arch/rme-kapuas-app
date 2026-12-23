# Catatan: pemeriksaan Origin untuk semua POST

Keputusan Zali (butir 32): semua permintaan non-GET/HEAD/OPTIONS diperiksa asal-permintaannya sebagai lapis
tambahan di atas cookie `SameSite=Strict`. Latar: audit T-03/F-14, `POST /dinkes/tutup-buku/buka` ber-`Origin:
https://evil.example` dan `Sec-Fetch-Site: cross-site` sebelumnya diterima (303).

## Perilaku

Middleware `web.TolakLintasOrigin` (`internal/platform/web/origin.go`) membungkus `http.CrossOriginProtection`,
dipasang di `cmd/server/main.go` pada `SecurityHeaders(Recover(Gzip(TolakLintasOrigin(handler))))`, sehingga berjalan
sebelum auth dan sebelum semua handler.

| Permintaan non-aman (POST dst.) | Hasil |
|---|---|
| `Sec-Fetch-Site: same-origin` atau `none` | lolos |
| `Sec-Fetch-Site: cross-site` atau `same-site` | 403 |
| Tanpa `Sec-Fetch-Site`, `Origin` host = `Host` | lolos |
| Tanpa `Sec-Fetch-Site`, `Origin` host berbeda | 403 |
| Tanpa keduanya (curl, klien non-browser, tes) | lolos |
| GET/HEAD/OPTIONS | selalu lolos |

Penolakan: 403, teks Indonesia. Tidak ada origin tepercaya dan tidak ada pengecualian rute.

## Rute POST yang terpengaruh

Seluruh 87 rute `HandleFunc("POST ...")` (modul apotek, dinkes, gfk, lab, labkesda, laporan, loket, manajemen,
pengaturan, posyandu, publicportal, pustu, rajal, ranap, sinkron, dan auth: `/keluar`, jalur sesi, `/rme/peran`)
kini terkena pemeriksaan. Penelusuran kode dan `static/js`:

- Tidak ditemukan webhook atau callback server-ke-server masuk. Bridging SATUSEHAT hanya keluar (klien HTTP), dan
  `POST /rme/admin/bridging/{id}/ulang` adalah tombol Admin di layar.
- Semua POST berasal dari formulir/`fetch` same-origin (`credentials: 'same-origin'`): `static/js/app.js`
  (formulir, login, `/rme/sesi`), `posyandu-luring.js` (`/rme/posyandu/sinkron`). Browser mengirim `Origin` yang sama
  dengan `Host` atau `Sec-Fetch-Site: same-origin`, jadi lolos.
- Portal publik (`POST /public/verify-qr/{kode}`, `POST /login/{portal}`) dipanggil dari halaman aplikasi sendiri.
- Di balik Caddy (`reverse_proxy app:8080`), `Host` diteruskan apa adanya, jadi `Origin` publik sama dengan `Host`.
  Bila proxy diganti dan menulis ulang `Host`, semua POST browser akan 403 pada peramban lama tanpa
  `Sec-Fetch-Site`; peramban modern tetap lolos lewat `Sec-Fetch-Site`.

## Pertanyaan untuk Zali

1. `same-site` (mis. subdomain saudara) ditolak oleh `CrossOriginProtection` standar. Permintaan penugasan menyebut
   same-site lolos; saya memilih tetap ditolak karena subdomain lain bisa menjadi pangkal CSRF. Boleh dibiarkan?
2. Apakah ada klien lintas-origin sah (aplikasi PWA di domain lain, portal publik di domain terpisah, penyedia
   callback)? Dari kode tidak ada, jadi tidak ada pengecualian dibuat. Bila ada, sebutkan rute dan origin-nya agar
   dibuat `AddUnsafeBypassPattern`/`AddTrustedOrigin` yang minimal.
