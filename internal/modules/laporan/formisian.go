package laporan

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/ekspor"
	"github.com/gazali-arch/rme-kapuas-app/internal/reporting"
	"github.com/xuri/excelize/v2"
)

// Formulir isian: formulir PMK 31/2019 yang datanya belum tercatat di RME dan diisi Puskesmas (Formulir 1, 2, 3, 4, 6, 7, 8, 9, 20).
// Baris dari data/laporan/formulir-NN.csv. Jenis baris: judul, angka (satu atau beberapa kolom), pilihan (mis.
// Ya/Tidak), desa (tabel per desa wilayah kerja dengan kolom tertentu; JUMLAH dihitung), catatan (bagian lampiran yang
// belum dapat diisi di aplikasi), otomatis (nilai dibaca dari data berversi, bukan diisi; kunci sumber di
// sumberOtomatis). Kolom dapat berupa rumus: "Total=1+2+3" (jumlah) atau "Cakupan (%)=2/1"
// (persentase satu desimal), dengan nomor kolom dalam baris yang sama.

// KolomIsian adalah satu kolom.
type KolomIsian struct {
	Judul  string
	Jumlah []int // indeks kolom yang dijumlahkan (rumus +)
	// Atas dan Bawah adalah indeks kolom pembilang dan penyebut rumus persen ("2/1" atau "3+4/1+2"), masing-masing
	// dijumlahkan dulu.
	Atas, Bawah []int
	AdaBagi     bool
	// Master adalah sumber master sarana (mis. "upkdk:Pustu", "sekolah:sd") untuk kolom yang dihitung dari jumlah sarana
	// di desa itu.
	Master string
	// Sasaran adalah kode kelompok tabel sasaran (data/wilayah/sasaran-kelompok.csv) untuk kolom yang dibaca otomatis
	// menurut desa dan tahun laporan; SasaranJK "L", "P", atau kosong (jumlah).
	Sasaran, SasaranJK string
}

// Rumus menyatakan kolom dihitung atau dibaca otomatis, bukan diisi.
func (k KolomIsian) Rumus() bool {
	return len(k.Jumlah) > 0 || k.AdaBagi || k.Sasaran != "" || k.Master != ""
}

// Otomatis menyatakan kolom dibaca dari data berversi (tabel sasaran atau master sarana), bukan dihitung dari kolom lain.
func (k KolomIsian) Otomatis() bool { return k.Sasaran != "" || k.Master != "" }

func daftarIndeks(s string) ([]int, bool) {
	var out []int
	for _, p := range strings.Split(s, "+") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out = append(out, n-1)
	}
	return out, true
}

// BarisIsian adalah satu baris formulir isian.
type BarisIsian struct {
	Versi, Kunci, Jenis, Label, Satuan string
	Definisi                           string // definisi operasional dari Lampiran Permenkes 31/2019 (Tata Cara Pengisian)
	Kolom                              []KolomIsian
	Pilihan                            []string
	Sumber                             string // jenis otomatis: kunci sumber nilai; jenis daftar: sumber master sarana
}

// sumberOtomatis adalah kunci sumber nilai baris otomatis yang dikenal nilaiOtomatis.
var sumberOtomatis = map[string]bool{"puskesmas_nama": true, "puskesmas_kode": true, "puskesmas_alamat": true,
	"puskesmas_kecamatan": true, "puskesmas_kabupaten": true, "puskesmas_provinsi": true, "puskesmas_koordinat": true,
	"kategori_wilayah": true, "kategori_kemampuan": true, "jumlah_desa": true, "jumlah_penduduk": true,
	"jumlah_pustu": true, "jumlah_poskesdes": true, "jumlah_polindes": true, "jumlah_posyandu": true,
	"jumlah_sd": true, "jumlah_sltp": true, "jumlah_slta": true}

// sumberMasterOtomatis memetakan kunci baris otomatis ke sumber master sarana.
var sumberMasterOtomatis = map[string]string{"jumlah_pustu": "upkdk:Pustu", "jumlah_poskesdes": "upkdk:Poskesdes",
	"jumlah_polindes": "upkdk:Polindes", "jumlah_posyandu": "posyandu", "jumlah_sd": "sekolah:sd", "jumlah_sltp": "sekolah:sltp",
	"jumlah_slta": "sekolah:slta"}

// FormIsian adalah satu formulir isian.
type FormIsian struct {
	Kode, No, Judul, Rute, Periode string // Kode "F2"; Periode "bulanan", "tahunan", atau "mingguan"
	Bagian                         string // BagianPMK (bawaan) atau BagianKlaster
	Baris                          []BarisIsian
}

func bacaKolom(spec string) ([]KolomIsian, error) {
	if strings.TrimSpace(spec) == "" {
		return []KolomIsian{{Judul: "Jumlah"}}, nil
	}
	var out []KolomIsian
	for _, s := range strings.Split(spec, ";") {
		judul, rumus, ada := strings.Cut(s, "=")
		k := KolomIsian{Judul: strings.TrimSpace(judul)}
		if ada && strings.HasPrefix(rumus, "sasaran:") {
			bag := strings.Split(strings.TrimPrefix(rumus, "sasaran:"), ":")
			k.Sasaran = bag[0]
			if len(bag) > 1 {
				k.SasaranJK = bag[1]
			}
			if k.Sasaran == "" || len(bag) > 2 || (k.SasaranJK != "" && k.SasaranJK != "L" && k.SasaranJK != "P") {
				return nil, fmt.Errorf("rumus %q tidak valid", s)
			}
		} else if ada && strings.HasPrefix(rumus, "master:") {
			k.Master = strings.TrimPrefix(rumus, "master:")
			if !SumberSah(k.Master) {
				return nil, fmt.Errorf("rumus %q tidak valid", s)
			}
		} else if ada {
			var ok bool
			if a, b, bagi := strings.Cut(rumus, "/"); bagi {
				var ok2 bool
				k.Atas, ok = daftarIndeks(a)
				k.Bawah, ok2 = daftarIndeks(b)
				k.AdaBagi, ok = true, ok && ok2
			} else {
				k.Jumlah, ok = daftarIndeks(rumus)
			}
			if !ok {
				return nil, fmt.Errorf("rumus %q tidak valid", s)
			}
		}
		out = append(out, k)
	}
	for _, k := range out {
		for _, i := range append(append(append([]int{}, k.Jumlah...), k.Atas...), k.Bawah...) {
			if i < 0 || i >= len(out) {
				return nil, fmt.Errorf("rumus kolom %q merujuk kolom di luar baris", k.Judul)
			}
		}
	}
	return out, nil
}

