// Package lansia berisi aturan skor skrining lansia yang deterministik (AGENTS 12.3). Butir dan ambang dibaca dari
// tabel berversi di data/klinis; paket ini tidak menyimpan angka ambang sendiri. Semua skor bilangan bulat.
package lansia

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
)

// ButirSKILAS adalah satu pertanyaan SKILAS.
type ButirSKILAS struct {
	Versi, Domain, Kode, Pertanyaan, PositifJika, TindakLanjut string
}

// OpsiAKS adalah satu pilihan jawaban satu fungsi AKS.
type OpsiAKS struct {
	Skor       int
	Keterangan string
}

// FungsiAKS adalah satu fungsi AKS beserta pilihannya.
type FungsiAKS struct {
	Kode, Nama string
	Opsi       []OpsiAKS
	Maks       int
}

// KategoriAKS adalah satu rentang skor total AKS.
type KategoriAKS struct {
	Min, Max int
	Hasil    string
	Abnormal bool
}

// Instrumen memuat SKILAS dan AKS satu versi.
type Instrumen struct {
	SKILAS   []ButirSKILAS
	AKS      []FungsiAKS
	Kategori []KategoriAKS
	Versi    string
}

func baca(fsys fs.FS, name string) ([]map[string]string, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", name, err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("%s kosong", name)
	}
	out := make([]map[string]string, 0, len(rows)-1)
	for _, r := range rows[1:] {
		m := map[string]string{}
		for i, h := range rows[0] {
			if i < len(r) {
				m[h] = r[i]
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// Muat membaca instrumen dari data/klinis dan memeriksa konsistensinya.
func Muat(fsys fs.FS) (*Instrumen, error) {
	ins := &Instrumen{}
	rows, err := baca(fsys, "data/klinis/skilas.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if r["kode"] == "" || (r["positif_jika"] != "Ya" && r["positif_jika"] != "Tidak") {
			return nil, fmt.Errorf("skilas.csv baris %d tidak valid", i+2)
		}
		ins.SKILAS = append(ins.SKILAS, ButirSKILAS{r["versi"], r["domain"], r["kode"], r["pertanyaan"], r["positif_jika"], r["tindak_lanjut"]})
		ins.Versi = r["versi"]
	}
	if rows, err = baca(fsys, "data/klinis/aks.csv"); err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, r := range rows {
		skor, err := strconv.Atoi(r["skor"])
		if err != nil || skor < 0 {
			return nil, fmt.Errorf("aks.csv baris %d: skor tidak valid", i+2)
		}
		j, ok := idx[r["kode"]]
		if !ok {
			j = len(ins.AKS)
			idx[r["kode"]] = j
			ins.AKS = append(ins.AKS, FungsiAKS{Kode: r["kode"], Nama: r["fungsi"]})
		}
		ins.AKS[j].Opsi = append(ins.AKS[j].Opsi, OpsiAKS{skor, r["keterangan"]})
		ins.AKS[j].Maks = max(ins.AKS[j].Maks, skor)
	}
	if rows, err = baca(fsys, "data/klinis/aks-kategori.csv"); err != nil {
		return nil, err
	}
	for i, r := range rows {
		mn, e1 := strconv.Atoi(r["min"])
		mx, e2 := strconv.Atoi(r["max"])
		if e1 != nil || e2 != nil || mn > mx {
			return nil, fmt.Errorf("aks-kategori.csv baris %d tidak valid", i+2)
		}
		ins.Kategori = append(ins.Kategori, KategoriAKS{mn, mx, r["hasil"], r["abnormal"] == "ya"})
	}
	total := 0
	for _, f := range ins.AKS {
		total += f.Maks
	}
	for s := 0; s <= total; s++ {
		if _, ok := ins.kategori(s); !ok {
			return nil, fmt.Errorf("aks-kategori.csv tidak mencakup skor %d (skor maksimal %d)", s, total)
		}
	}
	return ins, nil
}

func (ins *Instrumen) kategori(skor int) (KategoriAKS, bool) {
	for _, k := range ins.Kategori {
		if skor >= k.Min && skor <= k.Max {
			return k, true
		}
	}
	return KategoriAKS{}, false
}

// Kode mengembalikan seluruh kode isian SKILAS dan AKS (untuk daftar putih penyimpanan).
func (ins *Instrumen) Kode() []string {
	var out []string
	for _, b := range ins.SKILAS {
		out = append(out, b.Kode)
	}
	for _, f := range ins.AKS {
		out = append(out, f.Kode)
	}
	return out
}

// DomainPositif adalah satu domain SKILAS yang menunjukkan penurunan kapasitas intrinsik.
type DomainPositif struct{ Domain, TindakLanjut string }

// HasilSKILAS mengembalikan domain yang positif dan apakah semua butir sudah dijawab. Domain penglihatan: tes hitung
// jari hanya dinilai bila tidak ada masalah mata (lihat_masalah = Tidak).
func (ins *Instrumen) HasilSKILAS(f map[string]string) (positif []DomainPositif, lengkap bool) {
	lengkap = true
	sudah := map[string]bool{}
	for _, b := range ins.SKILAS {
		v := f[b.Kode]
		if b.Kode == "lihat_jari" && f["lihat_masalah"] == "Ya" {
			continue
		}
		if v != "Ya" && v != "Tidak" {
			lengkap = false
			continue
		}
		if v == b.PositifJika && !sudah[b.Domain] {
			sudah[b.Domain] = true
			positif = append(positif, DomainPositif{b.Domain, b.TindakLanjut})
		}
	}
	return positif, lengkap
}

// ErrAKSBelumLengkap dikembalikan bila belum semua fungsi AKS dinilai.
var ErrAKSBelumLengkap = errors.New("belum semua fungsi AKS dinilai")

// SkorAKS menjumlahkan skor AKS dan mengembalikan kategorinya.
func (ins *Instrumen) SkorAKS(f map[string]string) (int, KategoriAKS, error) {
	total := 0
	for _, fn := range ins.AKS {
		v, err := strconv.Atoi(f[fn.Kode])
		if err != nil {
			return 0, KategoriAKS{}, ErrAKSBelumLengkap
		}
		sah := false
		for _, o := range fn.Opsi {
			if o.Skor == v {
				sah = true
			}
		}
		if !sah {
			return 0, KategoriAKS{}, fmt.Errorf("skor %d tidak tersedia untuk %s", v, fn.Nama)
		}
		total += v
	}
	k, ok := ins.kategori(total)
	if !ok {
		return 0, KategoriAKS{}, fmt.Errorf("skor AKS %d di luar kategori", total)
	}
	return total, k, nil
}
