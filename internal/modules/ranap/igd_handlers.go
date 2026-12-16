package ranap

import (
	"net/http"
	"strconv"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// TabLayanan adalah tab halaman Layanan 24 Jam.
var TabLayanan = []Tab{
	{"ugd", "UGD", "ambulance"},
	{"ranap", "Rawat Inap", "hospital"},
	{"poned", "PONED", "baby"},
}

type hubPage struct {
	daftarPage
	Aktif       string
	TabL        []Tab
	UGD         []BarisUGD
	PerKategori map[string]int
	BelumTriase int
	AktifUGD    int
	Kebidanan   []RawatPasien
}

func tabLayanan(k string) string {
	for _, t := range TabLayanan {
		if t.Kode == k {
			return k
		}
	}
	return "ugd"
}

func (h *Handler) hubData(r *http.Request, tab string) hubPage {
	d := hubPage{daftarPage: h.daftarData(r), Aktif: tabLayanan(tab), TabL: TabLayanan, PerKategori: map[string]int{}}
	d.Title = "UGD, Rawat Inap, dan PONED"
	if !d.BolehUnit {
		return d
	}
	d.UGD = h.s.AntreanUGD(d.Unit)
	for _, x := range d.UGD {
		if !x.Aktif() {
			continue
		}
		d.AktifUGD++
		if x.T == nil {
			d.BelumTriase++
		} else {
			d.PerKategori[x.T.Kategori]++
		}
	}
	for _, x := range h.s.Daftar(d.Unit.ID, func(r *Rawat) bool { return r.Pulang == nil && r.Kebidanan && r.TitikLayanan == "" }) {
		d.Kebidanan = append(d.Kebidanan, RawatPasien{R: x, P: h.pasien(x.PasienID)})
	}
	return d
}

func (h *Handler) hub(w http.ResponseWriter, r *http.Request) {
	h.render(w, http.StatusOK, "igd", h.hubData(r, r.URL.Query().Get("tab")))
}

type triasePage struct {
	pageBase
	B       loket.Baris
	C       CatatTriase
	T       Triase // isian awal formulir (triase terakhir)
	Selesai bool
	RawatID string
	Sukses  string
}

func (h *Handler) muatTriase(w http.ResponseWriter, r *http.Request) (triasePage, bool) {
	b := h.base(r, "Triase UGD")
	vid := r.PathValue("vid")
	row, ok := h.s.Lk.KunjunganByID(vid)
	if !ok || h.s.Lk.UnitKunjungan(vid) != b.Unit.ID || !UGD(row) {
		d := h.hubData(r, "ugd")
		d.Pesan = pesan(ErrBukanUGD)
		h.render(w, http.StatusNotFound, "igd", d)
		return triasePage{}, false
	}
	d := triasePage{pageBase: b, B: row, Selesai: h.s.Rj.Get(vid).Selesai}
	d.Title = "Triase UGD · " + row.P.Nama
	d.C, _ = h.s.CatatanTriase(vid)
	if t := d.C.Terakhir(); t != nil {
		d.T = *t
	}
	d.RawatID, _ = h.s.DariKunjungan(vid)
	return d, true
}

func (h *Handler) triase(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muatTriase(w, r)
	if !ok {
		return
	}
	if r.URL.Query().Get("ok") != "" {
		d.Sukses = "Triase tersimpan."
	}
	h.render(w, http.StatusOK, "igd_triase", d)
}

func (h *Handler) simpanTriase(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maksFormulir)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d, ok := h.muatTriase(w, r)
	if !ok {
		return
	}
	f := r.PostFormValue
	oleh := h.oleh(r)
	t := Triase{Transportasi: f("transportasi"), Rujukan: f("rujukan"), AsalRujukan: f("asal_rujukan"), KondisiTiba: f("kondisi_tiba"),
		Keluhan: f("keluhan"), A: f("a"), B: f("b"), C: f("c"), D: f("d"), E: f("e"), Kategori: f("kategori"), Catatan: f("catatan"),
		Oleh: h.nama(r), OlehID: oleh.UserID}
	if err := h.s.SimpanTriase(r.Context(), d.Unit, d.B.K.ID, t, oleh); err != nil {
		d.Pesan, d.T = pesan(err), t
		h.render(w, http.StatusUnprocessableEntity, "igd_triase", d)
		return
	}
	http.Redirect(w, r, "/rme/igd/ugd/"+d.B.K.ID+"?ok=1", http.StatusSeeOther) // #nosec G710 -- ID dari data kunjungan unit ini
}

type sklPage struct {
	pageBase
	R        Rawat
	P        loket.Pasien
	Ibu      loket.Pasien
	B        Bayi
	U        loket.Unit
	SidikSah bool
	PDF      string // hasil percobaan unduh PDF: "tidak" (Typst belum terpasang) atau "gagal"
	Idx      int    // indeks bayi pada jalur /skl/{idx}
	// TempatLahir diisi untuk persalinan di titik layanan Pustu/UPKDK; kosong berarti tempat lahir adalah Puskesmas (U).
	TempatLahir string
}

// skl menampilkan Keterangan Lahir satu bayi (Buku KIA hlm. 112): pratinjau sebelum terbit, siap cetak setelah terbit.
func (h *Handler) skl(w http.ResponseWriter, r *http.Request) {
	b := h.base(r, "Keterangan Lahir")
	x, ok := h.s.Get(r.PathValue("rid"))
	idx, err := strconv.Atoi(r.PathValue("idx"))
	if !ok || x.Unit != b.Unit.ID || !h.izinRawat(r, x) || x.Persalinan == nil || err != nil || idx < 0 || idx >= len(x.Persalinan.Bayi) || !x.Persalinan.Bayi[idx].Hidup() {
		http.NotFound(w, r)
		return
	}
	bayi := x.Persalinan.Bayi[idx]
	d := sklPage{pageBase: b, R: x, B: bayi, U: b.Unit, Ibu: h.pasien(x.PasienID), P: h.pasien(bayi.PasienID)}
	d.Title = "Keterangan Lahir · bayi " + d.Ibu.Nama
	if bayi.SKL != nil && bayi.SKL.TTD != nil {
		d.SidikSah = bayi.SKL.TTD.Sidik == sidikSKL(bayi.SKL.No, bayi)
	}
	d.Idx = idx
	if x.TitikLayanan != "" {
		if t, ok := h.s.Lk.TitikByID(x.TitikLayanan); ok {
			d.TempatLahir = t.Nama + " (wilayah " + b.Unit.Nama + ")"
		}
	}
	if v := r.URL.Query().Get("pdf"); v == "tidak" || v == "gagal" {
		d.PDF = v
	}
	h.s.Lk.Catat(h.oleh(r), "VIEW Keterangan Lahir", x.ID)
	h.render(w, http.StatusOK, "ranap_skl", d)
}
