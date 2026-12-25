package rajal

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Usulan tagihan: Kasir menerima usulan baris retribusi dari layanan yang sudah tercatat (order laboratorium dan resep),
// lalu memutuskan sendiri apakah usulan dimasukkan ke rincian. Usulan hanya memuat kode tarif dan jumlah, tanpa hasil
// pemeriksaan, diagnosis, atau isi resep, karena Kasir dilarang melihat data klinis (AGENTS 3.2).

// AturanPaketObat adalah satu baris data/tarif/paket-obat.csv (berversi). Dasar "bawaan" memberi paket bila tidak ada
// aturan lain yang cocok; "nama" mencocokkan kata pada nama obat; "bentuk" mencocokkan kata pada bentuk sediaan.
type AturanPaketObat struct {
	Versi, Paket, Dasar, Kata, Keterangan string
}

func loadPaketObat(fsys fs.FS) ([]AturanPaketObat, error) {
	rows, err := readCSV(fsys, "data/tarif/paket-obat.csv")
	if err != nil {
		return nil, err
	}
	var out []AturanPaketObat
	bawaan := 0
	for i, r := range rows {
		a := AturanPaketObat{Versi: r["versi"], Paket: r["paket"], Dasar: r["dasar"], Kata: strings.ToLower(strings.TrimSpace(r["kata"])), Keterangan: r["keterangan"]}
		switch {
		case a.Paket == "":
			return nil, fmt.Errorf("paket-obat.csv baris %d: paket kosong", i+2)
		case a.Dasar == "bawaan":
			bawaan++
		case (a.Dasar == "nama" || a.Dasar == "bentuk") && a.Kata != "":
		default:
			return nil, fmt.Errorf("paket-obat.csv baris %d tidak valid", i+2)
		}
		out = append(out, a)
	}
	if bawaan != 1 {
		return nil, fmt.Errorf("paket-obat.csv harus memuat tepat satu aturan bawaan, ada %d", bawaan)
	}
	return out, nil
}

// PaketObat menentukan kode paket obat untuk resep: aturan nama/bentuk yang cocok lebih dulu, selain itu paket bawaan.
// Kembali "" bila resep kosong.
func (c *Catalog) PaketObat(resep []Resep) string {
	if len(resep) == 0 {
		return ""
	}
	bawaan := ""
	for _, a := range c.AturanPaket {
		if a.Dasar == "bawaan" {
			bawaan = a.Paket
			continue
		}
		for _, r := range resep {
			teks := strings.ToLower(r.Nama)
			if a.Dasar == "bentuk" {
				teks = strings.ToLower(r.Bentuk)
			}
			if strings.Contains(teks, a.Kata) {
				return a.Paket
			}
		}
	}
	return bawaan
}

// MaksJenisPaket adalah batas jenis obat per paket menurut uraian tarif Perda (paket I dan II: maks. 4 jenis).
const MaksJenisPaket = 4

// UsulanTagihan memenuhi loket.SumberUsulan: order laboratorium (per kode tarif), tindakan (per kode tarif, jumlah
// dijumlahkan), dan satu paket obat bila ada resep.
// siap false selama pemeriksaan belum diselesaikan, karena order dan resep masih dapat berubah.
func (s *Store) UsulanTagihan(vid string) (usulan []loket.Usulan, siap bool) {
	e := s.Get(vid)
	if !e.Selesai {
		return nil, false
	}
	jumlah := map[string]int{}
	for _, k := range e.Multi["lab"] {
		if d, ok := s.Cat.LabByKode(k); ok && d.Tarif != "" {
			jumlah[d.Tarif]++
		}
	}
	var out []loket.Usulan
	for kode, n := range jumlah {
		out = append(out, loket.Usulan{Kode: kode, Qty: n, Asal: "Laboratorium"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kode < out[j].Kode })
	tindakan := map[string]int{}
	var urut []string
	for _, t := range e.Tindakan {
		if d, ok := s.Cat.TindakanByKode(t.Kode); ok && d.Tarif != "" {
			if _, ada := tindakan[d.Tarif]; !ada {
				urut = append(urut, d.Tarif)
			}
			tindakan[d.Tarif] += t.Qty
		}
	}
	for _, kode := range urut {
		out = append(out, loket.Usulan{Kode: kode, Qty: tindakan[kode], Asal: "Tindakan"})
	}
	resepTagih := ResepDitagih(e.Resep) // tebus di luar tidak ditagih
	if p := s.Cat.PaketObat(resepTagih); p != "" {
		u := loket.Usulan{Kode: p, Qty: 1, Asal: "Resep"}
		if len(resepTagih) > MaksJenisPaket {
			u.Catatan = fmt.Sprintf("%d jenis obat, melebihi %d jenis per paket; periksa", len(resepTagih), MaksJenisPaket)
		}
		out = append(out, u)
	}
	return out, true
}
