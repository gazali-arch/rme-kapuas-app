package ranap

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// FieldIsian adalah satu isian formulir berbasis data (catatan persalinan, bayi baru lahir). Jenis: teks, baris,
// angka, waktu (tanggal dan jam), pilihan (satu), multi (beberapa). Sumber menunjuk isian awal otomatis.
type FieldIsian struct {
	Kode, Label, Jenis, Sumber string
	Pilihan                    []string
}

// BagianIsian mengelompokkan isian.
type BagianIsian struct {
	Kode, Label string
	Field       []FieldIsian
}

// Batas adalah rentang nilai rujukan berversi (data/poned/batas.csv).
type Batas struct {
	Min, Max       int
	Satuan, Sumber string
}

var jenisIsian = map[string]bool{"teks": true, "baris": true, "angka": true, "waktu": true, "pilihan": true, "multi": true}

func muatIsian(fsys fs.FS, nama string) ([]BagianIsian, error) {
	rows, err := bacaCSV(fsys, nama, 8)
	if err != nil {
		return nil, err
	}
	var out []BagianIsian
	ada := map[string]bool{}
	for i, r := range rows {
		f := FieldIsian{Kode: r[3], Label: r[4], Jenis: r[5], Sumber: r[7]}
		if r[6] != "" {
			f.Pilihan = strings.Split(r[6], ";")
		}
		if f.Kode == "" || ada[f.Kode] || !jenisIsian[f.Jenis] || ((f.Jenis == "pilihan" || f.Jenis == "multi") != (len(f.Pilihan) > 0)) {
			return nil, fmt.Errorf("%s baris %d tidak valid", nama, i+2)
		}
		ada[f.Kode] = true
		if len(out) == 0 || out[len(out)-1].Kode != r[1] {
			out = append(out, BagianIsian{Kode: r[1], Label: r[2]})
		}
		b := &out[len(out)-1]
		b.Field = append(b.Field, f)
	}
	return out, nil
}

// muatPoned membaca data PONED: catatan persalinan, bayi baru lahir, pilihan, daftar layanan nifas, dan batas.
func (m *Master) muatPoned(fsys fs.FS) error {
	var err error
	if m.Catatan, err = muatIsian(fsys, "data/poned/catatan-persalinan.csv"); err != nil {
		return err
	}
	if m.BayiIsian, err = muatIsian(fsys, "data/poned/bayi.csv"); err != nil {
		return err
	}
	fisik, err := muatIsianBersama(fsys, rajal.KIANeonatus, "neo_fisik", "Pemeriksaan fisik bayi per organ (Postman SATUSEHAT Neonatus)")
	if err != nil {
		return err
	}
	m.BayiIsian = append(m.BayiIsian, fisik...)
	if m.PNCIsian, err = muatPNCIsian(fsys); err != nil {
		return err
	}
	rows, err := bacaCSV(fsys, "data/poned/pilihan.csv", 5)
	if err != nil {
		return err
	}
	m.Poned = map[string][]Opsi{}
	for i, r := range rows {
		if r[1] == "" || r[2] == "" || r[3] == "" {
			return fmt.Errorf("poned/pilihan.csv baris %d tidak valid", i+2)
		}
		m.Poned[r[1]] = append(m.Poned[r[1]], Opsi{Kode: r[2], Label: r[3], Keterangan: r[4]})
	}
	for _, k := range []string{"ketuban", "molase", "durasi_kontraksi", "kontraksi_uterus", "kandung_kemih", "jenis_kelahiran", "keadaan_bayi", "kunjungan_nifas", "lokhia", "shk_status"} {
		if len(m.Poned[k]) == 0 {
			return fmt.Errorf("poned/pilihan.csv: kelompok %s tidak ada", k)
		}
	}
	rows, err = bacaCSV(fsys, "data/poned/nifas.csv", 4)
	if err != nil {
		return err
	}
	for _, r := range rows {
		m.Nifas = append(m.Nifas, Opsi{Kode: r[1], Label: r[2], Keterangan: r[3]})
	}
	rows, err = bacaCSV(fsys, "data/poned/batas.csv", 6)
	if err != nil {
		return err
	}
	m.Batas = map[string]Batas{}
	for i, r := range rows {
		lo, err1 := angka(r[2])
		hi, err2 := angka(r[3])
		if err1 != nil || err2 != nil || lo > hi {
			return fmt.Errorf("poned/batas.csv baris %d tidak valid", i+2)
		}
		m.Batas[r[1]] = Batas{Min: lo, Max: hi, Satuan: r[4], Sumber: r[5]}
	}
	for _, k := range []string{"djj", "shk_umur_jam", "bblr_gram"} {
		if _, ok := m.Batas[k]; !ok {
			return fmt.Errorf("poned/batas.csv: %s tidak ada", k)
		}
	}
	if err := m.muatKelahiran(fsys); err != nil {
		return fmt.Errorf("data kelahiran: %w", err)
	}
	return nil
}

// muatPNCIsian memuat isian hasil pemeriksaan nifas dari definisi bersama dengan Kunjungan Sehat
// (data/klinis/nifas-neonatus-isian.csv). Isian yang sudah punya tempat sendiri pada kunjungan nifas PONED (tanggal
// persalinan dan gravida, partus, abortus dari catatan persalinan; jumlah perdarahan) dilewati lewat kolom ranap.
func muatPNCIsian(fsys fs.FS) ([]BagianIsian, error) {
	return muatIsianBersama(fsys, rajal.KIANifas, "pnc", "Hasil pemeriksaan nifas (Playbook SATUSEHAT PNC)")
}