// MuatFormIsian membaca baris formulir isian.
func MuatFormIsian(fsys fs.FS, f FormIsian, berkas string) (FormIsian, error) {
	fh, err := fsys.Open(berkas)
	if err != nil {
		return f, fmt.Errorf("buka %s: %w", berkas, err)
	}
	defer func() { _ = fh.Close() }()
	rows, err := csv.NewReader(fh).ReadAll()
	if err != nil {
		return f, fmt.Errorf("baca %s: %w", berkas, err)
	}
	ada := map[string]bool{}
	for i, r := range rows[1:] {
		if len(r) < 7 {
			return f, fmt.Errorf("%s baris %d: kolom kurang", berkas, i+2)
		}
		b := BarisIsian{Versi: r[0], Kunci: r[1], Jenis: r[2], Label: r[3], Satuan: r[4]}
		if len(r) > 7 {
			b.Definisi = r[7]
		}
		if b.Kunci == "" || ada[b.Kunci] || b.Label == "" {
			return f, fmt.Errorf("%s baris %d tidak valid", berkas, i+2)
		}
		ada[b.Kunci] = true
		switch b.Jenis {
		case "judul", "catatan":
		case "otomatis":
			if !sumberOtomatis[r[6]] {
				return f, fmt.Errorf("%s baris %d: sumber otomatis %q tidak dikenal", berkas, i+2, r[6])
			}
			b.Sumber = r[6]
		case "daftar":
			if !SumberSah(r[6]) {
				return f, fmt.Errorf("%s baris %d: sumber daftar %q tidak dikenal", berkas, i+2, r[6])
			}
			b.Sumber = r[6]
			if b.Kolom, err = bacaKolom(r[5]); err != nil {
				return f, fmt.Errorf("%s baris %d: %w", berkas, i+2, err)
			}
		case "angka", "desa":
			if b.Kolom, err = bacaKolom(r[5]); err != nil {
				return f, fmt.Errorf("%s baris %d: %w", berkas, i+2, err)
			}
		case "pilihan":
			b.Pilihan = strings.Split(r[6], ";")
			if len(b.Pilihan) < 2 {
				return f, fmt.Errorf("%s baris %d: pilihan kurang", berkas, i+2)
			}
		default:
			return f, fmt.Errorf("%s baris %d: jenis %q tidak dikenal", berkas, i+2, b.Jenis)
		}
		f.Baris = append(f.Baris, b)
	}
	return f, nil
}

