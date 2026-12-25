package ranap

import (
	"net/http"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

type klaimPage struct {
	pageBase
	R          Rawat
	P          loket.Pasien
	K          Klaim
	Jenis      string
	Berkas     []BarisKlaim
	Lengkap    bool
	Biaya      []BarisBiaya
	TotalBiaya int
	Baris      []ItemKlaim // baris formulir rincian (usulan bila belum disimpan), ditambah baris kosong
	TarifE     []loket.Tarif
	Meterai    bool
	Sukses     string
	DxTampil   []rajal.Dx // diagnosis pulang untuk layar dan cetak: tersamar bagi yang tak berhak
}

func (h *Handler) muatKlaim(w http.ResponseWriter, r *http.Request) (klaimPage, bool) {
	b := h.base(r, "Paket klaim JKN")
	x, ok := h.s.Get(r.PathValue("rid"))
	if !ok || x.Unit != b.Unit.ID || x.Pulang == nil || x.TitikLayanan != "" || !h.izinRawat(r, x) {
		d := h.hubData(r, "ranap")
		d.Pesan = pesan(ErrKlaimBelumPulang)
		if !ok || x.Unit != b.Unit.ID {
			d.Pesan = pesan(ErrTidakAda)
		}
		h.render(w, http.StatusNotFound, "igd", d)
		return klaimPage{}, false
	}
	d := klaimPage{pageBase: b, R: x, P: h.pasien(x.PasienID), K: h.s.KlaimDari(x.ID), Jenis: JenisKlaim(x), TarifE: h.s.TarifRanap()}
	d.Title = "Paket klaim JKN · " + d.P.Nama
	d.Berkas = h.s.DaftarBerkas(x, d.K)
	d.Lengkap = Lengkap(d.Berkas, d.K)
	d.Baris = d.K.Item
	if len(d.Baris) == 0 {
		d.Baris = h.s.UsulanItem(x, b.Now)
	}
	d.Biaya, d.TotalBiaya = h.s.Biaya(d.Baris)
	d.Baris = append(append([]ItemKlaim(nil), d.Baris...), ItemKlaim{}, ItemKlaim{})
	d.Meterai = Meterai(d.K.NilaiKlaim)
	d.DxTampil = dxTampil(x.Pulang.Dx, h.bolehDx(r))
	return d, true
}

func (h *Handler) klaim(w http.ResponseWriter, r *http.Request) {
	d, ok := h.muatKlaim(w, r)
	if !ok {
		return
	}
	if r.URL.Query().Get("ok") != "" {
		d.Sukses = "Berkas klaim tersimpan."
		if d.K.Siap {
			d.Sukses = "Berkas klaim ditandai siap dan terkunci."
		}
	}
	h.s.Lk.Catat(h.oleh(r), "VIEW paket klaim rawat inap", d.R.ID)
	h.render(w, http.StatusOK, "ranap_klaim", d)
}

func (h *Handler) klaimSimpan(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maksFormulir)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d, ok := h.muatKlaim(w, r)
	if !ok {
		return
	}
	f := r.PostFormValue
	err := h.s.SimpanKlaim(r.Context(), d.R.ID, d.Unit.ID, IsianKlaim{NoSEP: f("no_sep"), Nilai: f("nilai"), Catatan: f("catatan"),
		Berkas: r.PostForm["berkas"], Kode: r.PostForm["kode"], Qty: r.PostForm["qty"]}, h.nama(r), h.oleh(r))
	if err != nil {
		d.Pesan = pesan(err)
		h.render(w, http.StatusUnprocessableEntity, "ranap_klaim", d)
		return
	}
	http.Redirect(w, r, "/rme/ranap/"+d.R.ID+"/klaim?ok=1", http.StatusSeeOther) // #nosec G710 -- ID dari data unit ini
}

func (h *Handler) klaimSiap(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maksFormulir)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak dapat dibaca.", http.StatusBadRequest)
		return
	}
	d, ok := h.muatKlaim(w, r)
	if !ok {
		return
	}
	t, err := h.ttd(r)
	if err == nil {
		err = h.s.TandaiSiapKlaim(r.Context(), d.R.ID, d.Unit.ID, t, h.nama(r), h.oleh(r))
	}
	if err != nil {
		d.Pesan = pesan(err)
		h.render(w, http.StatusUnprocessableEntity, "ranap_klaim", d)
		return
	}
	http.Redirect(w, r, "/rme/ranap/"+d.R.ID+"/klaim?ok=1", http.StatusSeeOther) // #nosec G710 -- ID dari data unit ini
}
