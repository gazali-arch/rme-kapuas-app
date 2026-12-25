package laporan

import (
	"encoding/csv"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Katalog laporan berversi (data/laporan/katalog.csv): laporan dikelompokkan per tema dan subtema, masing-masing
// dengan periode, sumber data, dan status ketersediaan di prototipe.

// Sumber data laporan.
const (
	SumberOtomatis = "otomatis" // seluruhnya dihitung dari RME
	SumberCampuran = "campuran" // sebagian dari RME, sisanya diisi Puskesmas atau diambil dari e-PKP
	SumberManual   = "manual"   // diisi Puskesmas
	SumberEPKP     = "epkp"     // dari aplikasi e-PKP
)

// Bagian menu laporan.
const (
	BagianPMK     = "pmk"     // Laporan PMK 31/2019 (Formulir 1–20)
	BagianKlaster = "klaster" // Laporan Klaster (PWS KIA, KB, lansia, dan lainnya)
)

// NamaKlaster adalah nama klaster ILP (Permenkes 19/2024) untuk penanda laporan.
var NamaKlaster = map[string]string{"1": "Klaster 1 Manajemen", "2": "Klaster 2 Ibu dan Anak", "3": "Klaster 3 Usia Dewasa dan Lansia",
	"4": "Klaster 4 Penanggulangan Penyakit Menular", "5": "Lintas Klaster"}

// ItemKatalog adalah satu laporan.
type ItemKatalog struct {
	Versi, Bagian, Subtema, Kode, Judul, Periode, Sumber, Status, Rute, Keterangan string
	Klaster                                                                        []string
	// HanyaPuskesmas diisi saat daftar disusun untuk peran tanpa IzinLaporanOrang: baris tampil tanpa tautan.
	HanyaPuskesmas bool
}

// rutePerOrang adalah awalan rute daftar per orang (nama/NIK/alamat). Harus sama dengan aturan IzinLaporanOrang
// di cmd/server/main.go; tes memeriksa kesamaannya lewat PerluIzinOrang.
var rutePerOrang = []string{"/rme/laporan/formulir-15", "/rme/laporan/formulir-19", "/rme/laporan/kunjungan-rumah"}

// PerluIzinOrang menyatakan apakah href memerlukan auth.IzinLaporanOrang. Pencocokan awalan polos, sama dengan
// middleware, sehingga ".xlsx" dan kueri ikut; "formulir-1" dan "formulir-11" tidak termasuk.
func PerluIzinOrang(href string) bool {
	for _, a := range rutePerOrang {
		if strings.HasPrefix(href, a) {
			return true
		}
	}
	return false
}

// Tersedia menyatakan apakah laporan sudah dapat dibuka dari menu Laporan.
func (i ItemKatalog) Tersedia() bool { return i.Status == "tersedia" && i.Rute != "" }

// LabelKlaster mengembalikan nama klaster ILP yang ditandai pada laporan.
func (i ItemKatalog) LabelKlaster() []string {
	var out []string
	for _, k := range i.Klaster {
		out = append(out, NamaKlaster[k])
	}
	return out
}

// Subtema adalah kelompok laporan di bawah satu tema.
type Subtema struct {
	Nama string
	Item []ItemKatalog
}

// Tema adalah kelompok laporan teratas.
type Tema struct {
	Nama    string
	Subtema []Subtema
}

// MuatKatalog membaca katalog laporan dan mengelompokkannya menurut urutan berkas.
func MuatKatalog(fsys fs.FS) ([]Tema, error) {
	f, err := fsys.Open("data/laporan/katalog.csv")
	if err != nil {
		return nil, fmt.Errorf("buka katalog laporan: %w", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca katalog laporan: %w", err)
	}
	var out []Tema
	kode := map[string]bool{}
	for i, r := range rows[1:] {
		if len(r) < 11 {
			return nil, fmt.Errorf("katalog laporan baris %d: kolom kurang", i+2)
		}
		it := ItemKatalog{Versi: r[0], Bagian: r[1], Subtema: r[2], Kode: r[3], Judul: r[4], Periode: r[5], Sumber: r[7], Status: r[8], Rute: r[9], Keterangan: r[10]}
		for _, k := range strings.Split(r[6], ";") {
			if k = strings.TrimSpace(k); k != "" {
				if NamaKlaster[k] == "" {
					return nil, fmt.Errorf("katalog laporan baris %d: klaster %q tidak dikenal", i+2, k)
				}
				it.Klaster = append(it.Klaster, k)
			}
		}
		switch {
		case it.Bagian != BagianPMK && it.Bagian != BagianKlaster:
			return nil, fmt.Errorf("katalog laporan baris %d: bagian %q tidak dikenal", i+2, it.Bagian)
		case it.Kode == "" || it.Judul == "" || kode[it.Kode] || len(it.Klaster) == 0:
			return nil, fmt.Errorf("katalog laporan baris %d tidak valid", i+2)
		case it.Sumber != SumberOtomatis && it.Sumber != SumberCampuran && it.Sumber != SumberManual && it.Sumber != SumberEPKP:
			return nil, fmt.Errorf("katalog laporan baris %d: sumber %q tidak dikenal", i+2, it.Sumber)
		case it.Status != "tersedia" && it.Status != "rencana" && it.Status != "modul":
			return nil, fmt.Errorf("katalog laporan baris %d: status %q tidak dikenal", i+2, it.Status)
		case it.Status == "tersedia" && !strings.HasPrefix(it.Rute, "/rme/"):
			return nil, fmt.Errorf("katalog laporan baris %d: laporan tersedia tanpa rute", i+2)
		}
		kode[it.Kode] = true
		if len(out) == 0 || out[len(out)-1].Nama != it.Bagian {
			out = append(out, Tema{Nama: it.Bagian})
		}
		t := &out[len(out)-1]
		if len(t.Subtema) == 0 || t.Subtema[len(t.Subtema)-1].Nama != it.Subtema {
			t.Subtema = append(t.Subtema, Subtema{Nama: it.Subtema})
		}
		s := &t.Subtema[len(t.Subtema)-1]
		s.Item = append(s.Item, it)
	}
	return out, nil
}

type katalogPage struct {
	pageBase
	TutupLalu        Kunci
	PeriodeLalu      string
	BulanLalu        string
	Batas            time.Time
	BolehSahkan      bool
	Berhasil         string
	Judul            string
	Subtema          []Subtema
	Tersedia, Jumlah int
}

// sesuaiIzin menyalin subtema dan menandai baris yang rutenya memerlukan IzinLaporanOrang bila peran tidak
// memegangnya. Katalog bersama tidak diubah.
func sesuaiIzin(in []Subtema, boleh bool) []Subtema {
	if boleh {
		return in
	}
	out := make([]Subtema, len(in))
	for i, s := range in {
		out[i] = Subtema{Nama: s.Nama, Item: make([]ItemKatalog, len(s.Item))}
		for j, it := range s.Item {
			it.HanyaPuskesmas = it.Tersedia() && PerluIzinOrang(it.Rute)
			out[i].Item[j] = it
		}
	}
	return out
}

// daftar menampilkan satu bagian menu laporan (PMK 31/2019 atau Klaster).
func (h *Handler) daftar(bagian, judul string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b := h.base(r, judul)
		b.Tab = bagian
		d := katalogPage{pageBase: b, Judul: judul}
		if bagian == BagianPMK {
			lalu := time.Date(b.Now.Year(), b.Now.Month()-1, 1, 0, 0, 0, 0, loket.WIB)
			h.KunciOtomatis(r.Context(), b.Now)
			d.TutupLalu, d.PeriodeLalu, d.BulanLalu, d.Batas = h.StatusPeriode(r.Context(), b.Unit, lalu, b.Now), periode(lalu), lalu.Format("2006-01"), BatasSahkan(lalu)
			sess, ok := auth.FromContext(r.Context())
			d.BolehSahkan = ok && auth.Boleh(sess.Aktif.Peran, auth.IzinSahkanLaporan) && d.TutupLalu.Status == StatusDraft
			if r.URL.Query().Get("ok") == "sahkan" {
				d.Berhasil = "Laporan " + d.PeriodeLalu + " disahkan. Angka resmi tersimpan sebagai snapshot."
			}
			if g := r.URL.Query().Get("galat"); g != "" && len(g) < 200 {
				d.Pesan = g
			}
		}
		for _, t := range h.Katalog {
			if t.Nama != bagian {
				continue
			}
			boleh := true // tanpa sesi (uji unit): daftar utuh
			if sess, ok := auth.FromContext(r.Context()); ok {
				boleh = auth.Boleh(sess.Aktif.Peran, auth.IzinLaporanOrang)
			}
			d.Subtema = sesuaiIzin(t.Subtema, boleh)
			for _, s := range d.Subtema {
				for _, it := range s.Item {
					d.Jumlah++
					if it.HanyaPuskesmas {
						continue
					}
					if it.Tersedia() || it.Status == "modul" {
						d.Tersedia++
					}
				}
			}
		}
		if err := h.r.Render(w, http.StatusOK, "laporan_katalog", "layout", d); err != nil {
			log.Printf("render laporan_katalog: %v", err)
			http.Error(w, "Terjadi gangguan pada server. Coba lagi.", http.StatusInternalServerError)
		}
	}
}
