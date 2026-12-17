package dinkes

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"strconv"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Aturan peringatan SKDR menurut Pedoman SKDR 2023 Lampiran 3 (data/klinis/skdr-aturan.csv). Dua jenis:
//   - "naik": kasus minggu ini minimal Ambang kali kasus minggu lalu (periode pembanding satu minggu, sesuai laporan
//     mingguan W2);
//   - "kasus": kasus minggu ini minimal Ambang.
//
// Aturan "naik" memakai syarat tambahan minimal Ambang kasus pada minggu ini, agar satu kasus setelah minggu nol tidak
// memicu peringatan. Syarat itu perlu dikonfirmasi petugas surveilans Dinkes. Aturan berstatus "belum diverifikasi"
// tetap dievaluasi, tetapi peringatannya ditandai usulan.

// AturanSKDR adalah satu aturan peringatan untuk satu kode penyakit Formulir 17 (W2).
type AturanSKDR struct {
	Kode, Nama, Jenis string
	Ambang            int
	Diverifikasi      bool
	Sumber, Catatan   string
}

// MuatAturanSKDR membaca aturan dari berkas data. Kode ganda, jenis tak dikenal, atau ambang di bawah 1 ditolak.
func MuatAturanSKDR(fsys fs.FS) ([]AturanSKDR, error) {
	const nama = "data/klinis/skdr-aturan.csv"
	f, err := fsys.Open(nama)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", nama, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", nama, err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("berkas kosong: %s", nama)
	}
	kol := map[string]int{}
	for i, h := range rows[0] {
		kol[h] = i
	}
	for _, h := range []string{"kode", "nama", "jenis", "ambang", "diverifikasi", "sumber", "catatan"} {
		if _, ok := kol[h]; !ok {
			return nil, fmt.Errorf("%s: kolom %q tidak ada", nama, h)
		}
	}
	ada := map[string]bool{}
	var out []AturanSKDR
	for i, r := range rows[1:] {
		if len(r) != len(rows[0]) {
			return nil, fmt.Errorf("%s baris %d: jumlah kolom tidak sesuai", nama, i+2)
		}
		n, err := strconv.Atoi(r[kol["ambang"]])
		a := AturanSKDR{Kode: r[kol["kode"]], Nama: r[kol["nama"]], Jenis: r[kol["jenis"]], Ambang: n,
			Diverifikasi: r[kol["diverifikasi"]] == "ya", Sumber: r[kol["sumber"]], Catatan: r[kol["catatan"]]}
		if err != nil || n < 1 || a.Kode == "" || (a.Jenis != "naik" && a.Jenis != "kasus") {
			return nil, fmt.Errorf("%s baris %d tidak valid", nama, i+2)
		}
		if ada[a.Kode] {
			return nil, fmt.Errorf("%s baris %d: kode %s ganda", nama, i+2, a.Kode)
		}
		ada[a.Kode] = true
		out = append(out, a)
	}
	return out, nil
}

// EvaluasiAturan mencari Puskesmas yang memenuhi aturan SKDR. kini dan lalu berisi hasil KasusW2 per Puskesmas untuk
// minggu ini dan minggu sebelumnya. Hanya Puskesmas yang mengisi (Ada) minggu ini yang dievaluasi; minggu lalu yang tidak
// diisi dianggap nol kasus.
func EvaluasiAturan(units []loket.Unit, kini, lalu map[string][]laporan.KasusPenyakit, aturan []AturanSKDR) []Peringatan {
	var out []Peringatan
	for _, u := range units {
		sebelum := map[string]int{}
		for _, k := range lalu[u.ID] {
			if k.Ada {
				sebelum[k.Kode] = k.Kasus
			}
		}
		for _, a := range aturan {
			for _, k := range kini[u.ID] {
				if !k.Ada || k.Kode != a.Kode {
					continue
				}
				var alasan string
				switch a.Jenis {
				case "kasus":
					if k.Kasus >= a.Ambang {
						alasan = fmt.Sprintf("%d kasus minggu ini (aturan SKDR: %d kasus atau lebih)", k.Kasus, a.Ambang)
					}
				case "naik":
					if k.Kasus >= a.Ambang && k.Kasus >= a.Ambang*sebelum[k.Kode] {
						alasan = fmt.Sprintf("%d kasus minggu ini, %d minggu lalu (aturan SKDR: naik %d kali atau lebih)", k.Kasus, sebelum[k.Kode], a.Ambang)
					}
				}
				if alasan != "" {
					out = append(out, Peringatan{Kode: a.Kode, Nama: a.Nama, Unit: u, Kasus: k.Kasus, Meninggal: k.Meninggal, Alasan: alasan, Usulan: !a.Diverifikasi})
				}
			}
		}
	}
	return out
}
