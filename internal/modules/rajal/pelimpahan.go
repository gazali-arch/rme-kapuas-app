package rajal

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Obat pelimpahan wewenang Pustu (Pedoman Kerja Pustu 2024 hlm. 27: pengobatan terbatas standar Pustu dan pelimpahan
// wewenang mandat dari dokter Puskesmas). Daftar contoh dari Zali (Desember 2026) di data/klinis/obat-pelimpahan-pustu.csv;
// SK tiap Puskesmas tidak memuat daftar khusus. Obat di luar daftar hanya boleh diresepkan di Pustu sebagai lanjutan resep
// dokter Puskesmas (pedoman: Pustu juga tempat lanjutan pengobatan).

// ObatPustu adalah satu butir daftar obat pelimpahan wewenang Pustu.
type ObatPustu struct {
	Kelompok, Obat, Catatan string
	Ketat                   bool // antibiotik dan obat darurat: indikasi jelas, durasi terukur, dievaluasi dokter
	cocok, kecuali          []string
}

// ErrLuarPelimpahan: obat di luar daftar pelimpahan wewenang Pustu dan bukan lanjutan resep dokter.
var ErrLuarPelimpahan = errors.New("obat ini di luar daftar pelimpahan wewenang Pustu. Rujuk ke Puskesmas, atau pilih \"Lanjutan resep dokter\" bila melanjutkan resep dokter Puskesmas")

func pisah(s string) []string {
	var out []string
	for _, x := range strings.Split(strings.ToLower(s), "|") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func loadObatPustu(fsys fs.FS) ([]ObatPustu, error) {
	rows, err := readCSV(fsys, "data/klinis/obat-pelimpahan-pustu.csv")
	if err != nil {
		return nil, err
	}
	out := make([]ObatPustu, 0, len(rows))
	for _, r := range rows {
		o := ObatPustu{Kelompok: r["kelompok"], Obat: r["obat"], Catatan: r["catatan"], Ketat: r["ketat"] == "ya",
			cocok: pisah(r["cocok"]), kecuali: pisah(r["kecuali"])}
		if o.Obat == "" || len(o.cocok) == 0 {
			return nil, fmt.Errorf("obat-pelimpahan-pustu.csv: obat dan cocok wajib")
		}
		out = append(out, o)
	}
	return out, nil
}

// cocokObat menyatakan obat Fornas (nama dan bentuk) termasuk butir pelimpahan: nama berawalan salah satu pola cocok dan
// tidak memuat pola kecuali (mis. sediaan injeksi).
func (p ObatPustu) cocokObat(nama, bentuk string) bool {
	n := strings.ToLower(nama)
	full := n + " " + strings.ToLower(bentuk)
	for _, k := range p.kecuali {
		if strings.Contains(full, k) {
			return false
		}
	}
	for _, c := range p.cocok {
		if strings.HasPrefix(n, c) {
			return true
		}
	}
	return false
}

// PelimpahanPustu mengembalikan butir daftar pelimpahan untuk obat bernama nama dan berbentuk bentuk.
func (c *Catalog) PelimpahanPustu(nama, bentuk string) (ObatPustu, bool) {
	for _, p := range c.ObatPustu {
		if p.cocokObat(nama, bentuk) {
			return p, true
		}
	}
	return ObatPustu{}, false
}

// KelompokObatPustu mengelompokkan daftar pelimpahan menurut kelompok, berurutan seperti di berkas.
func (c *Catalog) KelompokObatPustu() []GrupObatPustu {
	var out []GrupObatPustu
	for _, p := range c.ObatPustu {
		if n := len(out); n > 0 && out[n-1].Kelompok == p.Kelompok {
			out[n-1].Obat = append(out[n-1].Obat, p)
			continue
		}
		out = append(out, GrupObatPustu{Kelompok: p.Kelompok, Obat: []ObatPustu{p}})
	}
	return out
}

// GrupObatPustu adalah satu kelompok daftar pelimpahan.
type GrupObatPustu struct {
	Kelompok string
	Obat     []ObatPustu
}

// TambahResepPustu menambah obat pada kunjungan Pustu: obat harus termasuk daftar pelimpahan wewenang, kecuali ditandai
// lanjutan resep dokter Puskesmas.
func (s *Store) TambahResepPustu(vid, kfa string, lanjutan bool, oleh audit.Pelaku) error {
	return s.TambahResepPustuJaga(vid, kfa, lanjutan, oleh, nil)
}

// TambahResepPustuJaga seperti TambahResepPustu dengan penjagaan kunjungan HIV (lihat TambahResepJaga).
func (s *Store) TambahResepPustuJaga(vid, kfa string, lanjutan bool, oleh audit.Pelaku, izin IzinHIV) error {
	o, ok := s.Cat.Obat(kfa)
	if !ok {
		return errors.New("kode KFA tidak dikenal")
	}
	_, dilimpahkan := s.Cat.PelimpahanPustu(o.Nama, o.Bentuk)
	if !dilimpahkan && !lanjutan {
		return ErrLuarPelimpahan
	}
	aksi := "CREATE resep " + kfa
	if !dilimpahkan {
		aksi += " lanjutan resep dokter"
	}
	return s.edit(vid, oleh, aksi, func(e *Encounter) error {
		if resepTertutup(*e, izin) {
			return ErrHIVTertutup
		}
		for _, r := range e.Resep {
			if r.Kfa == kfa {
				return errors.New("obat sudah ada di resep")
			}
		}
		e.Resep = append(e.Resep, Resep{Kfa: o.Kode, Nama: o.Nama, Bentuk: o.Bentuk, Lanjutan: !dilimpahkan})
		return nil
	})
}

// PeringatanPustu memeriksa resep kunjungan Pustu (lunak): obat di luar daftar yang bukan lanjutan resep dokter (mis.
// dari paket resep contoh), dan obat ketat yang perlu evaluasi dokter penanggung jawab.
func (c *Catalog) PeringatanPustu(e Encounter) []Peringatan {
	var w []Peringatan
	for _, r := range e.Resep {
		p, ok := c.PelimpahanPustu(r.Nama, r.Bentuk)
		switch {
		case !ok && !r.Lanjutan:
			w = append(w, Peringatan{"pustu-luar-" + r.Kfa, r.Nama + ": di luar daftar pelimpahan wewenang Pustu. Hapus, rujuk ke Puskesmas, atau tambahkan ulang sebagai lanjutan resep dokter.", "resep"})
		case ok && p.Ketat:
			w = append(w, Peringatan{"pustu-ketat-" + r.Kfa, r.Nama + ": " + p.Catatan + ".", "resep"})
		}
	}
	return w
}