// FormIsianBaku mengembalikan definisi formulir isian dari data berversi: Formulir 1, 2, 3, 4, 6, 7, 8, 9, 17, dan 20
// PMK 31/2019, dan Laporan Klaster menurut format Dinkes Kab. Kapuas (PWS KIA, KB, lansia, SPM usia produktif).
func FormIsianBaku(fsys fs.FS) ([]FormIsian, error) {
	defs := []struct {
		f      FormIsian
		berkas string
	}{
		{FormIsian{Kode: "F1", No: "Formulir 1", Judul: "Laporan Tahunan Data Dasar Puskesmas", Rute: "/rme/laporan/formulir-1", Periode: "tahunan"}, "data/laporan/formulir-01.csv"},
		{FormIsian{Kode: "F2", No: "Formulir 2", Judul: "Laporan Bulanan Promosi Kesehatan", Rute: "/rme/laporan/formulir-2", Periode: "bulanan"}, "data/laporan/formulir-02.csv"},
		{FormIsian{Kode: "F3", No: "Formulir 3", Judul: "Laporan Bulanan Kesehatan Lingkungan", Rute: "/rme/laporan/formulir-3", Periode: "bulanan"}, "data/laporan/formulir-03.csv"},
		{FormIsian{Kode: "F4", No: "Formulir 4", Judul: "Laporan Bulanan Gizi, Kesehatan Ibu dan Anak", Rute: "/rme/laporan/formulir-4", Periode: "bulanan"}, "data/laporan/formulir-04.csv"},
		{FormIsian{Kode: "F6", No: "Formulir 6", Judul: "Laporan Bulanan Pengendalian Penyakit Menular", Rute: "/rme/laporan/formulir-6", Periode: "bulanan"}, "data/laporan/formulir-06.csv"},
		{FormIsian{Kode: "F7", No: "Formulir 7", Judul: "Laporan Bulanan Pengendalian Penyakit Tidak Menular", Rute: "/rme/laporan/formulir-7", Periode: "bulanan"}, "data/laporan/formulir-07.csv"},
		{FormIsian{Kode: "F8", No: "Formulir 8", Judul: "Laporan Bulanan Keperawatan Kesehatan Masyarakat", Rute: "/rme/laporan/formulir-8", Periode: "bulanan"}, "data/laporan/formulir-08.csv"},
		{FormIsian{Kode: "F9", No: "Formulir 9", Judul: "Laporan Bulanan Kesehatan Kerja dan Olah Raga", Rute: "/rme/laporan/formulir-9", Periode: "bulanan"}, "data/laporan/formulir-09.csv"},
		{FormIsian{Kode: "F17", No: "Formulir 17", Judul: "Laporan Data Mingguan Penyakit Menular Potensi KLB (W2)", Rute: "/rme/laporan/formulir-17", Periode: "mingguan"}, "data/laporan/formulir-17.csv"},
		{FormIsian{Kode: "PWS-ANC", No: "PWS-ANC", Judul: "PWS KIA Pelayanan Antenatal", Rute: "/rme/laporan/klaster/pws-anc", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-pws-anc.csv"},
		{FormIsian{Kode: "PWS-BERSALIN", No: "PWS-BERSALIN", Judul: "PWS KIA Persalinan", Rute: "/rme/laporan/klaster/pws-bersalin", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-pws-bersalin.csv"},
		{FormIsian{Kode: "PWS-ANC-TERPADU", No: "PWS-ANC-TERPADU", Judul: "PWS KIA ANC Terpadu", Rute: "/rme/laporan/klaster/pws-anc-terpadu", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-pws-anc-terpadu.csv"},
		{FormIsian{Kode: "PWS-KOMPLIKASI", No: "PWS-KOMPLIKASI", Judul: "PWS KIA Data Ibu Hamil Komplikasi", Rute: "/rme/laporan/klaster/pws-komplikasi", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-pws-komplikasi.csv"},
		{FormIsian{Kode: "PWS-PELATIHAN", No: "PWS-PELATIHAN", Judul: "PWS KIA Pelatihan", Rute: "/rme/laporan/klaster/pws-pelatihan", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-pws-pelatihan.csv"},
		{FormIsian{Kode: "KB", No: "KB", Judul: "Laporan KB Bulanan", Rute: "/rme/laporan/klaster/kb", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-kb.csv"},
		{FormIsian{Kode: "LANSIA", No: "LANSIA", Judul: "Laporan Lansia (Capaian)", Rute: "/rme/laporan/klaster/lansia", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-lansia.csv"},
		{FormIsian{Kode: "LANSIA-MORBIDITAS", No: "LANSIA-MORBIDITAS", Judul: "Laporan Lansia (Morbiditas)", Rute: "/rme/laporan/klaster/lansia-morbiditas", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-lansia-morbiditas.csv"},
		{FormIsian{Kode: "SPM-UP", No: "SPM-UP", Judul: "Laporan SPM Usia Produktif", Rute: "/rme/laporan/klaster/spm-usia-produktif", Periode: "bulanan", Bagian: BagianKlaster}, "data/laporan/klaster-spm-usia-produktif.csv"},
		{FormIsian{Kode: "F20", No: "Formulir 20", Judul: "Laporan Tahunan Program", Rute: "/rme/laporan/formulir-20", Periode: "tahunan"}, "data/laporan/formulir-20.csv"},
	}
	var out []FormIsian
	for _, d := range defs {
		f, err := MuatFormIsian(fsys, d.f, d.berkas)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// Sel adalah satu nilai pada tampilan (angka terisi, rumus, atau kosong).
type Sel struct {
	Nilai  int
	Ada    bool
	Persen bool // Nilai dalam persepuluhan persen
	Rumus  bool
	Nama   string // nama input formulir (kosong untuk rumus atau bila pengguna tidak berhak mengisi)
	Label  string // label aksesibel input
}

// Teks menampilkan nilai sel.
func (s Sel) Teks() string {
	switch {
	case !s.Ada:
		return ""
	case s.Persen:
		return TeksPersen(s.Nilai)
	}
	return strconv.Itoa(s.Nilai)
}

// BarisDesa adalah satu baris tabel per desa.
type BarisDesa struct {
	Desa string
	Sel  []Sel
}

// TampilIsian adalah satu baris formulir isian yang siap ditampilkan.
type TampilIsian struct {
	BarisIsian
	Teks    string      // otomatis: nilai yang dibaca dari data berversi; kosong bila belum tersedia
	Boleh   bool        // pengguna boleh mengisi (input ditampilkan)
	Sel     []Sel       // angka: satu baris; pilihan: Sel[0].Nilai = nomor pilihan
	Desa    []BarisDesa // jenis desa
	Total   []Sel       // jenis desa: baris JUMLAH
	Dipilih string
}

func kunciSel(b BarisIsian, kol int, desa string) string {
	k := b.Kunci + "#" + strconv.Itoa(kol+1)
	if desa != "" {
		k += "@" + desa
	}
	return k
}

// hitungRumus mengisi sel rumus dari sel isian.
func hitungRumus(kol []KolomIsian, sel []Sel) {
	for i, k := range kol {
		switch {
		case len(k.Jumlah) > 0:
			s := Sel{Rumus: true}
			for _, j := range k.Jumlah {
				if sel[j].Ada {
					s.Nilai, s.Ada = s.Nilai+sel[j].Nilai, true
				}
			}
			sel[i] = s
		case k.AdaBagi:
			jumlah := func(idx []int) (int, bool) {
				n, ada := 0, false
				for _, j := range idx {
					if sel[j].Ada {
						n, ada = n+sel[j].Nilai, true
					}
				}
				return n, ada
			}
			a, okA := jumlah(k.Atas)
			b, okB := jumlah(k.Bawah)
			s := Sel{Rumus: true, Persen: true}
			if okA && okB && b > 0 {
				s.Nilai, s.Ada = reporting.Persepuluhan(a, b), true
			}
			sel[i] = s
		}
	}
}

// SusunIsian menyusun tampilan formulir untuk lingkup dan periode (YYYY-MM atau YYYY).
func (h *Handler) SusunIsian(f FormIsian, l Lingkup, per string) []TampilIsian {
	tahun := 0
	if len(per) >= 4 {
		tahun, _ = strconv.Atoi(per[:4])
	}
	ambilUnit := func(units []loket.Unit, kunci string) (int, bool) {
		n, ada := 0, false
		if h.Isian == nil {
			return 0, false
		}
		for _, u := range units {
			if v, ok := h.Isian.Ambil(u.ID, f.Kode, per, kunci); ok && v.Baru != nil {
				n, ada = n+*v.Baru, true
			}
		}
		return n, ada
	}
	ambil := func(kunci string) (int, bool) { return ambilUnit(l.Units, kunci) }
	// wilayah adalah satu baris tabel per desa: desa wilayah kerja (lingkup Puskesmas) atau Puskesmas (lingkup
	// kabupaten, menjumlahkan desa wilayah kerjanya). kode adalah kode desa untuk kolom sasaran.
	type wilayah struct {
		nama  string
		unit  []loket.Unit
		desa  []string // nama desa untuk kunci isian
		kode  []string
		label string
	}
	var daftar []wilayah
	semuaKode := []string{}
	kodeUnit := map[string][]string{}
	namaDesa := map[string]string{}
	for _, u := range l.Units {
		kode := map[string]string{}
		for _, d := range h.rj.Lk.Desa {
			if d.Puskesmas == u.Nama {
				kode[d.Nama] = d.Kode
				namaDesa[d.Kode] = d.Nama
			}
		}
		var w wilayah
		if l.Kode == "kab" {
			w = wilayah{nama: u.Nama, unit: []loket.Unit{u}, label: u.Nama}
		}
		for _, d := range h.DesaWilayah(u) {
			semuaKode = append(semuaKode, kode[d])
			kodeUnit[u.ID] = append(kodeUnit[u.ID], kode[d])
			if l.Kode == "kab" {
				w.desa, w.kode = append(w.desa, d), append(w.kode, kode[d])
				continue
			}
			daftar = append(daftar, wilayah{nama: d, unit: []loket.Unit{u}, desa: []string{d}, kode: []string{kode[d]}, label: d})
		}
		if l.Kode == "kab" {
			daftar = append(daftar, w)
		}
	}
	// barisSarana menyusun baris tabel jenis daftar: satu baris per sarana (lingkup Puskesmas) atau per Puskesmas
	// (lingkup kabupaten, menjumlahkan sarananya).
	barisSarana := func(sumber string) []wilayah {
		var out []wilayah
		for _, u := range l.Units {
			item := h.Sarana.Daftar(sumber, kodeUnit[u.ID])
			if l.Kode == "kab" {
				w := wilayah{nama: u.Nama, unit: []loket.Unit{u}, label: u.Nama}
				for _, x := range item {
					w.desa, w.kode = append(w.desa, x.ID), append(w.kode, x.KodeDesa)
				}
				out = append(out, w)
				continue
			}
			for _, x := range item {
				out = append(out, wilayah{nama: x.ID, unit: []loket.Unit{u}, desa: []string{x.ID}, kode: []string{x.KodeDesa},
					label: x.Nama + " (" + x.Kategori + ", " + namaDesa[x.KodeDesa] + ")"})
			}
		}
		return out
	}
	sasaran := func(k KolomIsian, kode []string) (int, bool) {
		lk, pk, jk, ok := h.Sasaran.Jumlah(tahun, kode, k.Sasaran)
		switch k.SasaranJK {
		case "L":
			return lk, ok
		case "P":
			return pk, ok
		}
		return jk, ok
	}
	isiSel := func(b BarisIsian, w *wilayah) []Sel {
		sel := make([]Sel, len(b.Kolom))
		for i, k := range b.Kolom {
			if k.Otomatis() {
				kode := semuaKode
				if w != nil {
					kode = w.kode
				}
				var n int
				var ok bool
				if k.Sasaran != "" {
					n, ok = sasaran(k, kode)
				} else {
					n, ok = h.Sarana.Hitung(k.Master, kode)
				}
				sel[i] = Sel{Rumus: true, Nilai: n, Ada: ok}
				continue
			}
			if k.Rumus() {
				continue
			}
			if w != nil && len(w.desa) != 1 { // baris Puskesmas pada lingkup kabupaten: jumlah isian desanya, hanya baca
				for _, d := range w.desa {
					if n, ok := ambilUnit(w.unit, kunciSel(b, i, d)); ok {
						sel[i].Nilai, sel[i].Ada = sel[i].Nilai+n, true
					}
				}
				continue
			}
			desa := ""
			if w != nil {
				desa = w.desa[0]
			}
			kunci := kunciSel(b, i, desa)
			sel[i].Nama = "v_" + kunci
			sel[i].Label = b.Label
			if len(b.Kolom) > 1 {
				sel[i].Label += " – " + k.Judul
			}
			if desa != "" {
				sel[i].Label += ", " + desa
			}
			if w != nil {
				sel[i].Nilai, sel[i].Ada = ambilUnit(w.unit, kunci)
			} else {
				sel[i].Nilai, sel[i].Ada = ambil(kunci)
			}
		}
		hitungRumus(b.Kolom, sel)
		return sel
	}
	var out []TampilIsian
	for _, b := range f.Baris {
		t := TampilIsian{BarisIsian: b}
		switch b.Jenis {
		case "otomatis":
			t.Teks = h.nilaiOtomatis(l, per, b.Sumber)
		case "angka":
			t.Sel = isiSel(b, nil)
		case "pilihan":
			n, ok := ambil(kunciSel(b, 0, ""))
			t.Sel = []Sel{{Nilai: n, Ada: ok, Nama: "v_" + kunciSel(b, 0, "")}}
			if ok && n >= 1 && n <= len(b.Pilihan) {
				t.Dipilih = b.Pilihan[n-1]
			}
		case "desa", "daftar":
			baris := daftar
			if b.Jenis == "daftar" {
				baris = barisSarana(b.Sumber)
			}
			t.Total = make([]Sel, len(b.Kolom))
			for i := range baris {
				w := &baris[i]
				sel := isiSel(b, w)
				t.Desa = append(t.Desa, BarisDesa{Desa: w.label, Sel: sel})
				for i, s := range sel {
					if (!b.Kolom[i].Rumus() || b.Kolom[i].Otomatis()) && s.Ada {
						t.Total[i].Nilai, t.Total[i].Ada = t.Total[i].Nilai+s.Nilai, true
					}
				}
			}
			for i, k := range b.Kolom {
				if k.Otomatis() {
					t.Total[i].Rumus = true
				}
			}
			hitungRumus(b.Kolom, t.Total)
		}
		out = append(out, t)
	}
	return out
}

// nilaiOtomatis membaca nilai baris otomatis untuk lingkup satu Puskesmas pada periode (YYYY atau YYYY-MM). Lingkup
// kabupaten tidak memakai nilai ini karena baris otomatis berlaku per Puskesmas.
func (h *Handler) nilaiOtomatis(l Lingkup, per, sumber string) string {
	if len(l.Units) != 1 {
		return ""
	}
	u := l.Units[0]
	tahun := 0
	if len(per) >= 4 {
		tahun, _ = strconv.Atoi(per[:4])
	}
	bagian := strings.Split(u.Alamat, ", ")
	switch sumber {
	case "puskesmas_nama":
		return u.Nama
	case "puskesmas_kode":
		return u.Kode
	case "puskesmas_alamat":
		return u.Alamat
	case "puskesmas_kecamatan":
		return u.Kecamatan
	case "puskesmas_kabupaten": // dua bagian terakhir alamat: kabupaten, provinsi
		if len(bagian) >= 2 {
			return bagian[len(bagian)-2]
		}
	case "puskesmas_provinsi":
		if len(bagian) >= 2 {
			return bagian[len(bagian)-1]
		}
	case "puskesmas_koordinat":
		if u.Lat != "" && u.Lon != "" {
			return u.Lat + ", " + u.Lon
		}
	case "kategori_wilayah":
		return u.Karakteristik
	case "kategori_kemampuan":
		return u.Kemampuan
	case "jumlah_desa":
		if n := len(h.DesaWilayah(u)); n > 0 {
			return strconv.Itoa(n)
		}
	case "jumlah_pustu", "jumlah_poskesdes", "jumlah_polindes", "jumlah_posyandu", "jumlah_sd", "jumlah_sltp", "jumlah_slta":
		var kode []string
		for _, d := range h.rj.Lk.Desa {
			if d.Puskesmas == u.Nama {
				kode = append(kode, d.Kode)
			}
		}
		if n, ok := h.Sarana.Hitung(sumberMasterOtomatis[sumber], kode); ok {
			return strconv.Itoa(n)
		}
	case "jumlah_penduduk":
		var kode []string
		for _, d := range h.rj.Lk.Desa {
			if d.Puskesmas == u.Nama {
				kode = append(kode, d.Kode)
			}
		}
		if n, ok := h.Sasaran.JumlahPenduduk(tahun, kode); ok {
			return strconv.Itoa(n)
		}
	}
	return ""
}

func (f FormIsian) periodeDari(r *http.Request, q string, now time.Time) (per, label string, awal time.Time) {
	if f.Periode == "mingguan" {
		awal = MingguLaporan(q, now)
		return KunciMinggu(awal), LabelMinggu(awal), awal
	}
	if f.Periode == "tahunan" {
		th := now.Year()
		if n, err := strconv.Atoi(q); err == nil && n >= now.Year()-2 && n <= now.Year() {
			th = n
		}
		return strconv.Itoa(th), "Tahun " + strconv.Itoa(th), time.Date(th, 1, 1, 0, 0, 0, 0, loket.WIB)
	}
	a := bulanLaporan(q, now)
	return a.Format("2006-01"), periode(a), a
}

type formIsianPage struct {
	pageBase
	F               FormIsian
	Baris           []TampilIsian
	Bagian          []BagianIsian
	Ringkas         RingkasIsian
	Per, PerLabel   string
	Pilihan         []struct{ Nilai, Label string }
	Lingkup         Lingkup
	Lingkups        []PilihanLingkup
	Kueri           string
	BolehIsi, Kunci bool
	Berhasil        string
	// BukaPer adalah periode yang masih dapat diisi (bulan berjalan) bila periode terpilih sudah dikunci.
	BukaPer, BukaLabel string
}

// hapusNama membuat tampilan hanya-baca: sel tanpa nama input ditampilkan sebagai angka.
func hapusNama(baris []TampilIsian) {
	for i := range baris {
		for j := range baris[i].Sel {
			baris[i].Sel[j].Nama = ""
		}
		for k := range baris[i].Desa {
			for j := range baris[i].Desa[k].Sel {
				baris[i].Desa[k].Sel[j].Nama = ""
			}
		}
	}
}

func (h *Handler) cariFormIsian(kode string) (FormIsian, bool) {
	for _, f := range h.FormIsian {
		if f.Rute == "/rme/laporan/"+kode {
			return f, true
		}
	}
	return FormIsian{}, false
}

// lingkupIsian membatasi lingkup formulir isian ke Puskesmas atau kabupaten (isian tidak terpilah per desa).
func (h *Handler) lingkupIsian(r *http.Request, u loket.Unit) (Lingkup, []PilihanLingkup) {
	l, pil := h.lingkup(r, u)
	if l.Kode != "kab" {
		l = SatuUnit(u)
	}
	var out []PilihanLingkup
	for _, p := range pil {
		if p.Nilai == "" || p.Nilai == "kab" {
			out = append(out, p)
		}
	}
	return l, out
}

func (h *Handler) formIsian(w http.ResponseWriter, r *http.Request) {
	f, ok := h.cariFormIsian(r.PathValue("form"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	b := h.base(r, f.No+" "+f.Judul)
	pesan := ""
	if r.URL.Query().Get("ok") == "isian" {
		pesan = "ok"
	}
	h.renderFormIsian(w, r, b, f, r.URL.Query().Get("periode"), http.StatusOK, pesan)
}

func (h *Handler) renderFormIsian(w http.ResponseWriter, r *http.Request, b pageBase, f FormIsian, q string, status int, pesan string) {
	b.Tab = BagianPMK
	if f.Bagian != "" {
		b.Tab = f.Bagian
	}
	d := formIsianPage{pageBase: b, F: f}
	var awal time.Time
	d.Per, d.PerLabel, awal = f.periodeDari(r, q, b.Now)
	switch f.Periode {
	case "tahunan":
		for i := 0; i < 3; i++ {
			th := strconv.Itoa(b.Now.Year() - i)
			d.Pilihan = append(d.Pilihan, struct{ Nilai, Label string }{th, "Tahun " + th})
		}
	case "mingguan":
		d.Pilihan = PilihanMinggu(b.Now)
	default:
		d.Pilihan = h.pilihanBulan(b.Now)
		d.Kunci = h.Terkunci(r.Context(), b.Unit, awal)
		if d.Kunci && q == "" { // bulan lalu sudah tutup buku: buka bulan berjalan agar dapat diisi
			ini := time.Date(b.Now.Year(), b.Now.Month(), 1, 0, 0, 0, 0, loket.WIB)
			d.Per, d.PerLabel, awal = ini.Format("2006-01"), periode(ini), ini
			d.Kunci = h.Terkunci(r.Context(), b.Unit, awal)
		}
		if d.Kunci {
			ini := time.Date(b.Now.Year(), b.Now.Month(), 1, 0, 0, 0, 0, loket.WIB)
			if !ini.Equal(awal) {
				d.BukaPer, d.BukaLabel = ini.Format("2006-01"), periode(ini)
			}
		}
	}
	d.Lingkup, d.Lingkups = h.lingkupIsian(r, b.Unit)
	d.Kueri = "periode=" + d.Per
	if d.Lingkup.Kode != "" {
		d.Kueri += "&lingkup=" + d.Lingkup.Kode
	}
	d.BolehIsi = BolehIsi(r) && h.Isian != nil && d.Lingkup.Kode == "" && !d.Kunci
	d.Baris = h.SusunIsian(f, d.Lingkup, d.Per)
	if !d.BolehIsi {
		hapusNama(d.Baris)
	}
	for i := range d.Baris {
		d.Baris[i].Boleh = d.BolehIsi
	}
	d.Bagian, d.Ringkas = SusunBagian(d.Baris)
	if !d.BolehIsi && d.Ringkas.Kelas == "merah" {
		d.Ringkas.Pesan = "Belum ada isian pada periode ini."
	}
	if pesan == "ok" {
		d.Berhasil = "Isian Puskesmas tersimpan."
	} else {
		d.Pesan = pesan
	}
	if err := h.r.Render(w, status, "laporan_isian", "layout", d); err != nil {
		log.Printf("render laporan_isian: %v", err)
		http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
	}
}

func (h *Handler) simpanFormIsian(w http.ResponseWriter, r *http.Request) {
	f, ok := h.cariFormIsian(r.PathValue("form"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	b := h.base(r, f.No)
	if !BolehIsi(r) || h.Isian == nil {
		http.Error(w, "Anda tidak berhak mengisi laporan ini.", http.StatusForbidden)
		return
	}
	per, _, awal := f.periodeDari(r, r.PostFormValue("periode"), b.Now)
	if f.Periode == "bulanan" && h.Terkunci(r.Context(), b.Unit, awal) {
		h.renderFormIsian(w, r, b, f, per, http.StatusConflict, "Laporan bulan ini sudah dikunci (tutup buku); isian tidak dapat diubah.")
		return
	}
	oleh := h.olehUnit(r, b.Unit.ID)
	nama := PeranLaporan
	if sess, ok := auth.FromContext(r.Context()); ok {
		nama = sess.Nama
	}
	type nilai struct {
		kunci string
		v     *int
	}
	var semua []nilai
	for _, t := range h.SusunIsian(f, SatuUnit(b.Unit), per) {
		var sel []Sel
		switch t.Jenis {
		case "angka", "pilihan":
			sel = t.Sel
		case "desa", "daftar":
			for _, d := range t.Desa {
				sel = append(sel, d.Sel...)
			}
		}
		for _, s := range sel {
			if s.Rumus || s.Nama == "" {
				continue
			}
			v, err := bacaAngka(r.PostFormValue(s.Nama))
			if err == nil && t.Jenis == "pilihan" && v != nil && (*v < 1 || *v > len(t.Pilihan)) {
				err = ErrIsian
			}
			if err != nil {
				h.renderFormIsian(w, r, b, f, per, http.StatusUnprocessableEntity, t.Label+": "+ErrIsian.Error()+".")
				return
			}
			semua = append(semua, nilai{strings.TrimPrefix(s.Nama, "v_"), v})
		}
	}
	for _, x := range semua {
		if err := h.Isian.Simpan(r.Context(), b.Unit.ID, f.Kode, per, x.kunci, Nilai{Baru: x.v, Oleh: nama}, oleh); err != nil {
			log.Printf("isian %s: %v", f.Kode, err)
			h.renderFormIsian(w, r, b, f, per, http.StatusInternalServerError, "Isian belum tersimpan karena gangguan. Coba lagi.")
			return
		}
	}
	http.Redirect(w, r, f.Rute+"?periode="+per+"&ok=isian", http.StatusSeeOther) // #nosec G710 -- rute dari katalog, periode hasil parse
}

func (h *Handler) formIsianXLSX(w http.ResponseWriter, r *http.Request) {
	f, ok := h.cariFormIsian(strings.TrimSuffix(r.PathValue("form"), ".xlsx"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	b := h.base(r, f.No)
	per, label, _ := f.periodeDari(r, r.URL.Query().Get("periode"), b.Now)
	lk, _ := h.lingkupIsian(r, b.Unit)
	data, err := BuatXLSXIsian(f, lk.Label, label, h.SusunIsian(f, lk, per))
	if err != nil {
		log.Printf("%s xlsx: %v", f.Kode, err)
		http.Error(w, f.No+" belum dapat disusun. Coba lagi.", http.StatusInternalServerError)
		return
	}
	if !h.catatKeras(w, r, h.olehLingkup(r, b.Unit.ID, lk.Kode), "EXPORT_DATA "+f.No, b.Unit.ID+" "+per+" "+lk.Kode) {
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(strings.TrimPrefix(f.Rute, "/rme/laporan/"), "/", "-")+"-"+b.Unit.ID+"-"+per+`.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil { // #nosec G705 -- arsip XLSX biner (Content-Type spreadsheetml, nosniff), bukan HTML
		log.Printf("tulis %s xlsx: %v", f.Kode, err)
	}
}

// BuatXLSXIsian menyusun workbook formulir isian. Tabel per desa ditulis sesuai lampiran: kolom per kolom formulir,
// baris per desa, lalu JUMLAH. Sel kosong berarti belum diisi.
func BuatXLSXIsian(f FormIsian, unit, per string, baris []TampilIsian) ([]byte, error) {
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	sheet := f.No
	if err := x.SetSheetName("Sheet1", sheet); err != nil {
		return nil, fmt.Errorf("nama lembar: %w", err)
	}
	row := 1
	tulis := func(col int, v string) error {
		cell, err := excelize.CoordinatesToCellName(col, row)
		if err != nil {
			return fmt.Errorf("alamat sel: %w", err)
		}
		if n, err := strconv.Atoi(v); err == nil {
			err = x.SetCellInt(sheet, cell, int64(n))
			if err != nil {
				return fmt.Errorf("tulis sel %s: %w", cell, err)
			}
			return nil
		}
		if err := x.SetCellStr(sheet, cell, ekspor.Aman(v)); err != nil {
			return fmt.Errorf("tulis sel %s: %w", cell, err)
		}
		return nil
	}
	if err := tulis(1, f.No+" "+f.Judul+" · "+unit+" · "+per); err != nil {
		return nil, err
	}
	row += 2
	for _, b := range baris {
		switch b.Jenis {
		case "judul", "catatan":
			if err := tulis(1, b.Label); err != nil {
				return nil, err
			}
			row++
		case "otomatis":
			for c, v := range []string{b.Label, b.Teks} {
				if err := tulis(c+1, v); err != nil {
					return nil, err
				}
			}
			row++
		case "pilihan":
			for c, v := range []string{b.Label, b.Dipilih} {
				if err := tulis(c+1, v); err != nil {
					return nil, err
				}
			}
			row++
		case "angka":
			if len(b.Kolom) > 1 {
				for i, k := range b.Kolom {
					if err := tulis(i+2, k.Judul); err != nil {
						return nil, err
					}
				}
				row++
			}
			if err := tulis(1, b.Label); err != nil {
				return nil, err
			}
			for i, s := range b.Sel {
				if err := tulis(i+2, s.Teks()); err != nil {
					return nil, err
				}
			}
			if b.Satuan != "" {
				if err := tulis(len(b.Sel)+2, b.Satuan); err != nil {
					return nil, err
				}
			}
			row++
		case "desa", "daftar":
			if err := tulis(1, b.Label); err != nil {
				return nil, err
			}
			row++
			kepala := "Desa/Kelurahan"
			if b.Jenis == "daftar" {
				kepala = "Nama"
			}
			if err := tulis(1, kepala); err != nil {
				return nil, err
			}
			for i, k := range b.Kolom {
				if err := tulis(i+2, k.Judul); err != nil {
					return nil, err
				}
			}
			row++
			for _, d := range append(b.Desa, BarisDesa{Desa: "JUMLAH", Sel: b.Total}) {
				if err := tulis(1, d.Desa); err != nil {
					return nil, err
				}
				for i, s := range d.Sel {
					if err := tulis(i+2, s.Teks()); err != nil {
						return nil, err
					}
				}
				row++
			}
		}
	}
	if err := x.SetColWidth(sheet, "A", "A", 70); err != nil {
		return nil, fmt.Errorf("lebar kolom: %w", err)
	}
	buf, err := x.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("tulis workbook: %w", err)
	}
	return buf.Bytes(), nil
}

// BagianIsian adalah satu bagian formulir isian yang dapat dilipat. Bagian utama dimulai dari judul tingkat teratas
// (mis. "I", "A", "1"). Judul satu tingkat di bawahnya (mis. "III.A", "5.a") menjadi sub-bagian lipat di dalam induknya,
// sehingga submenu tidak berdiri sendiri. Urutan baris dipertahankan: Isi memuat baris dan sub-bagian sesuai urutan CSV.
// Baris tingkat teratas yang bukan judul (mis. "3." pada Formulir 9) menjadi bagian Lepas tanpa lipat.
type BagianIsian struct {
	ID            string
	Judul         TampilIsian
	AdaJudul      bool
	Lepas         bool // baris tingkat teratas tanpa judul: tampil apa adanya
	Isi           []ItemBagian
	Total, Terisi int // sel isian (bukan rumus) dan yang sudah terisi, termasuk sub-bagian
}

// ItemBagian adalah satu isi bagian: baris (Baris) atau sub-bagian (Sub).
type ItemBagian struct {
	Baris TampilIsian
	Sub   *BagianIsian
}

// Kelas menyatakan status kelengkapan: "merah" (belum ada yang diisi), "kuning" (sebagian), "hijau" (lengkap);
// kosong bila bagian tidak punya sel isian.
func (b BagianIsian) Kelas() string { return kelasLengkap(b.Terisi, b.Total) }

// Pesan adalah keterangan status dalam kata (warna bukan satu-satunya penanda).
func (b BagianIsian) Pesan() string {
	switch b.Kelas() {
	case "merah":
		return fmt.Sprintf("Belum diisi (0 dari %d)", b.Total)
	case "kuning":
		return fmt.Sprintf("Sebagian (%d dari %d)", b.Terisi, b.Total)
	case "hijau":
		return fmt.Sprintf("Lengkap (%d dari %d)", b.Terisi, b.Total)
	}
	return ""
}

func kelasLengkap(terisi, total int) string {
	switch {
	case total == 0:
		return ""
	case terisi == 0:
		return "merah"
	case terisi < total:
		return "kuning"
	}
	return "hijau"
}

// BelumLengkap adalah bagian yang masih merah atau kuning, untuk ringkasan di atas formulir.
type BelumLengkap struct{ ID, Judul, Kelas, Pesan string }

// RingkasIsian adalah kelengkapan seluruh formulir.
type RingkasIsian struct {
	Total, Terisi, Persen int
	Kelas, Pesan          string
	Belum                 []BelumLengkap
}

func kedalamanKunci(kunci string) int { return strings.Count(kunci, ".") + 1 }

func hitungSel(t TampilIsian) (total, terisi int) {
	hitung := func(sel []Sel) {
		for _, s := range sel {
			if s.Rumus {
				continue
			}
			total++
			if s.Ada {
				terisi++
			}
		}
	}
	switch t.Jenis {
	case "angka", "pilihan":
		hitung(t.Sel)
	case "desa", "daftar":
		for _, d := range t.Desa {
			hitung(d.Sel)
		}
	}
	return total, terisi
}

// SusunBagian membagi baris formulir menjadi bagian lipat bertingkat dan menghitung kelengkapan tiap bagian dan
// keseluruhan. Tingkat teratas ditentukan dari baris pertama formulir.
func SusunBagian(baris []TampilIsian) ([]BagianIsian, RingkasIsian) {
	atas := 0
	for _, t := range baris {
		if d := kedalamanKunci(t.Kunci); atas == 0 || d < atas {
			atas = d
		}
	}
	var out []BagianIsian
	var sub *BagianIsian
	tambah := func(b *BagianIsian, t TampilIsian) {
		n, e := hitungSel(t)
		b.Total, b.Terisi = b.Total+n, b.Terisi+e
	}
	for _, t := range baris {
		d := kedalamanKunci(t.Kunci)
		switch {
		case d == atas && t.Jenis == "judul":
			out = append(out, BagianIsian{ID: "bag-" + strconv.Itoa(len(out)+1), Judul: t, AdaJudul: true})
			sub = nil
			continue
		case d == atas:
			out = append(out, BagianIsian{ID: "bag-" + strconv.Itoa(len(out)+1), Lepas: true})
			sub = nil
		case len(out) == 0:
			out = append(out, BagianIsian{ID: "bag-1", Lepas: true})
		}
		b := &out[len(out)-1]
		if b.AdaJudul && t.Jenis == "judul" && d == atas+1 && strings.HasPrefix(t.Kunci, b.Judul.Kunci+".") {
			sub = &BagianIsian{ID: b.ID + "-" + strconv.Itoa(len(b.Isi)+1), Judul: t, AdaJudul: true}
			b.Isi = append(b.Isi, ItemBagian{Sub: sub})
			continue
		}
		if sub != nil && !strings.HasPrefix(t.Kunci, sub.Judul.Kunci+".") {
			sub = nil // baris setingkat sub-bagian (mis. "5.d" sesudah "5.c"): kembali ke bagian induk
		}
		if sub != nil {
			sub.Isi = append(sub.Isi, ItemBagian{Baris: t})
			tambah(sub, t)
		} else {
			b.Isi = append(b.Isi, ItemBagian{Baris: t})
		}
		tambah(b, t)
	}
	var r RingkasIsian
	for _, b := range out {
		r.Total, r.Terisi = r.Total+b.Total, r.Terisi+b.Terisi
		if k := b.Kelas(); b.AdaJudul && (k == "merah" || k == "kuning") {
			r.Belum = append(r.Belum, BelumLengkap{ID: b.ID, Judul: b.Judul.Label, Kelas: k, Pesan: b.Pesan()})
		}
	}
	if r.Total > 0 {
		r.Persen = r.Terisi * 100 / r.Total
	}
	r.Kelas = kelasLengkap(r.Terisi, r.Total)
	switch r.Kelas {
	case "merah":
		r.Pesan = "Belum ada isian. Buka tiap bagian di bawah untuk mengisi."
	case "kuning":
		r.Pesan = fmt.Sprintf("%d isian belum diisi di %d bagian.", r.Total-r.Terisi, len(r.Belum))
	case "hijau":
		r.Pesan = "Semua isian sudah lengkap."
	}
	return out, r
}