// muatIsianBersama mengambil isian satu bagian (nifas atau neonatus) dari definisi bersama dengan Kunjungan Sehat, hanya
// yang ditandai dipakai di PONED (kolom ranap bukan "tidak"), sebagai satu bagian isian PONED.
func muatIsianBersama(fsys fs.FS, bagian, kode, label string) ([]BagianIsian, error) {
	semua, err := rajal.MuatIsianKIA(fsys)
	if err != nil {
		return nil, fmt.Errorf("isian %s untuk PONED: %w", bagian, err)
	}
	b := BagianIsian{Kode: kode, Label: label}
	for _, x := range semua {
		if x.Bagian != bagian || !x.DiPONED {
			continue
		}
		f := FieldIsian{Kode: x.Kode, Label: x.Label, Pilihan: x.Pilihan, Sumber: ""}
		switch x.Jenis {
		case "pilihan":
			f.Jenis = "pilihan"
		case "teks":
			f.Jenis = "baris"
		default:
			return nil, fmt.Errorf("nifas-neonatus-isian.csv: isian %q berjenis %q belum didukung pada PONED", x.Kode, x.Jenis)
		}
		b.Field = append(b.Field, f)
	}
	if len(b.Field) == 0 {
		return nil, fmt.Errorf("nifas-neonatus-isian.csv: tidak ada isian %s untuk PONED", bagian)
	}
	return []BagianIsian{b}, nil
}

// LabelPNC mengembalikan label isian hasil pemeriksaan nifas, atau kodenya bila tidak dikenal.
func (m *Master) LabelPNC(kode string) string {
	for _, b := range m.PNCIsian {
		for _, f := range b.Field {
			if f.Kode == kode {
				return f.Label
			}
		}
	}
	return kode
}

// PeringatanNifas menyusun peringatan lunak dari isian hasil pemeriksaan satu kunjungan nifas.
func (m *Master) PeringatanNifas(k KunjunganNifas) []string {
	var out []string
	for _, w := range rajal.TandaNifas(k.Isian) {
		out = append(out, w.Pesan)
	}
	return out
}

// OpsiPoned mencari pilihan PONED.
func (m *Master) OpsiPoned(kelompok, kode string) (Opsi, bool) {
	for _, o := range m.Poned[kelompok] {
		if o.Kode == kode {
			return o, true
		}
	}
	return Opsi{}, false
}

// LabelPoned mengembalikan label pilihan PONED, atau kode bila tidak dikenal.
func (m *Master) LabelPoned(kelompok, kode string) string {
	if o, ok := m.OpsiPoned(kelompok, kode); ok {
		return o.Label
	}
	return kode
}

// LabelNifas mengembalikan label butir layanan nifas.
func (m *Master) LabelNifas(kode string) string {
	for _, o := range m.Nifas {
		if o.Kode == kode {
			return o.Label
		}
	}
	return kode
}

// FormatWaktu adalah format isian waktu (input datetime-local).
const FormatWaktu = "2006-01-02T15:04"

func punya(daftar []string, v string) bool {
	for _, x := range daftar {
		if x == v {
			return true
		}
	}
	return false
}

// saringIsian memeriksa isian formulir berbasis data. form berisi nilai per kode (multi boleh lebih dari satu).
// Hanya kode yang ada di def dan dikirim formulir yang dikembalikan; nilai kosong berarti hapus.
func saringIsian(def []BagianIsian, form map[string][]string) (map[string]string, error) {
	out := map[string]string{}
	for _, b := range def {
		for _, f := range b.Field {
			vs, ada := form[f.Kode]
			if !ada {
				continue
			}
			v := ""
			if len(vs) > 0 {
				v = strings.TrimSpace(vs[0])
			}
			switch f.Jenis {
			case "multi":
				var pilih []string
				for _, x := range vs {
					x = strings.TrimSpace(x)
					if x == "" {
						continue
					}
					if !punya(f.Pilihan, x) {
						return nil, fmt.Errorf("%s: %w", f.Label, ErrPilihan)
					}
					pilih = append(pilih, x)
				}
				v = strings.Join(pilih, "; ")
			case "pilihan":
				if v != "" && !punya(f.Pilihan, v) {
					return nil, fmt.Errorf("%s: %w", f.Label, ErrPilihan)
				}
			case "angka":
				if v != "" {
					if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 100000 {
						return nil, fmt.Errorf("%s: %w", f.Label, ErrAngka)
					}
				}
			case "waktu":
				if v != "" {
					if _, err := time.Parse(FormatWaktu, v); err != nil {
						return nil, fmt.Errorf("%s: %w", f.Label, ErrWaktu)
					}
				}
			case "baris":
				v = potong(v, maksBaris)
			default:
				v = potong(v, maksTeks)
			}
			out[f.Kode] = v
		}
	}
	return out, nil
}

// Terpilih menyatakan apakah nilai multi (dipisah "; ") memuat pilihan p. Dipakai template.
func (m *Master) Terpilih(nilai, p string) bool {
	for _, x := range strings.Split(nilai, "; ") {
		if x == p {
			return true
		}
	}
	return false
}
