package laporan

import (
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// Laporan berjenjang (AGENTS Bagian 2): satu mesin hitung untuk semua tingkat. Lingkup menentukan kunjungan mana
// yang dihitung: satu Puskesmas, satu desa wilayah kerjanya (lingkup Pustu/UPKDK desa binaan), pasien dari luar
// wilayah kerja, atau seluruh kabupaten (Dinkes). Angka tingkat atas selalu sama dengan jumlah tingkat di bawahnya.

// Lingkup adalah cakupan wilayah satu laporan.
type Lingkup struct {
	Kode  string // "" (Puskesmas), "desa:<nama>", "luar", "kab"
	Label string
	Units []loket.Unit
	Desa  string
	Luar  bool
}

// PilihanLingkup adalah satu pilihan di pemilih lingkup.
type PilihanLingkup struct{ Nilai, Label string }

// SatuUnit membuat lingkup satu Puskesmas.
func SatuUnit(u loket.Unit) Lingkup { return Lingkup{Label: u.Nama, Units: []loket.Unit{u}} }

// DesaWilayah mengembalikan nama desa wilayah kerja Puskesmas (data/wilayah/wilayah-kerja.csv), urut nama.
func (h *Handler) DesaWilayah(u loket.Unit) []string {
	var out []string
	for _, d := range h.rj.Lk.Desa {
		if d.Puskesmas == u.Nama {
			out = append(out, d.Nama)
		}
	}
	sort.Strings(out)
	return out
}

// Kabupaten menyatakan apakah peran aktif boleh melihat lingkup kabupaten.
func Kabupaten(r *http.Request) bool {
	sess, ok := auth.FromContext(r.Context())
	return ok && auth.Boleh(sess.Aktif.Peran, auth.IzinLaporanKab)
}

// lingkup membaca ?lingkup= dari permintaan. Nilai tidak dikenal atau tidak berhak kembali ke lingkup Puskesmas.
func (h *Handler) lingkup(r *http.Request, u loket.Unit) (Lingkup, []PilihanLingkup) {
	pil := []PilihanLingkup{{"", "Seluruh " + u.Nama}}
	desa := h.DesaWilayah(u)
	kode := map[string]string{}
	for _, x := range h.rj.Lk.Desa {
		if x.Puskesmas == u.Nama {
			kode[x.Nama] = x.Kode
		}
	}
	for _, d := range desa {
		label := "Desa " + d
		var upk []string // desa binaan Pustu/Poskesdes/Polindes (master UPKDK)
		for _, x := range h.Sarana.Daftar("upkdk", []string{kode[d]}) {
			upk = append(upk, x.Nama)
		}
		if len(upk) > 0 {
			label += " · " + strings.Join(upk, ", ")
		}
		pil = append(pil, PilihanLingkup{"desa:" + d, label})
	}
	pil = append(pil, PilihanLingkup{"luar", "Pasien luar wilayah kerja"})
	kab := Kabupaten(r)
	if kab {
		pil = append([]PilihanLingkup{{"kab", "Kabupaten Kapuas (semua Puskesmas)"}}, pil...)
	}
	q := r.URL.Query().Get("lingkup")
	switch {
	case q == "kab" && kab:
		return Lingkup{Kode: "kab", Label: "Kabupaten Kapuas", Units: h.rj.Lk.Units}, pil
	case q == "luar":
		return Lingkup{Kode: q, Label: u.Nama + " · pasien luar wilayah kerja", Units: []loket.Unit{u}, Luar: true}, pil
	case strings.HasPrefix(q, "desa:"):
		n := strings.TrimPrefix(q, "desa:")
		for _, d := range desa {
			if d == n {
				return Lingkup{Kode: q, Label: u.Nama + " · Desa " + d, Units: []loket.Unit{u}, Desa: d}, pil
			}
		}
	}
	return SatuUnit(u), pil
}

// kunjungan mengembalikan kunjungan tidak batal dalam lingkup pada [dari, sampai).
func (h *Handler) kunjungan(l Lingkup, dari, sampai time.Time) []loket.Baris {
	var out []loket.Baris
	for _, u := range l.Units {
		wil := map[string]bool{}
		if l.Luar {
			for _, d := range h.DesaWilayah(u) {
				wil[d] = true
			}
		}
		for _, b := range h.rj.Lk.KunjunganPeriode(u, dari, sampai) {
			switch {
			case l.Desa != "" && b.P.Desa != l.Desa:
			case l.Luar && wil[b.P.Desa]:
			default:
				out = append(out, b)
			}
		}
	}
	return out
}

// kueri menyusun parameter tautan (bulan dan lingkup) untuk tombol unduh dan pindah formulir.
func kueri(bulan string, l Lingkup) string {
	v := url.Values{"bulan": {bulan}}
	if l.Kode != "" {
		v.Set("lingkup", l.Kode)
	}
	return v.Encode()
}

func urlEscape(s string) string { return url.QueryEscape(s) }
